package main

import (
	"bytes"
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
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	usagefile "github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/google"
)

// defaultUsageFile is the usage file infra estimate reads from the working
// directory when --usage names none.
const defaultUsageFile = "costroid-usage.yaml"

var infraGroup = cli.Group{
	Command: "infra",
	Summary: "infra estimates what a Terraform or OpenTofu plan, a Bicep or ARM deployment, a CloudFormation, SAM or CDK stack, or a Pulumi stack costs a month, from price shards built on your own machine.",
	Subcommands: []cli.Row{
		{"estimate", "price a plan's resources and write them as rows"},
		{"usage", "write a usage file with each key the plan's resources ask for"},
		{"changed", "name the plans of a list that a change reaches"},
		{"savings", "name the cheaper settings for what a Terraform state already runs"},
		{"manifests", "say what a change to Kubernetes manifests asks of the cluster"},
		{"flux", "print the manifests that Flux deploys from a directory"},
		{"helmfile", "print the manifests that helmfile deploys"},
	},
	Example: []string{"costroid infra estimate --plan plan.json"},
}

var infraUsage = cli.Page{
	Command: "infra",
	Summary: infraGroup.Summary,
	Usage: []string{
		"costroid infra estimate --plan FILE [--prices DIR] [--out rows.jsonl]",
		"                        [--usage FILE] [--at TIME] [--trust-key FILE]",
		"                        [--source NAME] [--optional]",
		"                        [--project NAME] [--replace] [--billing-account ID]",
		"                        [--tag KEY=VALUE]... [--focus-profile strict]",
		"costroid infra estimate --unavailable REASON --out rows.jsonl [--project NAME]",
		"                        [--source NAME] [--replace]",
		"costroid infra usage --plan FILE [--prices DIR] [--usage FILE]",
		"                     [--platform-url URL]",
		"costroid infra savings [--all] [--json] [--prices DIR] [--usage FILE]",
		"                       [--at TIME] [--trust-key FILE] STATE...",
		"costroid infra changed --plans FILE --files FILE [--out rows.jsonl]",
		"                       [--variables DIR [--deployments FILE]]",
		"                       [--workflow FILE] [--most N]",
		"costroid infra manifests --before PATH --after PATH [--project NAME]",
		"                         [--billed DIR] [--prices DIR] [--out rows.jsonl]",
		"costroid infra flux [--skip NAME]... DIR",
		"costroid infra helmfile [--file FILE] [--environment NAME] [--skip NAME]...",
	},
	Examples: []string{
		"costroid infra estimate --plan plan.json",
		"costroid infra estimate --plan plan.json --prices prices \\",
		"    --usage costroid-usage.yaml --out rows.jsonl",
		"costroid infra usage --plan plan.json",
		"terraform show -json | costroid infra savings -",
		"git diff --name-only -z HEAD^1 HEAD | \\",
		"    costroid infra changed --plans plans.yml --files -",
		"costroid infra manifests --before before.yaml --after after.yaml",
		"costroid infra flux clusters/production > production.yaml",
		"costroid infra helmfile --environment production > production.yaml",
	},
	Flags: slices.Concat([]cli.Row{
		{"--plan FILE", "the plan as terraform show -json or tofu show -json writes it, or the JSON of az deployment group what-if --no-pretty-print for a Bicep file or an ARM template, or of aws cloudformation describe-change-set --include-property-values for a stack, or of pulumi preview --json --show-sames for one of Pulumi's; or a directory of plans, each a project named after its path, as terragrunt run --all --json-out-dir writes it. A project with no plan can hold plan.reason, with a REASON of --unavailable"},
		{"--prices DIR", "a bundle costroid prices build wrote, or the --out of a build; without it, estimate builds the prices the plan needs and keeps them for the day"},
		{"--out FILE", "the rows file the estimate's rows are added to, as JSON lines; without it, a table goes to stdout"},
		{"--usage FILE", "the quantities the plan does not state; " + defaultUsageFile + " in the working directory, or beside the plan, when it is there. infra usage writes this file"},
		{"--at TIME", "a moment of the month to price, as 2006-01-02T15:04:05Z; now unless given"},
		{"--trust-key FILE", "the public key the bundle must be signed with; an unsigned bundle is then refused"},
		{"--source NAME", "what the estimate came from, in costroid/cost_source; infrastructure unless given"},
		{"--project NAME", "the project the plan is of, which the comment names beside a resource where one report holds several"},
		{"--optional", "with --out, add no rows and say why when the plan's file is not there"},
		{"--unavailable REASON", "with --out, read no plan, add no rows and leave the note that the estimate is not available for REASON, as the action does for a plan it cannot read or price"},
		{"--replace", "with --out, make the file hold this estimate alone: what an earlier one left there goes, its note too, so the newest plan of a project counts and no other"},
		{"--billing-account ID", "the account the resources are billed to"},
		{"--platform-url URL", "with usage, Costroid Platform's https origin, to fill the file from your own bill"},
		{"--all", "with savings, name every setting and not the five that save the most"},
		{"--json", "with savings, print one object, costroid.savings/0.1, with every setting and exact amounts"},
		{"--plans FILE", "with changed, the list of plans, or - for stdin"},
		{"--files FILE", "with changed, the files of the change as git diff --name-only prints them, with -z or without, or - for stdin"},
		{"--variables DIR", "with changed, write a file for each plan it names, DIR/1.sh and on, that exports what the list gives the plan"},
		{"--deployments FILE", "with changed, the lines of DEPLOYMENTS: where the change reaches one of them, changed writes kubernetes.sh in the directory of --variables"},
		{"--workflow FILE", "with changed, the workflow by its path from the root: a change to it or to costroid.yml reaches every plan and every deployment"},
		{"--most N", "with changed, how many plans a run makes, 10 unless given: the ones past it are left out, and the note names them"},
		{"--before PATH", "with manifests, those of the base commit: a file, or a directory with one file for each deployment, such as production.yaml"},
		{"--after PATH", "with manifests, those of the change, in the same form"},
		{"--billed DIR", "with manifests, write what the cloud bills apart from the nodes as a plan for each deployment, which estimate --plan DIR prices"},
		{"--skip NAME", "with flux, leave out the HelmRelease or the Kustomization of that name, or of namespace/name, such as one whose chart takes a sign-in; with helmfile, the release of that name; may be repeated"},
		{"--file FILE", "with helmfile, the helmfile or the directory of them; the one that helmfile finds in the working directory unless given"},
		{"--environment NAME", "with helmfile, the environment of the helmfile to print"},
	}, rowFlagRows),
	Sections: []cli.Section{
		{Heading: "estimate", Body: []cli.Block{
			cli.Text(`estimate prices each resource of the plan for one calendar month in UTC, the
month --at falls in, at that month's own hours: 744 in December. A mapping
says which prices a resource type takes and in what quantity, from the plan's
values and the usage file's. Each priced part is one row with the basis
estimate, its unit price, quantity and unit, and two tags: the price bundle,
and the part's quality, one of these.`),
			cli.Rows{
				{"complete", "every value came from the plan"},
				{"assumed_usage", "a quantity or choice came from the usage file or a stated fallback, such as Linux for an instance's operating system"},
				{"defaulted_attribute", "the plan does not know a value until apply, and the mapping's default stood in for it"},
			},
			cli.Text(`A resource type no mapping prices, a part whose quantity no one gave, and a
part its mapping does not price yet, such as data transfer, are named and left
out of the figure, never priced at zero. A resource the plan changes states its
monthly cost before the change and the change. With --out, the comment states
the figure, the change, what was left out and the rows' qualities. A plan whose
resources are all known, and have no charge of their own, is an estimate of
zero.

With --prices, the prices come only from the bundle, and estimate makes no
network call. Without it, estimate reads the providers' public price lists for
what the plan needs, as costroid prices build --for-plan does, and keeps the
prices for the day in your user cache directory, under costroid/prices. It says
on stderr where. The plan stays on your machine.`),
		}},
		{Heading: "usage", Body: []cli.Block{
			cli.Text(`usage writes the usage file of a plan: each key its resources ask for, with
what it means, its unit, and what the estimate does while it is empty. Every
value is empty for you to fill in. With --prices, or after an estimate that
kept its prices today, the keys whose next unit costs the most come first. Run
it again after the plan changes: it adds the keys that are new, changes no line
of the file, and names on stderr those the plan no longer asks for. It makes no
network call without --platform-url.`),
			cli.Text(`With --platform-url, usage asks Costroid Platform what the plan's resources used
in the last whole month of your bill, and writes the quantities in a section of
their own, billed. For a resource the change creates, it takes the middle value
of three or more others of its kind, in the section typical. A value of your own
under resources comes first. Each run writes both sections again. It sends the
resources' ids and the ids of their prices, and gets no amount back.`),
		}},
		{Heading: "savings", Body: []cli.Block{
			cli.Text(`savings reads what runs, from a Terraform or OpenTofu state, and names the
settings that do the same for less. A state holds secrets. It is read on your
machine, is sent and saved nowhere, and no error repeats a value of it. Without
--prices, savings asks the providers' public price lists for the prices of a
service in a region, as estimate does, and says nothing else of your state.

STATE is a file, or - for stdin: what terraform show -json or terraform state
pull prints, or a saved plan's JSON, whose state before the change is read. Name
one file for each environment to read them together, with one sum.

Each setting comes with what it saves a month at list price, what to write, when
the change reaches a resource that runs and what happens to it then, what to
check first, and the provider's page. A change that can lose data, or that needs
what a state does not say, is named to look at, with no figure. savings changes
nothing.`),
		}},
		{Heading: "changed", Body: []cli.Block{
			cli.Text(`changed reads a list of plans and the files of a change, and prints the plans
the change reaches as one line of JSON, for the matrix of a workflow. The list
is YAML, with an entry for each plan. An entry names its directory, and holds
what else its job is given, such as init and plan for the arguments of
terraform init and terraform plan.

A plan is reached by a file of its directory, of a local module it calls, of a
file its arguments name, or of a path its Terraform names. The files of another
plan's directory or environment do not reach it. changed names ten plans at
most, those of production first. With --out, it leaves the note of the ones past
ten beside the rows file, so the comment names them and no limit counts as kept.
Where the change reaches no plan, the note says that instead. changed runs no
Terraform and makes no network call.

With --deployments, changed also says whether the change reaches the Kubernetes
deployments that the same workflow checks. A command can read any file, so each
file counts but those that Terraform alone reads, in a plan's directory or by
their names, and those of the repository's host, such as .github. The note then
holds what the change does not reach, and the comment says which side the month
leaves out.`),
			cli.Lines{
				"  - directory: infra",
				"    environment: prod",
				"    plan: -var-file=prod.tfvars",
				"  - directory: network",
			},
		}},
		{Heading: "manifests", Body: []cli.Block{
			cli.Text(`manifests reads Kubernetes manifests before a change and after it, as helm
template or kustomize build prints them, and says what the change asks of the
cluster: how much more or less CPU, memory and devices its pods request, with
each autoscaler at its least and at its most. A pod counts as the scheduler
counts it, with its init containers and sidecars.

Where a cluster has nodes of its own, the bill moves when a node is added or
removed, so what the pods ask for is room and no charge. Name a node of the
cluster under kubernetes in costroid.yml, and manifests says what that room is
worth: the node's price by the share of its CPU, and by the share of its
memory. It reads the price as estimate does, from --prices or from the
provider's price list. The resources of CloudNativePG, Strimzi, RabbitMQ, the
Prometheus operator, and Elastic's and Percona's operators count as the pods
and the volumes that they make. One of another operator is named and not
counted.

With --billed, it writes the volumes and the load balancers of each deployment
as a plan, DIR/production/plan.json, and estimate --plan DIR prices them. The
cluster's region comes from kubernetes in costroid.yml. Where that states
billed_by: requests, as for EKS Fargate and GKE Autopilot, the plan holds the
pods too.

With --out, it leaves the answer in the note beside the rows file, which the
comment reads, and adds no row. Rendered manifests can hold Secrets. They are
read on your machine, and only sizes, counts and names are kept. manifests
needs no cluster, and reaches no host but the price list of a node.`),
		}},
		{Heading: "flux", Body: []cli.Block{
			cli.Text(`flux prints what Flux deploys from DIR, the directory that a cluster syncs, for
manifests to read. It follows the Kustomizations it finds there, with their
patches and variables, and renders each HelmRelease with the chart, the version
and the values that the repository states. It runs kubectl kustomize and helm,
which fetches the charts, and reaches no cluster.

A Secret that is encrypted, or that only the cluster holds, cannot be read. A
release then renders without those values, and a line on stderr names it. What
comes from another repository is left out and named too. Where a pull request
changes a part that was not read, the comment names the object of Flux it
belongs to. A chart that cannot be fetched fails the command: --skip leaves its
release out. The output holds no Secret.`),
		}},
		{Heading: "helmfile", Body: []cli.Block{
			cli.Text(`helmfile prints what helmfile deploys to one environment, for manifests to read.
It runs helmfile template, and helmfile's own image with docker where helmfile
is not installed. It reaches no cluster and no secret store.

A value that the repository holds encrypted, or as a reference such as
ref+vault://, is not read. The release renders with not-read in its place, and a
line on stderr names it. Where a pull request changes such a value, the comment
names the release. A variable that the helmfile requires and the environment
does not hold is read as not-read too. A chart that cannot be fetched fails the
command: --skip leaves its release out. The output holds no Secret.`),
		}},
		{Heading: "The usage file", Body: []cli.Block{
			cli.Text(`The usage file states what a plan cannot: the data a gateway processes, an
instance's operating system, a volume's I/O requests. Each key under resources
is an address such as aws_nat_gateway.main, a pattern such as module.edge.*, or
a resource type, and the most exact one that states a key wins. A resource of a
what-if or of the azapi provider also takes its Azure type, such as
Microsoft.Web/serverfarms, one of a change set its CloudFormation type, such as
AWS::EC2::NatGateway, and one of a preview its Pulumi type, such as
aws:ec2:NatGateway. A key with no value states nothing. A key no mapping reads
is refused.`),
			cli.Lines{
				"  version: 1",
				"  resources:",
				"    aws_nat_gateway:",
				"      data_processed_gb: 500",
				"    aws_instance.build:",
				"      operating_system: Windows",
			},
		}},
		{Heading: "The rows", Body: []cli.Block{billingAccountHelp, rowFlagsHelp, cli.Text(`Inside GitHub Actions or GitLab CI, estimate states the repository, the pull
request, the head commit and the CI run on every row. These are claims. Rows
stay unverified and unattributed until a ledger checks them against the job's
OIDC token. Azure Pipelines' variables are read too.`)}},
	},
	Environment: []cli.Block{cli.Rows{accountEnvironment[0], ciEnvironment,
		{google.KeyVariable, "the API key a build of Google Cloud's prices needs, without --prices"},
		{platformTokenVariable, "with --platform-url, an integration token that holds usage:read alone"},
		{priceListVariable, "without --prices, a mirror of AWS's price list, or provider=URL items, comma-separated, read in place of the providers' own"},
	}},
	Exits: []cli.Row{
		{"0", "the rows are added, or the table or the savings printed, the usage file holds every key the plan asks for, no resource of the plan needs a price, or, with --optional, the plan's file was not there; or what the manifests ask for is said"},
		cli.UsageExit,
		{"125", "not done, and the line on stderr says why"},
	},
	Docs: "infrastructure",
}.String()

func infraCommand(ctx context.Context, args []string, std stdio) int {
	stdout, stderr := std.stdout, std.stderr
	if len(args) == 0 {
		fmt.Fprint(stdout, infraGroup)
		return exitUsage
	}
	var err error
	switch args[0] {
	case "estimate":
		err = infraEstimate(ctx, args[1:], time.Now, stdout, stderr)
	case "usage":
		err = infraUsageFile(ctx, args[1:], time.Now, stdout, stderr)
	case "manifests":
		err = infraManifests(ctx, args[1:], time.Now, stdout, stderr)
	case "flux":
		err = infraFlux(ctx, args[1:], stdout, stderr)
	case "helmfile":
		err = infraHelmfile(ctx, args[1:], stdout, stderr)
	case "changed":
		err = infraChanged(args[1:], std.stdin, stdout, stderr)
	case "savings":
		err = infraSavings(ctx, args[1:], time.Now, std.stdin, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, infraUsage)
		return 0
	default:
		err = infraGroup.Unknown(args[0])
	}
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		return cli.Fail(stderr, err)
	}
	return 0
}

func infraEstimate(ctx context.Context, args []string, now func() time.Time, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("infra estimate", flag.ContinueOnError)
	planPath := set.String("plan", "", "")
	pricesDir := set.String("prices", "", "")
	out := set.String("out", "", "")
	usagePath := set.String("usage", "", "")
	at := set.String("at", "", "")
	trustKey := set.String("trust-key", "", "")
	source := set.String("source", focusfile.DefaultSource, "")
	project := set.String("project", "", "")
	optional := set.Bool("optional", false, "")
	unavailable := set.String("unavailable", "", "")
	replace := set.Bool("replace", false, "")
	billing := set.String("billing-account", os.Getenv(billingAccountVariable), "")
	rowFlags := addRowFlags(set)
	if err := parseFlags(set, args, infraUsage, stdout, stderr); err != nil {
		return err
	}
	mistaken := func(err error) error { return cli.Mistaken("infra", err) }
	switch {
	case set.NArg() > 0:
		return mistaken(fmt.Errorf("infra estimate takes no arguments, and was given %q: name the plan with --plan", set.Arg(0)))
	case *unavailable != "" && *out == "":
		return mistaken(errors.New("--unavailable says what to add to the rows file, so it needs --out"))
	case *unavailable != "" && !focusfile.Reason(*unavailable):
		return mistaken(fmt.Errorf("--unavailable %q is no reason this release knows", *unavailable))
	case *unavailable != "" && (*planPath != "" || *pricesDir != ""):
		return mistaken(errors.New("--unavailable reads no plan and no prices, so it takes neither --plan nor --prices"))
	case *unavailable == "" && *planPath == "":
		return mistaken(errors.New("infra estimate needs --plan, such as --plan plan.json"))
	case *trustKey != "" && *pricesDir == "":
		return mistaken(errors.New("--trust-key checks a bundle someone signed, so it needs --prices, which names the bundle"))
	case *optional && *out == "":
		return mistaken(errors.New("--optional says what to add to the rows file when the plan is not there, so it needs --out"))
	case *replace && *out == "":
		return mistaken(errors.New("--replace says what becomes of the rows file, so it needs --out"))
	case len(*billing) > maxAccount:
		return mistaken(fmt.Errorf("--billing-account must be at most %d characters", maxAccount))
	}
	if err := focusfile.CheckSource(*source); err != nil {
		return mistaken(fmt.Errorf("--source %w", err))
	}
	shape, err := rowFlags.shape()
	if err != nil {
		return mistaken(err)
	}
	began := now().UTC()
	moment := began
	if *at != "" {
		if moment, err = prices.ParseTime(*at); err != nil {
			return mistaken(fmt.Errorf("--at %q: %w", *at, err))
		}
	}
	flags := ingestRunFlags{out: *out, estimate: estimateFlags{source: *source, project: focusfile.ProjectName(*project), optional: *optional, alone: *replace, began: began}}
	if *out != "" {
		if err := dropOpportunityNote(flags); err != nil {
			return err
		}
	}
	if *unavailable != "" {
		note := focusfile.NotAvailableFor(*source, *unavailable)
		if *unavailable == focusfile.ReasonNoProject {
			return sayNothingToPrice(note, flags, stderr)
		}
		cli.Say(stderr, "costroid: the infrastructure estimate is not available: %s. No rows were added to %s\n", note.Sentence(), *out)
		return noteNotEstimated(flags, note, stderr)
	}
	if *out != "" {
		var taken bool
		if flags, taken, err = holdToCommit(flags, *planPath, stderr); err != nil || !taken {
			return err
		}
	}
	ask := estimateAsk{planPath: *planPath, pricesDir: *pricesDir, usagePath: *usagePath, trustKey: *trustKey, moment: moment, shape: shape, billing: *billing, now: now}
	if info, err := os.Stat(*planPath); err == nil && info.IsDir() {
		if *project != "" {
			return mistaken(errors.New("--project names one plan, and --plan names a directory, where the path of each plan names its project"))
		}
		return estimatePlans(ctx, ask, flags, stdout, stderr)
	}
	ask.alone = true
	return estimatePlan(ctx, ask, flags, stdout, stderr)
}

// estimateAsk is what an estimate of a plan reads, as the flags of the command
// say it.
type estimateAsk struct {
	planPath, pricesDir, usagePath, trustKey string
	moment                                   time.Time
	shape                                    focus.Shape
	billing                                  string
	now                                      func() time.Time
	// built holds the prices of every plan of a directory, nil for one plan.
	built *prices.Bundle
	// mappings are those of every plan of a directory, read once, nil for one
	// plan.
	mappings *mapping.Set
	// source finds the prices the plan needs where pricesDir names none: nil
	// builds them, as pricesForPlan does.
	source priceSource
	// within is the directory that holds every file the estimate opens beside the
	// plan, empty where any may be opened.
	within string
	// seen, when set, is given each result as it is left beside the rows.
	seen func(options estimate.Options, result *estimate.Result, project string)
	// severalRead says that the usage file at usagePath, or at the working
	// directory, is that of other plans too, whose resources it may name.
	severalRead bool
	// alone says that the plan is the one the command names, and no other's.
	alone bool
}

// prices finds the prices of the needs, where pricesDir names none.
func (a estimateAsk) prices(ctx context.Context, needs []estimate.Need, stderr io.Writer) (*prices.Bundle, error) {
	if a.source != nil {
		return a.source(ctx, needs, a.now, stderr)
	}
	return pricesForPlan(ctx, needs, a.now, stderr)
}

// mappingsFor answers the mappings, with those of the plan's types ready to
// price.
func (a estimateAsk) mappingsFor(p *plan.Plan) (*mapping.Set, error) {
	if a.mappings == nil {
		return mapping.Load(mappings.Files, p.Types())
	}
	return a.mappings, a.mappings.Ready(p.Types())
}

// estimatePlan prices one plan.
func estimatePlan(ctx context.Context, ask estimateAsk, flags ingestRunFlags, stdout, stderr io.Writer) (failed error) {
	stdout = cli.Log(stdout)
	source, reason := flags.estimate.source, focusfile.ReasonPlanUnreadable
	if flags.out != "" {
		// The rows file can hold other estimates, and none of them says that
		// this one is missing.
		defer func() {
			if failed != nil {
				if err := noteNotEstimated(flags, focusfile.NotAvailableFor(source, reason), stderr); err != nil {
					failed = errors.Join(failed, err)
				}
			}
		}()
	}
	data, err := os.ReadFile(ask.planPath)
	switch {
	case errors.Is(err, fs.ErrNotExist) && flags.estimate.optional:
		cli.Say(stderr, "costroid: the infrastructure estimate is not available: there is no plan at %s. The step before it failed or did not run, as its log says, or a fork's pull request got no secret. No rows were added to %s\n", ask.planPath, flags.out)
		return noteNotEstimated(flags, focusfile.NotAvailable(source), stderr)
	case errors.Is(err, fs.ErrNotExist):
		reason = focusfile.ReasonNoFile
		return planNotThere(ask.planPath)
	case err != nil:
		return err
	}
	of := estimated{path: ask.planPath, plan: data, shape: ask.shape, billing: ask.billing, seen: ask.seen, alone: ask.alone}
	p, err := parsePlan(ask.planPath, data, ask.within)
	if errors.Is(err, plan.ErrUnchanged) {
		return sayUnchanged(ask.planPath, flags, stdout, stderr)
	}
	if err != nil {
		return err
	}
	mappingSet, err := ask.mappingsFor(p)
	if err != nil {
		return err
	}
	of.usage = usageFile(ask.usagePath, ask.planPath)
	file, err := readUsage(of.usage, mappingSet)
	if err != nil {
		return err
	}
	if of.usage != "" {
		cli.Say(stderr, "costroid: read the usage file %s\n", of.usage)
		if !ask.severalRead || ask.usagePath == "" && of.usage != defaultUsageFile {
			sayAstray(stderr, file, of, p)
		}
	}
	trust, err := readTrustKey(ask.trustKey)
	if err != nil {
		return err
	}
	var needs []estimate.Need
	if ask.pricesDir == "" || !prices.Holds(ask.pricesDir) {
		if needs, _, err = estimate.Needs(p, mappingSet, file, ask.moment); err != nil {
			return err
		}
		if len(needs) == 0 {
			return estimateWithoutPrices(estimate.Options{Plan: p, Mappings: mappingSet, Usage: file, Bundle: prices.Empty(), At: ask.moment}, of, flags, stdout, stderr)
		}
	}
	var bundle *prices.Bundle
	if ask.built != nil {
		bundle = ask.built
	} else if ask.pricesDir == "" {
		if bundle, err = ask.prices(ctx, needs, stderr); err != nil {
			reason = focusfile.ReasonPricesNotBuilt
			return err
		}
	} else if bundle, err = prices.Open(ask.pricesDir, trust); err != nil {
		reason = focusfile.ReasonNoPriceBundle
		return fmt.Errorf("prices %s: %w", ask.pricesDir, err)
	}
	options := estimate.Options{Plan: p, Mappings: mappingSet, Usage: file, Bundle: bundle, At: ask.moment}
	result, err := estimate.Run(options)
	if err != nil {
		return err
	}
	sayWhatIf(stderr, p)
	sayStacks(stderr, p)
	sayPreview(stderr, p)
	if p.Partial && p.WhatIf == nil && p.Preview == nil {
		fmt.Fprintf(stderr, "costroid: warning: the plan is not complete: it errored, defers changes, or does not plan every resource, so the estimate covers only what it plans\n")
	}
	if result.Unsigned != "" && ask.pricesDir != "" {
		cli.Say(stderr, "costroid: note: %s\n", result.Unsigned)
	}
	sayLeftOut(stderr, result)
	uses, err := result.UseMoves(options)
	if err != nil {
		return err
	}
	of.use = useMoves(uses, flags.estimate.project)
	sayUse(stderr, of.use)
	if result.Early > 0 {
		verb := "start"
		if result.Early == 1 {
			verb = "starts"
		}
		cli.Say(stderr, "costroid: --at %s is before %s of price bundle %s %s, the first on %s: those parts are left out. Build the bundle from an older price list, or move --at\n",
			ask.moment.Format(prices.TimeLayout), count(result.Early, "price", "prices"), result.BundleID, verb, result.FirstStart.Format("2006-01-02"))
	}
	switch {
	case result.PricesAge > focusfile.Stale:
		fmt.Fprintf(stderr, "costroid: warning: the prices are stale: the plan is priced from prices of %s, %d days before it. Build bundle %s again\n", result.PricesFrom.Format("2006-01-02"), result.PricesAge, result.BundleID)
	case result.PricesAge > focusfile.StaleWarning:
		fmt.Fprintf(stderr, "costroid: warning: the plan is priced from prices of %s, %d days before it. Build bundle %s again for today's prices\n", result.PricesFrom.Format("2006-01-02"), result.PricesAge, result.BundleID)
	}
	switch {
	case result.GoogleAge > estimate.GoogleStale && result.GoogleWithOthers:
		// Building Google's prices alone into a bundle of several providers'
		// would leave the others out of it, so the command builds them all.
		fmt.Fprintf(stderr, "costroid: warning: the Google prices of bundle %s were read on %s, %d days before the plan, and Google may change a price any day. Build the bundle again with COSTROID_GCP_API_KEY set: costroid prices build --for-plan PLAN --out DIR\n",
			result.BundleID, result.GoogleFrom.Format("2006-01-02"), result.GoogleAge)
	case result.GoogleAge > estimate.GoogleStale:
		fmt.Fprintf(stderr, "costroid: warning: the Google prices of bundle %s were read on %s, %d days before the plan, and Google may change a price any day. Build them again with COSTROID_GCP_API_KEY set: costroid prices build --provider google --region %s --service '%s' --out DIR\n",
			result.BundleID, result.GoogleFrom.Format("2006-01-02"), result.GoogleAge, strings.Join(result.GoogleRegions, ","), strings.Join(result.GoogleServices, ","))
	}
	planPath, pricesDir, gone := ask.planPath, ask.pricesDir, goneAfterJob(os.Getenv)
	if gone(planPath) {
		planPath = focusfile.PlanFile(planKind(p))
	}
	if gone(pricesDir) {
		// The command builds the prices of a plan that is given none.
		pricesDir = ""
	}
	advice := usageAdvice(result, file, planPath, pricesDir, of.usage)
	if flags.out == "" {
		printEstimate(stdout, result)
		if advice != "" {
			fmt.Fprintf(stdout, "%s.\n", advice)
		}
		return nil
	}
	if advice != "" {
		cli.Say(stderr, "costroid: %s\n", advice)
	}
	return leaveEstimate(options, result, of, flags, stderr)
}

// estimated is what an estimate's rows take beside its result: the plan, its
// path and its bytes, the shape the flags give each row, the account and the
// usage file.
type estimated struct {
	path    string
	plan    []byte
	shape   focus.Shape
	billing string
	// usage is the usage file the estimate read, empty when it read none.
	usage string
	// use is what the change does to the price of the use left out.
	use []focusfile.UseMove
	// alone says that the plan is the one the command names, and no other's.
	alone bool
	// seen, when set, is given the result as it is left beside the rows.
	seen func(options estimate.Options, result *estimate.Result, project string)
}

// planStatement says what the plan of an estimate that priced no part came to, for
// the job that sends the rows to Costroid Platform. It is nil where the CI
// system names no pull request, or not its head commit.
func planStatement(ci cicontext.Context, of estimateFlags, outcome string) *focusfile.Statement {
	pull, err := strconv.ParseInt(ci.PullRequest, 10, 64)
	if err != nil || ci.Repository == "" || ci.Head == "" {
		return nil
	}
	return focusfile.Statement{
		Repository: ci.Repository, PullRequest: pull, Commit: ci.Head, PlannedAt: of.began.Format(focus.InstantLayout),
	}.Of(of.project, outcome)
}

// leaveEstimate adds the result's rows to the rows file, and leaves the notes
// beside it. Where Costroid knows the cost of no resource, it leaves the note
// that there is no estimate.
func leaveEstimate(options estimate.Options, result *estimate.Result, of estimated, flags ingestRunFlags, stderr io.Writer) error {
	if of.seen != nil {
		of.seen(options, result, flags.estimate.project)
	}
	source := flags.estimate.source
	missing := func(note focusfile.EstimateNote) error {
		cli.Say(stderr, "costroid: the infrastructure estimate is not available: %s. No rows were added to %s\n", note.Sentence(), flags.out)
		return noteNotEstimated(flags, note, stderr)
	}
	if result.WaitForKey > 0 && !pricedAny(result) {
		// The key is the one cause the person can act on, so it is the
		// reason, though resources no mapping prices may stand beside.
		return missing(focusfile.NotAvailableFor(source, focusfile.ReasonPriceKeyNotSet))
	}
	ci := flags.estimate.ci(stderr)
	written := result.Rows(estimate.RowOptions{Source: source, Tags: ci.Tags(), BillingAccount: of.billing, Project: flags.estimate.project, Plan: of.plan})
	free, partOf := withoutCharge(result)
	billed := fromBill(result)
	if len(written) == 0 {
		// The parts that wait for a value are what a person can state to get an
		// estimate, so the report names them where there is none.
		parts, _, _ := missingParts(result, flags.estimate.project)
		note := focusfile.NotAvailableFor(source, focusfile.ReasonNothingPriced).WithoutCharge(free, partOf).WithMissing(parts)
		note.Statement, note.Plan = planStatement(ci, flags.estimate, focusfile.NoPrice), planKind(options.Plan)
		note = note.WithLost(lostPrices(result, flags.estimate.project))
		return missing(note)
	}
	if of.billing == "" {
		warnAccount(stderr, accountFlags{billing: &of.billing, credential: new(string)})
	}
	var rows bytes.Buffer
	writer := focus.NewWriter(focus.Shaped(&rows, of.shape))
	for _, row := range written {
		if err := writer.Write(row); err != nil {
			return fmt.Errorf("plan %s: %w", of.path, err)
		}
	}
	var stated *focusfile.Statement
	if outcome, nothing := focusfile.PricesNothing(string(written[0].SkuMeter), written[0].SkuID); nothing {
		stated = planStatement(ci, flags.estimate, outcome)
	}
	var partly *focusfile.EstimateNote
	noPrice := partsWithNoPrice(result, flags.estimate.project)
	if parts, byUse, unpriced := missingParts(result, flags.estimate.project); stated != nil || of.usage != "" || flags.estimate.directory || len(parts)+byUse+free+partOf+len(unpriced)+len(noPrice)+len(billed)+len(of.use) > 0 {
		note := focusfile.LeftOut(source, parts, byUse).WithUse(of.use, usedResources(of.use)).WithoutCharge(free, partOf).WithUnpriced(unpriced).WithNoPrice(noPrice).WithBill(billed).WithUsageFile(fromHere(of.usage))
		note.Statement, note.Directory, note.Plan = stated, flags.estimate.directory, planKind(options.Plan)
		partly = &note
	}
	sayAddedBefore(flags, of.plan, stderr)
	if err := addEstimate(flags, rows.Bytes(), partly, stderr); err != nil {
		return err
	}
	if result.CostsNothing() {
		cli.Say(stderr, "costroid: no resource of %s has a charge of its own, so the estimate is zero. Its one row was added to %s\n", of.path, flags.out)
	} else {
		summarizeEstimate(stderr, of.path, flags.out, readEstimate{rows: written, from: "price bundle " + result.BundleID}, rows.Bytes())
	}
	sayEarlierMissing(flags.out, stderr)
	if result.BundleID == "" {
		// Nothing needed a price, so no setting and no opportunity has one.
		return nil
	}
	if err := writeOpportunityNote(flags, options, result, of, namesOpportunities(ci, stderr)); err != nil {
		// The rows stand without it: the report then reads no opportunity.
		fmt.Fprintf(stderr, "costroid: warning: the report will read no savings opportunity: %v\n", err)
	}
	return nil
}

// sayAddedBefore warns that the rows file holds rows of the plan already. They
// are not taken away: two workspaces can have the same plan.
func sayAddedBefore(flags ingestRunFlags, plan []byte, stderr io.Writer) {
	info, err := os.Stat(flags.out)
	if flags.estimate.alone || err != nil || info.Size() == 0 {
		return
	}
	earlier, err := parseOpportunityNotes(opportunityNotePath(flags.out))
	if err != nil || !earlier.Of(planDigest(plan), flags.estimate.project) {
		return
	}
	fmt.Fprintf(stderr, "costroid: warning: %s already holds rows of this plan, and the report adds both up. Pass --replace when this is the same project again, or --project with a name for each project\n", flags.out)
}

// sayWhatIf says what the result of a what-if leaves out: the modules Azure
// could not work out, and the resources the deployment does not touch.
func sayWhatIf(stderr io.Writer, p *plan.Plan) {
	if p.WhatIf == nil {
		return
	}
	if n := p.WhatIf.Diagnostics; n > 0 {
		codes := ""
		if len(p.WhatIf.Codes) > 0 {
			codes = " (" + strings.Join(p.WhatIf.Codes, ", ") + ")"
		}
		fmt.Fprintf(stderr, "costroid: warning: what-if gave %s%s, so it may leave out resources of the deployment, and the estimate covers only what it lists. The what-if result says which\n", count(n, "warning", "warnings"), codes)
	}
	if n := p.WhatIf.Untouched; n > 0 {
		cli.Say(stderr, "costroid: note: %s in the what-if result and not in the deployment, so not in the estimate. What-if also says so of what is past its limits on nested templates\n", count(n, "resource is", "resources are"))
	}
}

// planKind is the word of an estimate's note for the file the plan was read
// from, empty for a plan of Terraform.
func planKind(p *plan.Plan) string {
	switch {
	case p.Stacks != nil:
		return focusfile.PlanChangeSet
	case p.WhatIf != nil:
		return focusfile.PlanWhatIf
	case p.Preview != nil:
		return focusfile.PlanPreview
	}
	return ""
}

// sayStacks says what a change set does not state: the resources that stay as
// they are, and which new resource another one names.
func sayStacks(stderr io.Writer, p *plan.Plan) {
	if p.Stacks == nil {
		return
	}
	if p.Stacks.Rest {
		cli.Say(stderr, "costroid: note: a change set lists the resources that change, so the estimate leaves out the rest of the stack\n")
	}
	for _, secret := range p.Stacks.Secret {
		values := "value"
		if len(secret.Parameters) > 1 {
			values = "values"
		}
		cli.Say(stderr, "costroid: note: which resources stack %s has depends on %s, whose %s AWS does not show. The estimate leaves out %s, which the stack may have too\n",
			secret.Stack, andList(secret.Parameters), values, andList(secret.Resources))
	}
	for _, stack := range p.Stacks.Untold {
		cli.Say(stderr, "costroid: note: the file has no template for stack %s, so what its new resources name is not known. Write the output of aws cloudformation get-template for the same change set after it\n", stack)
	}
}

// sayPreview says what a preview of Pulumi leaves out: what it did not reach
// when it ended in an error, and the resources it only counts.
func sayPreview(stderr io.Writer, p *plan.Plan) {
	if p.Preview == nil {
		return
	}
	if p.Partial {
		fmt.Fprintf(stderr, "costroid: warning: the preview ended in an error, so the estimate covers only the resources it lists. The preview says why\n")
	}
	if n := p.Preview.Unlisted; n > 0 {
		cli.Say(stderr, "costroid: note: %s in the preview by number alone, so not in the estimate. Run pulumi preview with --show-sames to list what stays as it is\n", count(n, "resource is", "resources are"))
	}
}

// parsePlan reads the plan at path. Terraform saves a plan that ended in an
// error, as one does with no credentials for the provider, and its JSON then
// names no resource: read as a plan, it would say that nothing costs money. No
// file outside within is opened beside it, where within is set.
func parsePlan(path string, data []byte, within string) (*plan.Plan, error) {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		// terraform plan -out writes a zip archive.
		written := planJSON(path)
		if written == path {
			// The plan is saved under the name its JSON would have.
			other := "show.json"
			if filepath.Base(path) == other {
				other = "plan.json"
			}
			written = filepath.Join(filepath.Dir(path), other)
		}
		return nil, fmt.Errorf("plan %s is the saved plan itself, and this command reads its JSON: %s, then name %s", path, showCommand(path, written), written)
	}
	p, err := plan.ParseWithin(data, filepath.Dir(path), within)
	if err != nil {
		return nil, fmt.Errorf("plan %s: %w", path, err)
	}
	if err := failedPreview(path, p); err != nil {
		return nil, err
	}
	if p.Errored && len(p.Resources) == 0 {
		return nil, fmt.Errorf("plan %s ended in an error and names no resource, so it has nothing to price: run terraform plan again until it ends without one, and write its JSON from that plan", path)
	}
	return p, nil
}

// planNotThere says how to write the plan that is not there. A shell empties the
// file after > before it runs the command, so the two files it names are never
// one.
func planNotThere(path string) error {
	const skipped = ", or pass --optional where that step can be skipped"
	saved, written := path, planJSON(path)
	if written == path {
		saved = filepath.Join(filepath.Dir(path), "plan.bin")
	} else if _, err := os.Stat(written); err == nil {
		return fmt.Errorf("plan %s does not exist, and %s does: name that one%s", path, written, skipped)
	}
	named := ""
	if written != path {
		named = ", and name " + written
	}
	command, plan := terraformFor(saved)
	return fmt.Errorf("plan %s does not exist: save one with %s, write its JSON with %s%s%s", path, cli.CommandLine(append(command, "plan", "-out="+plan)), showCommand(saved, written), named, skipped)
}

// planJSON is where the JSON of the plan at path goes: path itself when it is
// named as JSON, and otherwise a file beside it.
func planJSON(path string) string {
	if strings.EqualFold(filepath.Ext(path), ".json") {
		return path
	}
	return strings.TrimSuffix(path, filepath.Ext(path)) + ".json"
}

// showCommand writes the JSON of the plan saved at from to the file at to.
func showCommand(from, to string) string {
	command, saved := terraformFor(from)
	return cli.CommandLine(append(command, "show", "-json", saved)) + " > " + cli.CommandLine([]string{to})
}

// terraformFor is how to run terraform on the plan at path, and what to call
// the plan there: in the plan's own directory where that holds the
// configuration, since terraform needs the providers installed beside it.
func terraformFor(path string) (command []string, plan string) {
	directory := filepath.Dir(path)
	held, err := filepath.Glob(filepath.Join(directory, "*.tf"))
	if directory == "." || err != nil || len(held) == 0 {
		return []string{"terraform"}, path
	}
	return []string{"terraform", "-chdir=" + directory}, filepath.Base(path)
}

// sayUnchanged says that a change set holds no change, which is no fault, and
// leaves the note of it for the report.
func sayUnchanged(planPath string, flags ingestRunFlags, stdout, stderr io.Writer) error {
	note := focusfile.NotAvailableFor(flags.estimate.source, focusfile.ReasonUnchanged)
	if flags.out == "" {
		fmt.Fprintf(stdout, "The change set %s holds no change: %s.\n", planPath, note.Sentence())
		return nil
	}
	return sayNothingToPrice(note, flags, stderr)
}

// sayNothingToPrice leaves a note whose reason is no fault.
func sayNothingToPrice(note focusfile.EstimateNote, flags ingestRunFlags, stderr io.Writer) error {
	note.Statement = planStatement(flags.estimate.ci(stderr), flags.estimate, focusfile.NoCostChange)
	cli.Say(stderr, "costroid: there is no infrastructure estimate: %s. No rows were added to %s\n", note.Sentence(), flags.out)
	return noteNotEstimated(flags, note, stderr)
}

// failedPreview refuses a preview of Pulumi that ended before its first
// resource.
func failedPreview(path string, p *plan.Plan) error {
	if p.Preview == nil || !p.Errored || len(p.Resources) > 0 {
		return nil
	}
	return fmt.Errorf("plan %s: the preview ended in an error and names no resource, so there is nothing to price. Pulumi's reason is in the file and is not repeated here. Run pulumi preview again until it succeeds", path)
}

// estimateWithoutPrices says what each resource is of a plan that needs no
// price, whose build therefore wrote no bundle.
func estimateWithoutPrices(options estimate.Options, of estimated, flags ingestRunFlags, stdout, stderr io.Writer) error {
	result, err := estimate.Run(options)
	if err != nil {
		return err
	}
	sayLeftOut(stderr, result)
	if flags.out == "" {
		if result.CostsNothing() {
			fmt.Fprintf(stdout, "No resource of plan %s has a charge of its own, so the estimate is zero.\n", of.path)
		} else {
			fmt.Fprintf(stdout, "No resource of plan %s needs a price, so there is no monthly figure.\n", of.path)
		}
		sayNoCharge(stdout, result)
		return nil
	}
	return leaveEstimate(options, result, of, flags, stderr)
}

// pricedAny says a part of some resource is priced, before or after the
// change.
func pricedAny(r *estimate.Result) bool {
	return slices.ContainsFunc(r.Resources, func(resource estimate.Resource) bool {
		return len(resource.Before) > 0 || len(resource.After) > 0
	})
}

// nonePriced says the plan has a resource with a charge Costroid does not
// price, and none it does: no part of one is priced, and none costs only what
// its use adds.
func nonePriced(r *estimate.Result) bool {
	unmatched, _ := countLeftOut(r)
	return unmatched > 0 && !pricedAny(r) && !slices.ContainsFunc(r.Resources, func(resource estimate.Resource) bool { return resource.ByUse })
}

// missingParts are the parts left out for want of a usage key's value, each
// with its unit price, for the comment's list. A plan with several resources
// that cost only what their use adds counts them, and their parts are not
// in the list, so it stays short.
func missingParts(r *estimate.Result, project string) (parts []focusfile.MissingPart, byUse int, unpriced []focusfile.UnpricedPart) {
	for _, resource := range r.Resources {
		if resource.ByUse {
			byUse++
		}
	}
	if byUse == 1 {
		byUse = 0
	}
	for _, resource := range r.Sorted() {
		for _, part := range resource.Unpriced {
			unpriced = append(unpriced, focusfile.UnpricedPart{Project: project, Resource: estimate.RowAddress(resource.Address), Part: part})
		}
		if resource.ByUse && byUse > 0 {
			continue
		}
		for _, left := range resource.LeftOut {
			if left.Missing == nil {
				continue
			}
			parts = append(parts, focusfile.MissingPart{
				Project: project, Resource: estimate.RowAddress(resource.Address), Part: left.Component, Key: left.Missing.Key,
				Currency: left.Missing.Currency, UnitPrice: left.Missing.UnitPrice.String(), Unit: left.Missing.Unit,
			})
		}
	}
	return parts, byUse, unpriced
}

// partsWithNoPrice are the parts of the plan after the change that have no
// price, for the comment's line on a budget.
func partsWithNoPrice(r *estimate.Result, project string) []focusfile.NoPricePart {
	var parts []focusfile.NoPricePart
	for _, resource := range r.Sorted() {
		for _, of := range resource.NoPrice {
			parts = append(parts, focusfile.NoPricePart{
				UnpricedPart: focusfile.UnpricedPart{Project: project, Resource: estimate.RowAddress(resource.Address), Part: of.Part}, HadPrice: of.HadPrice, Key: of.Key,
			})
		}
	}
	return parts
}

// lostPrices are the resources of a plan that nothing prices after the change
// and that had a price before it, with what they cost in the month then.
func lostPrices(r *estimate.Result, project string) (month, currency string, prior decimal.Decimal, resources []focusfile.LostResource) {
	for _, resource := range r.Sorted() {
		if len(resource.Before) == 0 {
			continue
		}
		for _, part := range resource.Before {
			prior = prior.Add(part.Cost)
		}
		resources = append(resources, focusfile.LostResource{Project: project, Resource: estimate.RowAddress(resource.Address)})
	}
	return r.Start.Format("2006-01"), "USD", prior, resources
}

// useMoves are the moves of the price of use as the note names them.
func useMoves(moves []estimate.UseMove, project string) []focusfile.UseMove {
	var out []focusfile.UseMove
	for _, move := range moves {
		of := focusfile.UseMove{Project: project, Resource: estimate.RowAddress(move.Address), Type: move.Type, Count: 1, Key: move.Key, Price: move.Price}
		if move.Price == focusfile.UsePriceMoves {
			of.Percent = move.Percent.String()
			if !focusfile.SameShare(move.Least, move.Percent) {
				of.Least = move.Least.String()
			}
		}
		out = append(out, of)
	}
	return out
}

// usedResources counts the resources that the moves are of.
func usedResources(moves []focusfile.UseMove) int {
	resources := map[string]bool{}
	for _, move := range moves {
		resources[move.Resource] = true
	}
	return len(resources)
}

// sayUse says what the change does to the price of the use left out, on one
// line for the resources of a type that move alike.
func sayUse(stderr io.Writer, moves []focusfile.UseMove) {
	for _, move := range focusfile.AllUse(moves) {
		cli.Say(stderr, "costroid: at the same use, %s\n", move.Sentence(func(name string) string { return name }))
	}
}

// monthMoves says what the change does to the month before it, so that nobody
// has to subtract. apart is how much of the difference is of parts with a price
// on one side of the change only. A machine that moves to a type with no price
// takes nothing off the month that anyone knows of, so rest names that amount by
// itself, as the comment does. unpriced says that the change adds or changes a
// part with no price: then a month that does not move is not known to stay.
func monthMoves(before, after, apart decimal.Decimal, unpriced bool) (moves, rest string) {
	size := func(amount decimal.Decimal) string {
		if amount.Sign() < 0 {
			amount = decimal.Decimal{}.Sub(amount)
		}
		return comment.Cents("USD", amount.String())
	}
	const oneSided = ", is of parts with a price on one side of the change only"
	stood := size(before) + " before it"
	if apart.Sign() != 0 {
		rest = " The rest of the difference, " + size(apart) + oneSided + ", so what the change does to their cost is not known."
	}
	change := after.Sub(before).Sub(apart)
	switch {
	case change.Sign() > 0:
		moves = "the change adds " + size(change) + " to the " + stood
	case change.Sign() < 0:
		moves = "the change takes " + size(change) + " off the " + stood
	case unpriced || apart.Sign() != 0:
		moves = "what the change does to the " + stood + " is not known"
		if apart.Sign() != 0 {
			rest = " The difference, " + size(apart) + oneSided + "."
		}
	default:
		moves = "the change does not move the month"
	}
	return moves, rest
}

// unknownMoves adds up what the parts with a price on one side of the change
// only make of the difference, and says whether the change adds or changes a
// part with no price on one side of it or on both.
func unknownMoves(r *estimate.Result) (apart decimal.Decimal, unpriced bool) {
	for _, resource := range r.Resources {
		apart = apart.Add(resource.OneSided)
		unpriced = unpriced || len(resource.Unpriced) > 0
	}
	return apart, unpriced
}

// goneAfterJob says of a path that it is in a temp directory of a CI job, which
// ends with the job. Anywhere else a person can still open it.
func goneAfterJob(getenv func(string) string) func(path string) bool {
	return func(path string) bool {
		if path == "" || cicontext.Detect(getenv) == cicontext.NoSystem {
			return false
		}
		return slices.ContainsFunc([]string{os.TempDir(), getenv("RUNNER_TEMP"), getenv("AGENT_TEMPDIRECTORY")}, func(temp string) bool {
			if temp == "" {
				return false
			}
			inside, err := filepath.Rel(temp, path)
			return err == nil && filepath.IsLocal(inside)
		})
	}
}

// usageAdvice names the command that writes the usage file, when a part waits
// for a value only the person knows, or the file when it names each of those
// keys with no value. It is empty when no part waits.
func usageAdvice(r *estimate.Result, file *usagefile.File, planPath, pricesDir, usagePath string) string {
	waits, named := 0, 0
	for _, resource := range r.Resources {
		for _, left := range resource.LeftOut {
			if left.Missing == nil {
				continue
			}
			waits++
			if file.Names(usagefile.Of{Address: resource.Address, Type: resource.Type, Written: resource.WrittenAs}, left.Missing.Key) {
				named++
			}
		}
	}
	if waits == 0 {
		return ""
	}
	say := count(waits, "part waits", "parts wait") + " for a value the plan does not hold: "
	if named == waits {
		return say + "their keys are in " + cmp.Or(usagePath, defaultUsageFile) + ", with no value yet"
	}
	say += "costroid infra usage --plan " + shellWord(planPath)
	if pricesDir != "" {
		say += " --prices " + shellWord(pricesDir)
	}
	if usagePath != "" && usagePath != defaultUsageFile {
		say += " --usage " + shellWord(usagePath)
	}
	return say + " writes a usage file with a line for each"
}

// shellWord writes a path as one word of a shell.
func shellWord(path string) string {
	if path != "" && !strings.ContainsFunc(path, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._-+:@%,=", r))
	}) {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// withoutCharge counts the resources with no charge of their own: those that
// are free, and those another resource pays for.
func withoutCharge(r *estimate.Result) (free, partOf int) {
	free, _ = noCharge(r, false)
	partOf, _ = noCharge(r, true)
	return free, partOf
}

// sayNoCharge prints, under the figure, how many resources have no charge of
// their own, in the comment's words.
func sayNoCharge(stdout io.Writer, r *estimate.Result) {
	if known := (focusfile.EstimateNote{}).WithoutCharge(withoutCharge(r)).NoCharge(); known != "" {
		fmt.Fprintln(stdout, known)
	}
}

// fromBill counts the quantities of the resources, as they are after the
// change, that the usage file has from a bill.
func fromBill(r *estimate.Result) []focusfile.BillQuantities {
	var out []focusfile.BillQuantities
	for _, resource := range r.Resources {
		for _, quantity := range resource.FromBill {
			one := focusfile.BillQuantities{Month: quantity.Month, Own: 1}
			if quantity.Similar > 0 {
				one.Own, one.Similar = 0, 1
			}
			out = append(out, one)
		}
	}
	return focusfile.EstimateNote{}.WithBill(out).FromBill
}

// sayFromBill prints, under the figure, how many of its quantities are of a
// bill, in the comment's words.
func sayFromBill(stdout io.Writer, r *estimate.Result) {
	if said := (focusfile.EstimateNote{}).WithBill(fromBill(r)).Billed(); said != "" {
		fmt.Fprintln(stdout, said)
	}
}

// noCharge counts the resources with no charge of their own, those another
// resource pays for or those that are free, and lists them by type, as
// "2 azurerm_subnet, 1 azurerm_virtual_network".
func noCharge(r *estimate.Result, partOf bool) (n int, types string) {
	counts := map[string]int{}
	for _, resource := range r.Resources {
		if resource.Free == "" || (resource.PartOf != "") != partOf {
			continue
		}
		n++
		name := cmp.Or(resource.WrittenAs, resource.Type)
		if partOf {
			name += " of " + resource.PartOf
		}
		counts[name]++
	}
	var listed []string
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		listed = append(listed, fmt.Sprintf("%d %s", counts[name], name))
	}
	return n, strings.Join(listed, ", ")
}

// usageFile is the usage file an estimate of the plan reads: the one named, or
// else the one in the working directory, or else the one beside the plan. It is
// empty when there is none.
func usageFile(name, planPath string) string {
	if name != "" {
		return name
	}
	for _, path := range []string{defaultUsageFile, filepath.Join(filepath.Dir(planPath), defaultUsageFile)} {
		// One that is there and cannot be read is an error of the read.
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			return path
		}
	}
	return ""
}

// fromHere is a path as the working directory writes it, for the comment, where
// a repository's root says more than a runner's own directories.
func fromHere(path string) string {
	if !filepath.IsAbs(path) {
		return filepath.ToSlash(path)
	}
	here, err := os.Getwd()
	if err != nil {
		return filepath.ToSlash(path)
	}
	if relative, err := filepath.Rel(here, path); err == nil && filepath.IsLocal(relative) {
		path = relative
	}
	return filepath.ToSlash(path)
}

// readUsage reads the usage file usageFile found. Without one, every quantity
// a plan does not state is left out, or takes its mapping's fallback.
func readUsage(path string, set *mapping.Set) (*usagefile.File, error) {
	if path == "" {
		return &usagefile.File{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("usage file: %w", err)
	}
	file, err := usagefile.Parse(data)
	if err == nil {
		err = file.Check(usagefile.Types{Written: plan.WrittenType, Declared: set.Declared, Reads: set.Reads})
	}
	if err != nil {
		return nil, fmt.Errorf("usage file %s: %w", path, err)
	}
	return file, nil
}

// maxAstray bounds the addresses sayAstray names.
const maxAstray = 5

// sayAstray names the addresses of the usage file that no resource of the
// plan has, as one misspelt or without its instance key: what they state is
// read for nothing, and the resource meant is left out as if nothing was
// stated.
func sayAstray(stderr io.Writer, file *usagefile.File, of estimated, p *plan.Plan) {
	resources, instances := make([]usagefile.Of, len(p.Resources)), map[string]string{}
	for i, r := range p.Resources {
		resources[i] = estimate.UsageOf(r)
		if block := plan.BlockAddress(r.Address); instances[block] == "" {
			instances[block] = r.Address
		}
	}
	keys := file.Astray(resources, plan.WrittenType)
	if len(keys) == 0 {
		return
	}
	var named []string
	for _, key := range keys[:min(len(keys), maxAstray)] {
		if meant := instances[plan.BlockAddress(key)]; meant != "" {
			key += " (the plan has " + meant + ")"
		}
		named = append(named, key)
	}
	if more := len(keys) - len(named); more > 0 {
		named = append(named, fmt.Sprintf("%d more", more))
	}
	what := "1 address in the usage file names"
	if len(keys) > 1 {
		what = fmt.Sprintf("%d addresses in the usage file name", len(keys))
	}
	cli.Say(stderr, "costroid: %s no resource of plan %s, so nothing here reads the use stated there: %s\n", what, of.path, andList(named))
}

// sayLeftOut names, on stderr, each resource no price matched and each
// part left out of the figure, with the reason. Resources that share a part
// and a reason share a line. It counts the free resources by type, and says on
// one line what the use of a resource with no fixed charge adds.
func sayLeftOut(stderr io.Writer, r *estimate.Result) {
	if free, types := noCharge(r, false); free > 0 {
		cli.Say(stderr, "costroid: %s free by the provider's own pages: %s\n", count(free, "resource is", "resources are"), types)
	}
	if parts, types := noCharge(r, true); parts > 0 {
		cli.Say(stderr, "costroid: %s billed as part of another: %s\n", count(parts, "resource is", "resources are"), types)
	}
	var said sharedLines
	for _, resource := range r.Sorted() {
		if resource.Unsupported != "" {
			said.add(notPriced, "", resource.Unsupported, resource.Address, "")
			continue
		}
		if parts := resource.PricedAfterOnly(); len(parts) > 0 {
			said.add(pricedAfterOnly, strings.Join(parts, ", "), "", resource.Address, "")
		}
		if resource.ByUse {
			said.add(byUse, "", strings.Join(usageAdds(resource), ", "), resource.Address, "")
		}
		for _, left := range resource.LeftOut {
			switch {
			case resource.ByUse && left.Missing != nil:
			case left.Elsewhere:
				said.add(pricedElsewhere, left.Component, left.Reason, resource.Address, left.On)
			case left.Note:
				said.add(noteOnPart, left.Component, left.Reason, resource.Address, "")
			case len(left.Parts) > 1:
				said.add(partsLeftOut, left.Component, left.Reason, resource.Address, "")
			default:
				said.add(partLeftOut, left.Component, left.Reason, resource.Address, "")
			}
		}
	}
	for _, line := range said {
		line.say(stderr)
	}
}

// leftKind is what a line on stderr says of a resource or of its part.
type leftKind int

const (
	notPriced leftKind = iota
	pricedAfterOnly
	byUse
	pricedElsewhere
	noteOnPart
	partLeftOut
	partsLeftOut
)

// sharedLine is one line on stderr, and the resources it holds for.
type sharedLine struct {
	kind         leftKind
	part, reason string
	addresses    []string
	// on are the resources that price a part priced elsewhere.
	on []string
}

type sharedLines []*sharedLine

// add puts a resource on the line that says the same of others, or on a line
// of its own. Two resources priced on different ones share a line only as
// instances of one block, so that a line never mixes up which prices which.
func (l *sharedLines) add(kind leftKind, part, reason, address, on string) {
	n := slices.IndexFunc(*l, func(line *sharedLine) bool {
		return line.kind == kind && line.part == part && line.reason == reason &&
			(on == "" && len(line.on) == 0 || len(line.on) > 0 && ofBlock(line.on[0]) == ofBlock(on) && ofBlock(line.addresses[0]) == ofBlock(address))
	})
	if n < 0 {
		*l = append(*l, &sharedLine{kind: kind, part: part, reason: reason})
		n = len(*l) - 1
	}
	line := (*l)[n]
	line.addresses = append(line.addresses, address)
	if on != "" && !slices.Contains(line.on, on) {
		line.on = append(line.on, on)
	}
}

// say prints the line. One resource, or the instances of one block, stand at
// its start. Resources of several blocks are counted there and named at its
// end, after the reason.
func (l *sharedLine) say(stderr io.Writer) {
	if names := namesOfBlocks(l.addresses); len(names) == 1 {
		l.sayOfOne(stderr, names[0])
	} else {
		l.sayOfSeveral(stderr, count(len(l.addresses), "resource", "resources"), andList(names))
	}
}

func (l *sharedLine) sayOfOne(stderr io.Writer, name string) {
	switch l.kind {
	case notPriced:
		cli.Say(stderr, "costroid: %s is not priced: %s\n", name, l.reason)
	case pricedAfterOnly:
		cli.Say(stderr, "costroid: %s, %s: priced after the change and not before it, so what the change adds is not known, and an increase leaves it out\n", name, l.part)
	case byUse:
		cli.Say(stderr, "costroid: %s has no fixed monthly charge, and its use adds what the usage file states: %s\n", name, l.reason)
	case pricedElsewhere:
		cli.Say(stderr, "costroid: %s, %s, is priced on %s: %s\n", name, l.part, l.pricedOn(), l.reason)
	case noteOnPart:
		cli.Say(stderr, "costroid: %s, note on %s: %s\n", name, l.part, l.reason)
	case partLeftOut:
		cli.Say(stderr, "costroid: %s, %s, is left out: %s\n", name, l.part, l.reason)
	case partsLeftOut:
		cli.Say(stderr, "costroid: %s, %s, are left out: %s\n", name, l.part, l.reason)
	}
}

func (l *sharedLine) sayOfSeveral(stderr io.Writer, resources, names string) {
	reason := strings.TrimSuffix(l.reason, ".")
	switch l.kind {
	case notPriced:
		cli.Say(stderr, "costroid: %s are not priced: %s. The resources are %s\n", resources, reason, names)
	case pricedAfterOnly:
		cli.Say(stderr, "costroid: %s of %s: priced after the change and not before it, so what the change adds is not known, and an increase leaves it out. The resources are %s\n", l.part, resources, names)
	case byUse:
		cli.Say(stderr, "costroid: %s have no fixed monthly charge, and their use adds what the usage file states: %s. The resources are %s\n", resources, reason, names)
	case pricedElsewhere:
		cli.Say(stderr, "costroid: %s of %s, priced on %s: %s. The resources are %s\n", l.part, resources, l.pricedOn(), reason, names)
	case noteOnPart:
		cli.Say(stderr, "costroid: note on %s of %s: %s. %s\n", l.part, resources, reason, l.noted())
	case partLeftOut, partsLeftOut:
		cli.Say(stderr, "costroid: %s of %s, left out: %s. The resources are %s\n", l.part, resources, reason, names)
	}
}

// noted names the resources a note is about, and the first three alone of more:
// a note asks nothing of any of them.
func (l *sharedLine) noted() string {
	const most = 3
	if names := namesOfBlocks(l.addresses); len(names) > most {
		return "The first are " + andList(names[:most])
	} else {
		return "The resources are " + andList(names)
	}
}

// pricedOn names the resources that price the part, when the mapping and the
// plan tell them.
func (l *sharedLine) pricedOn() string {
	if len(l.on) == 0 {
		return "another resource"
	}
	return andList(namesOfBlocks(l.on))
}

// ofBlock is the name all the instances of a block share, as
// aws_nat_gateway.main[*]. A usage file names them all the same way.
func ofBlock(address string) string {
	return instances.ReplaceAllString(address, "[*]")
}

// namesOfBlocks names resources, the instances of one block together with
// their number: aws_nat_gateway.main[*] (2).
func namesOfBlocks(addresses []string) []string {
	number := map[string]int{}
	for _, address := range addresses {
		number[ofBlock(address)]++
	}
	var names []string
	for _, address := range addresses {
		switch block := ofBlock(address); number[block] {
		case 0:
		case 1:
			names = append(names, address)
		default:
			names = append(names, fmt.Sprintf("%s (%d)", block, number[block]))
			number[block] = 0
		}
	}
	return names
}

// andList joins names as a sentence does: a, b and c.
func andList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// usageAdds are the parts a resource's use adds, each with its usage key and
// unit price, as "secret operations (secret_operations, USD 0.03 per 10K)".
func usageAdds(resource estimate.Resource) []string {
	var adds []string
	for _, left := range resource.LeftOut {
		if left.Missing != nil {
			adds = append(adds, fmt.Sprintf("%s (%s, %s per %s)", left.Component, left.Missing.Key,
				comment.Money(left.Missing.Currency, left.Missing.UnitPrice.String()), left.Missing.Unit))
		}
	}
	return adds
}

// printEstimate writes the estimate as a table: each part after the change,
// priced or left out, then the month's figure before and after it.
func printEstimate(stdout io.Writer, r *estimate.Result) {
	w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "RESOURCE\tPART\tQUANTITY\tUNIT PRICE\tMONTHLY\tQUALITY")
	for _, resource := range r.Sorted() {
		if resource.Unsupported != "" {
			fmt.Fprintf(w, "%s\t\t\t\t\tnot priced\n", resource.Address)
			continue
		}
		if resource.ByUse {
			fmt.Fprintf(w, "%s\tfixed monthly charge\t\t\t%s\tby use\n", resource.Address, comment.Money("USD", "0"))
		}
		for _, part := range resource.After {
			fmt.Fprintf(w, "%s\t%s\t%s %s\t%s\t%s\t%s\n", resource.Address, part.Component, part.Quantity, part.Unit,
				comment.Money("USD", part.UnitPrice.String()), comment.Money("USD", part.Cost.String()), part.Quality)
		}
		for _, left := range resource.LeftOut {
			if resource.ByUse && left.Missing != nil {
				continue
			}
			state := "left out"
			switch {
			case left.Elsewhere && left.On != "":
				state = "priced on " + left.On
			case left.Elsewhere:
				state = "priced elsewhere"
			case left.Note:
				state = "note"
			}
			fmt.Fprintf(w, "%s\t%s\t\t\t\t%s\n", resource.Address, left.Component, state)
		}
		if resource.Deleted && len(resource.Before) > 0 {
			fmt.Fprintf(w, "%s\tremoved\t\t\t%s\t%s\n", resource.Address, comment.Money("USD", "0"), resource.Before[0].Quality)
		}
	}
	w.Flush()
	if before, after := r.Totals(); nonePriced(r) {
		// A figure of zero would read as a plan that costs nothing.
		fmt.Fprintf(stdout, "\nNo monthly figure for %s: no resource of the plan is priced.\n", r.Start.Format("2006-01"))
	} else {
		only := ""
		if of := comment.Covered(r.Covers); of != "" {
			only = " " + of
		}
		apart, unpriced := unknownMoves(r)
		moves, rest := monthMoves(before, after, apart, unpriced)
		fmt.Fprintf(stdout, "\n%s a month for %s (%d hours)%s: %s, from price bundle %s.%s\n",
			comment.Cents("USD", after.String()), r.Start.Format("2006-01"), r.Hours, only, moves, r.BundleID, rest)
	}
	sayFromBill(stdout, r)
	sayNoCharge(stdout, r)
	if unmatched, left := countLeftOut(r); unmatched+left > 0 {
		var counts []string
		if unmatched > 0 {
			counts = append(counts, count(unmatched, "resource", "resources"))
		}
		if left > 0 {
			counts = append(counts, count(left, "part", "parts"))
		}
		verb, their, each := "are", "their", "each"
		if unmatched+left == 1 {
			verb, their, each = "is", "its", "it"
		}
		fmt.Fprintf(stdout, "%s %s left out, and no figure here holds %s cost: stderr names %s.\n", strings.Join(counts, " and "), verb, their, each)
	}
	sayQualities(stdout, r)
}

// qualityWords says what each word of the table's last column means, in the
// order the table's reader meets them, the surest first.
var qualityWords = []struct {
	quality mapping.Quality
	means   string
}{
	{mapping.Complete, "the plan states every value"},
	{mapping.AssumedUsage, "a quantity comes from the usage file or from a stated assumption"},
	{mapping.DefaultedAttribute, "the plan does not know a value until apply, or the change takes it out, so a stated default stands in"},
}

// sayQualities prints, under the figure, what the words in the table's last
// column mean, those the table holds and no other. A table where each figure
// is complete needs no key.
func sayQualities(stdout io.Writer, r *estimate.Result) {
	var held []mapping.Quality
	for _, resource := range r.Resources {
		for _, part := range resource.After {
			held = append(held, part.Quality)
		}
	}
	if !slices.ContainsFunc(held, func(q mapping.Quality) bool { return q != mapping.Complete }) {
		return
	}
	var words []string
	for _, word := range qualityWords {
		if slices.Contains(held, word.quality) {
			words = append(words, fmt.Sprintf("%s: %s", word.quality, word.means))
		}
	}
	fmt.Fprintf(stdout, "QUALITY %s.\n", strings.Join(words, "; "))
}

func countLeftOut(r *estimate.Result) (unmatched, left int) {
	for _, resource := range r.Resources {
		if resource.Unsupported != "" {
			unmatched++
		}
		left += resource.Missed()
	}
	return unmatched, left
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
