package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/config"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/manifests"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/prices"
)

// maxManifests bounds the manifests of one deployment, in bytes.
const maxManifests = 64 << 20

// infraManifests says what a change to Kubernetes manifests asks of the
// cluster, from the manifests as they are rendered before it and after it.
func infraManifests(ctx context.Context, args []string, now func() time.Time, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("infra manifests", flag.ContinueOnError)
	before := set.String("before", "", "")
	after := set.String("after", "", "")
	out := set.String("out", "", "")
	project := set.String("project", "", "")
	billed := set.String("billed", "", "")
	pricesDir := set.String("prices", "", "")
	if err := parseFlags(set, args, infraUsage, stdout, stderr); err != nil {
		return err
	}
	mistaken := func(err error) error { return cli.Mistaken("infra", err) }
	switch {
	case set.NArg() > 0:
		return mistaken(fmt.Errorf("infra manifests takes no arguments, and was given %q: name the manifests with --before and --after", set.Arg(0)))
	case *before == "" || *after == "":
		return mistaken(errors.New("infra manifests needs --before and --after, each a file of manifests or a directory with one for each deployment"))
	}
	failed := compareManifests(ctx, manifestsAsk{
		before: *before, after: *after, project: *project, billed: *billed, pricesDir: *pricesDir, config: configFile, now: now, source: pricesForPlan,
	}, *out, stdout, stderr)
	if errors.Is(failed, errNamedDirectory) || errors.Is(failed, errOneDirectory) {
		return mistaken(failed)
	}
	return failed
}

// manifestsAsk is what a comparison of manifests reads, as the flags of the
// command say it.
type manifestsAsk struct {
	before, after, project, billed, pricesDir string
	// config is the costroid.yml that states the clusters.
	config string
	now    func() time.Time
	// source finds the prices of a node that pricesDir does not hold.
	source priceSource
}

// compareManifests says what the change asks of each deployment, and leaves the
// note of it beside the rows at out where that is set.
func compareManifests(ctx context.Context, ask manifestsAsk, out string, stdout, stderr io.Writer) (failed error) {
	project := focusfile.ProjectName(ask.project)
	paths, err := deploymentFiles(ask.before, ask.after, project)
	if errors.Is(err, errNamedDirectory) || errors.Is(err, errOneDirectory) {
		return err
	}
	// What the change asks for is said whether or not it can be priced.
	pricing, unpriced := pricingOf(ask, stderr)
	defer func() { failed = errors.Join(failed, unpriced) }()
	var deployments []focusfile.Deployment
	if err != nil {
		deployments = []focusfile.Deployment{{Name: project, Unread: true}}
	}
	for _, path := range paths {
		d, unread := readDeployment(ctx, path, pricing)
		if unread != nil {
			err = errors.Join(err, unread)
		}
		deployments = append(deployments, d)
	}
	if out == "" {
		if err != nil {
			return err
		}
		return printDeployments(stdout, deployments)
	}
	for _, d := range deployments {
		cli.Say(stderr, "costroid: Kubernetes%s: %s\n", inDeployment(d.Name), d.Sentence())
	}
	note := focusfile.ForDeployments(focusfile.DefaultSource, deployments)
	for _, d := range deployments {
		// The month leaves out what a cluster of costroid.yml bills of a
		// deployment that nobody read, so no budget may be said to hold it.
		if d.Unread && pricing.asked(d.Name) {
			note = note.With(focusfile.NotAvailable(focusfile.DefaultSource).OfProject(cmp.Or(d.Name, focusfile.UnnamedDeployment)))
		}
	}
	if earlier := readEstimateNote(rowsFile{path: out}, stderr); earlier != nil {
		note = earlier.With(note)
	}
	// The report reads the note of a rows file that is there, an empty one too.
	return errors.Join(err, putEstimateNote(out, note), appendRows(out, nil))
}

// deploymentPaths are the files of one deployment.
type deploymentPaths struct{ name, before, after string }

// errNamedDirectory says that a name was given to a directory of deployments.
var errNamedDirectory = errors.New("--project names one deployment, and --after is a directory, where each file's own name does")

// errOneDirectory says that the two sides cannot be paired.
var errOneDirectory = errors.New("--before and --after are a file and a directory: give two files, or two directories with one file for each deployment")

// deploymentFiles pairs the files of each deployment: the two that were named,
// or those of one name in two directories. One that only the directory before
// the change holds is of a deployment that this commit does not render.
func deploymentFiles(before, after, name string) ([]deploymentPaths, error) {
	old, err := os.Stat(before)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	of, err := os.Stat(after)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	directory := of != nil && of.IsDir()
	switch {
	case old != nil && of != nil && old.IsDir() != directory:
		return nil, errOneDirectory
	case !directory:
		return []deploymentPaths{{name, before, after}}, nil
	case name != "":
		return nil, errNamedDirectory
	}
	for file, prints := range map[string]string{"Chart.yaml": "helm template ", "kustomization.yaml": "kustomize build ", "kustomization.yml": "kustomize build "} {
		if _, err := os.Stat(filepath.Join(after, file)); err == nil {
			return nil, fmt.Errorf("the directory %s holds %s, and not the manifests it stands for: save what %s%s prints, and name that file", after, file, prints, after)
		}
	}
	files := map[string]bool{}
	for _, directory := range []string{before, after} {
		entries, err := os.ReadDir(directory)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, entry := range entries {
			if slices.Contains([]string{".yaml", ".yml", ".json"}, filepath.Ext(entry.Name())) {
				files[entry.Name()] = true
			}
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("the directory %s holds no manifests: each deployment is a file such as production.yaml", after)
	}
	var paths []deploymentPaths
	for file := range files {
		paths = append(paths, deploymentPaths{
			focusfile.ProjectName(strings.TrimSuffix(file, filepath.Ext(file))), filepath.Join(before, file), filepath.Join(after, file),
		})
	}
	slices.SortFunc(paths, func(a, b deploymentPaths) int { return strings.Compare(a.name, b.name) })
	return paths, nil
}

// readDeployment reads the manifests on both sides of the change, and writes
// what the cloud bills of them apart from the nodes. A deployment with none
// before it is a new one.
func readDeployment(ctx context.Context, of deploymentPaths, pricing pricing) (focusfile.Deployment, error) {
	unread := focusfile.Deployment{Name: of.name, Unread: true}
	after, err := readManifests(of.after)
	if after == nil && err == nil {
		err = fmt.Errorf("the manifests %s are not there: the step that renders them failed or did not run", of.after)
	}
	if err != nil {
		return unread, err
	}
	before, err := readManifests(of.before)
	if err != nil {
		return unread, err
	}
	switch {
	case before.Blank() && after.Blank():
		cli.Say(pricing.nodes.stderr, "costroid: note: the manifests of %s are empty before the change and after it\n", cmp.Or(of.name, "the deployment"))
	case before.Blank():
		// The command of a deployment can print nothing where there is none yet.
		before = nil
	}
	d := manifests.Compare(of.name, before, after)
	d.Priced, d.NotPriced, err = pricing.write(of.name, before, after)
	cluster, stated := pricing.clusters.Of(of.name)
	if !stated && len(pricing.clusters) > 0 {
		cli.Say(pricing.nodes.stderr, "costroid: note: costroid.yml states a cluster for %s and none for %s, so nothing of it is priced\n",
			strings.Join(slices.Sorted(maps.Keys(pricing.clusters)), ", "), cmp.Or(of.name, "a deployment with no name, which --project gives it"))
	}
	if cluster.Node != nil && d.AsksCluster() {
		d.Node = pricing.nodes.of(ctx, *cluster.Node)
	}
	return d, err
}

// pricing is the clusters that costroid.yml states, the prices of their nodes,
// and where the plans of what is billed apart from the nodes go.
type pricing struct {
	directory string
	clusters  config.Clusters
	nodes     *nodePrices
}

// pricingOf reads the clusters that costroid.yml states. No directory asks for
// no plan.
func pricingOf(ask manifestsAsk, stderr io.Writer) (pricing, error) {
	directory := ask.billed
	if directory != "" {
		if held, err := os.ReadDir(directory); err == nil && len(held) > 0 {
			return pricing{}, fmt.Errorf("--billed names %s, which holds files already: name a new directory, or the estimate prices those too", directory)
		}
	}
	file := policy.ConfigFromFile(ask.config)
	if file.Unread != nil {
		return pricing{}, fmt.Errorf("%s could not be read: %w", configFile, file.Unread)
	}
	clusters, problem, err := config.ReadClusters(file.Data)
	if err != nil {
		return pricing{}, err
	}
	if problem != nil {
		return pricing{}, fmt.Errorf("the clusters in costroid.yml could not be read, so nothing is priced: %s", problem)
	}
	if len(clusters) == 0 && directory != "" {
		cli.Say(stderr, "costroid: note: %s states no cluster under kubernetes, so volumes and load balancers are not priced\n", configFile)
	}
	on := &nodePrices{source: ask.source, at: ask.now(), now: ask.now, stderr: stderr}
	if ask.pricesDir != "" {
		if on.bundle, err = prices.Open(ask.pricesDir, nil); err != nil {
			return pricing{}, fmt.Errorf("prices %s: %w", ask.pricesDir, err)
		}
	}
	return pricing{directory, clusters, on}, nil
}

// asked says that the estimate prices what the cloud bills of a deployment.
func (p pricing) asked(name string) bool {
	cluster, stated := p.clusters.Of(name)
	return stated && cluster.Region != "" && p.directory != ""
}

// write writes the plan of one deployment, and says what of it the estimate of
// that plan prices, and what it leaves out.
func (p pricing) write(name string, before, after *manifests.Set) (string, focusfile.NotPriced, error) {
	var left focusfile.NotPriced
	cluster, stated := p.clusters.Of(name)
	switch {
	case !stated:
		return "", left, nil
	case cluster.Region == "":
		return focusfile.PricedByNobody, left, nil
	case p.directory == "" && cluster.ByRequests:
		return focusfile.NotAskedPods, left, nil
	case p.directory == "":
		return focusfile.NotAsked, left, nil
	}
	billed, err := manifests.Billed(cluster.Cluster, before, after)
	if err != nil {
		return "", left, err
	}
	left = manifests.NotPriced(billed)
	says := focusfile.PricedApart
	if cluster.ByRequests {
		says = focusfile.PricedPods
	}
	if len(billed.Before)+len(billed.After) == 0 {
		return says, left, nil
	}
	data, err := billed.Marshal()
	if err != nil {
		return "", left, err
	}
	within := filepath.FromSlash(cmp.Or(name, focusfile.UnnamedDeployment))
	if !filepath.IsLocal(within) {
		return "", left, fmt.Errorf("the deployment %q cannot name a directory of %s: give it another name", name, p.directory)
	}
	directory := filepath.Join(p.directory, within)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", left, err
	}
	return says, left, os.WriteFile(filepath.Join(directory, "plan.json"), data, 0o600)
}

// readManifests reads one file, and gives nothing where there is none.
func readManifests(path string) (*manifests.Set, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxManifests+1))
	if err == nil && len(data) > maxManifests {
		err = fmt.Errorf("they are over %d MiB", maxManifests>>20)
	}
	if err != nil {
		return nil, fmt.Errorf("the manifests %s could not be read: %w", path, err)
	}
	set, err := manifests.Read(data)
	if err != nil {
		return nil, fmt.Errorf("the manifests %s could not be read: %w", path, err)
	}
	return set, nil
}

func inDeployment(name string) string {
	if name == "" {
		return ""
	}
	return ", " + name
}

// printDeployments prints what each deployment asks for as a person reads it at
// a terminal.
func printDeployments(stdout io.Writer, deployments []focusfile.Deployment) error {
	stdout = cli.Log(stdout)
	plain := func(name string) string { return name }
	for n, d := range deployments {
		if n > 0 {
			fmt.Fprintln(stdout)
		}
		fmt.Fprintf(stdout, "Kubernetes%s: %s\n", inDeployment(d.Name), d.Sentence())
		if len(d.Workloads) > 0 {
			fmt.Fprintln(stdout)
			w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "WORKLOAD\tPODS\tONE POD BEFORE\tONE POD AFTER\tALL BEFORE\tALL AFTER")
			for _, each := range d.Workloads {
				cells := each.Cells()
				fmt.Fprintf(w, "%s %s\t%s\n", each.Kind, each.Path(), strings.Join(cells[:], "\t"))
			}
			if err := w.Flush(); err != nil {
				return err
			}
		}
		for _, line := range d.Lines(plain) {
			fmt.Fprintf(stdout, "\n%s\n", line)
		}
	}
	if nodes := focusfile.NodesLine(deployments, plain); nodes != "" {
		fmt.Fprintf(stdout, "\n%s\n", nodes)
	}
	return nil
}
