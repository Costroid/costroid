package main

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/azure"
	"github.com/Costroid/costroid/internal/prices/google"
)

// passwordVariable holds the password of a signing key, under the name cosign
// reads, so one key serves both.
const passwordVariable = "COSIGN_PASSWORD"

var pricesGroup = cli.Group{
	Command: "prices",
	Summary: "prices builds cloud list prices into signed Parquet shards on your own machine, from the provider's public price list.",
	Subcommands: []cli.Row{
		{"build", "read the price list into a bundle of shards"},
		{"verify", "check a bundle against its manifest, offline"},
		{"lookup", "answer the one price a description matches"},
		{"key", "write a cosign key pair to sign bundles with"},
	},
	Example: []string{"costroid prices build --region eu-central-1,eu-central-1-ist-1 --out prices"},
}

var pricesUsage = cli.Page{
	Command: "prices",
	Summary: pricesGroup.Summary,
	Usage: []string{
		"costroid prices build --out DIR [--region REGION[,REGION]]",
		"                      [--service NAME[,NAME]] [--class CLASS[,CLASS]]",
		"                      [--sign-key FILE] [--price-list URL]",
		"                      [--provider aws|azure|google] [--for-plan FILE]",
		"                      [--usage FILE] [--at TIME] [--cache-key]",
		"costroid prices verify [--trust-key FILE] DIR",
		"costroid prices lookup --service NAME --region REGION [--class CLASS]",
		"                       [--provider aws|azure|google]",
		"                       [--where KEY=VALUE]... [--term KEY=VALUE]...",
		"                       [--tier-minimum N] [--at TIME] [--trust-key FILE] DIR",
		"costroid prices key --out NAME",
	},
	Examples: []string{
		"costroid prices build --region eu-central-1,eu-central-1-ist-1 --out prices",
		"costroid prices build --provider azure --region westeurope --out azure-prices",
		"costroid prices build --provider google --region europe-west3 \\",
		"    --out google-prices",
		"costroid prices build --for-plan plan.json --out prices",
		"costroid prices key --out costroid-prices",
		"costroid prices build --region eu-central-1 --out prices \\",
		"    --sign-key costroid-prices.key",
		"costroid prices verify --trust-key costroid-prices.pub prices",
		"costroid prices lookup --service AmazonEC2 --region eu-central-1 \\",
		"    --where 'Instance Type=m7i.large' --where 'Operating System=Linux' \\",
		"    --where Tenancy=Shared --where CapacityStatus=Used \\",
		"    --where 'Pre Installed S/W=NA' \\",
		"    --where 'License Model=No License required' prices",
	},
	Flags: []cli.Row{
		{"--region REGION", "with build, the provider's region codes to read, comma-separated; needed unless --for-plan names a plan"},
		{"--out DIR", "with build, the directory the bundle goes to"},
		{"--service NAME", "with build, the services to read, comma-separated, such as AmazonEC2, Virtual Machines with azure, or Compute Engine with google; the first families the estimator prices unless given, which the page below lists"},
		{"--class CLASS", "with build, ondemand, commitment and savingsplan, comma-separated; all three unless given, and --class ondemand,commitment leaves out the savings plan files"},
		{"--sign-key FILE", "with build, a cosign private key that signs the manifest"},
		{"--price-list URL", "with build, a mirror to read from: of " + aws.PriceList + ", with azure of " + azure.RetailPrices + ", or with google of " + google.CatalogAPI + "; for a plan of several, aws=URL,azure=URL,google=URL"},
		{"--provider NAME", "with build and lookup, the provider: aws unless given, azure or google"},
		{"--for-plan FILE", "with build, a plan or a directory of them, as infra estimate reads it: build only the services and places its resources are priced in, in place of --region, --service, --class and --provider"},
		{"--usage FILE", "with --for-plan, the usage file the estimate will read; " + defaultUsageFile + " in the working directory, or beside the plan, when it is there"},
		{"--at TIME", "with --for-plan, the moment the estimate will price, as 2006-01-02T15:04:05Z; now unless given"},
		{"--cache-key", "with --for-plan, print a key that names this release and the prices the plan needs, and build nothing: the same key means the same bundle on the same day"},
		{"--trust-key FILE", "with verify and lookup, the public key the bundle must be signed with; an unsigned bundle is then refused"},
		{"--service NAME", "with lookup, the service code of the price"},
		{"--region REGION", "with lookup, the region code of the price"},
		{"--class CLASS", "with lookup, ondemand, commitment or savingsplan; ondemand unless given, so a savings plan's rate is never a price unless asked for"},
		{"--where KEY=VALUE", "with lookup, a product attribute the price states, as x_CostroidSkuAttributes names it; repeat it for each"},
		{"--term KEY=VALUE", "with lookup, a term attribute the price states, as x_CostroidTermAttributes names it; repeat it for each"},
		{"--tier-minimum N", "with lookup, the QuantityTierMinimum of the tier"},
		{"--at TIME", "with lookup, the moment the price holds at, as 2006-01-02T15:04:05Z; now unless given"},
		{"--out NAME", "with key, writes NAME.key, the private half, and NAME.pub"},
	},
	Sections: []cli.Section{
		{Heading: "build", Body: []cli.Block{cli.Text(`build reads the provider's public prices for each service and region asked
for and writes, for each, an attribute table and one Parquet shard for each
class, in the shape of FOCUS 1.5's SkuPrice dataset. AWS's price list and
savings plan files and Azure's Retail Prices API need no account and no key.
Google's Cloud Billing Catalog API needs an API key, read from
COSTROID_GCP_API_KEY and sent only in a request header: a Google build also
writes the prices Google states once for every region, under global, and
those of each multi-region that holds a region asked for.
The bundle goes to a directory of its own under DIR, and DIR/CURRENT names it
only once every file is written, so a build that stops leaves the bundle in use
as it was. A service with no prices for a region is named, never priced at
zero. Prices stay on your machine: Costroid publishes none.

With --for-plan, build reads the plan through the mappings infra estimate
prices it with, and builds only the services and places they need, on-demand:
for a plan of instances and a NAT gateway in eu-central-1, one price list. A
subnet of the plan in a Local Zone adds the Local Zone's prices of the same
services. A plan with no resource a mapping prices builds nothing, names each
resource, and exits 0. A plan with Google resources and no key builds the rest
and says what Google needs.`)}},
		{Heading: "verify", Body: []cli.Block{cli.Text(`verify checks each shard's size, SHA-256 and row count against the manifest,
with no network. With --trust-key it also checks the manifest's signature, and
refuses an unsigned bundle or one another key signed. The signature is
cosign's, in no transparency log, so cosign verify-blob --key checks it too
with --insecure-ignore-tlog=true.`)}},
		{Heading: "lookup", Body: []cli.Block{cli.Text(`lookup prints the one price that states every attribute given and holds at
--at, with the bundle it came from. When several prices match, it prints none:
it names them and the attributes that tell them apart, and exits 1. It checks
the shard's SHA-256 against the manifest first, and says so when the bundle's
signature was not checked.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{passwordVariable, "the private key's password: prices key seals the key it writes with it, and build opens --sign-key with it; no password when unset"},
		{google.KeyVariable, "the Google API key a google build reads the Cloud Billing Catalog API with, from a project with the Cloud Billing API enabled; never written to a shard, a manifest, a log line or an error"},
	}},
	Exits: []cli.Row{
		{"0", "built, written, or every shard matches"},
		{"1", "verify: a shard or the signature does not match, or the bundle has an older layout; lookup: no one price matches; the lines say why"},
		cli.UsageExit,
		{"125", "not done, and the line on stderr says why"},
	},
	Docs: "prices",
}.String()

func pricesCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, pricesGroup)
		return exitUsage
	}
	var err error
	switch args[0] {
	case "build":
		err = pricesBuild(ctx, args[1:], time.Now, stdout, stderr)
	case "verify":
		var failed bool
		failed, err = pricesVerify(args[1:], stdout, stderr)
		if err == nil && failed {
			return exitRejected
		}
	case "lookup":
		var refused bool
		refused, err = pricesLookup(args[1:], time.Now, stdout, stderr)
		if err == nil && refused {
			return exitRejected
		}
	case "key":
		err = pricesKey(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, pricesUsage)
		return 0
	default:
		err = pricesGroup.Unknown(args[0])
	}
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		return cli.Fail(stderr, err)
	}
	return 0
}

// list reads a comma-separated flag value, without blanks or repeats.
func list(flagName, value string) ([]string, error) {
	var out []string
	for item := range strings.SplitSeq(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			return nil, fmt.Errorf("%s %q has an empty item", flagName, value)
		}
		if !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	return out, nil
}

// buildMemory and lookupMemory are the soft memory limits a build and a
// lookup run under unless GOMEMLIMIT names one.
const (
	buildMemory  = 768 << 20
	lookupMemory = 64 << 20
)

func pricesBuild(ctx context.Context, args []string, now func() time.Time, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("prices build", flag.ContinueOnError)
	regions := set.String("region", "", "")
	out := set.String("out", "", "")
	services := set.String("service", "", "")
	classes := set.String("class", strings.Join(prices.Classes, ","), "")
	signKey := set.String("sign-key", "", "")
	priceList := set.String("price-list", "", "")
	provider := set.String("provider", aws.Provider, "")
	forPlan := set.String("for-plan", "", "")
	usagePath := set.String("usage", "", "")
	at := set.String("at", "", "")
	cacheKey := set.Bool("cache-key", false, "")
	if err := parseFlags(set, args, pricesUsage, stdout, stderr); err != nil {
		return err
	}
	if err := cli.NoArgument(set); err != nil {
		return err
	}
	build := priceBuild{out: *out}
	if *forPlan != "" {
		named := map[string]bool{}
		set.Visit(func(f *flag.Flag) { named[f.Name] = true })
		for _, name := range []string{"region", "service", "class", "provider"} {
			if named[name] {
				return cli.Mistaken("prices", fmt.Errorf("--for-plan picks the services and places from the plan, so it takes no --%s", name))
			}
		}
		if !*cacheKey && *out == "" {
			return cli.Mistaken("prices", errors.New("prices build --for-plan needs --out, the directory the bundle goes to, or --cache-key"))
		}
		needs, err := planNeeds(*forPlan, *usagePath, *at, now, stderr)
		if err != nil {
			return err
		}
		if *cacheKey {
			if len(needs) > 0 {
				fmt.Fprintln(stdout, needsKey(needs, os.Getenv(google.KeyVariable) != ""))
			}
			return nil
		}
		if len(needs) == 0 {
			return nil
		}
		build.providers = buildsOf(needs)
		*regions = strings.Join(build.named(func(b *providerBuild) []string { return b.regions }), ",")
		*services = strings.Join(build.named(func(b *providerBuild) []string { return b.services }), ",")
		*classes = strings.Join(build.named(func(b *providerBuild) []string { return b.classes }), ",")
	} else {
		named := map[string]bool{}
		set.Visit(func(f *flag.Flag) { named[f.Name] = true })
		for _, name := range []string{"usage", "at", "cache-key"} {
			if named[name] {
				return cli.Mistaken("prices", fmt.Errorf("--%s is for --for-plan, which names the plan", name))
			}
		}
	}
	switch {
	case *regions == "":
		return cli.Mistaken("prices", errors.New("prices build needs --region, the regions to read, such as --region eu-central-1: every region of AWS is several gigabytes"))
	case *out == "":
		return cli.Mistaken("prices", errors.New("prices build needs --out, the directory the bundle goes to"))
	case *provider != aws.Provider && *provider != azure.Provider && *provider != google.Provider:
		return cli.Mistaken("prices", fmt.Errorf("--provider %q: this release builds the prices of aws, azure and google", *provider))
	case *provider == google.Provider && *forPlan == "" && os.Getenv(google.KeyVariable) == "":
		return cli.Mistaken("prices", errors.New(google.NeedsKey))
	}
	var err error
	if build.mirrors, err = mirrorsOf(*priceList, *provider); err != nil {
		return cli.Mistaken("prices", err)
	}
	defaults := aws.Services
	switch *provider {
	case azure.Provider:
		defaults = azure.Services
	case google.Provider:
		defaults = google.Services
	}
	var regionList, serviceList, classList []string
	if regionList, err = list("--region", *regions); err != nil {
		return cli.Mistaken("prices", err)
	}
	if serviceList, err = list("--service", cmp.Or(*services, strings.Join(defaults, ","))); err != nil {
		return cli.Mistaken("prices", err)
	}
	if classList, err = list("--class", *classes); err != nil {
		return cli.Mistaken("prices", err)
	}
	for _, class := range classList {
		if !slices.Contains(prices.Classes, class) {
			return cli.Mistaken("prices", fmt.Errorf("--class %q: a class is ondemand, commitment or savingsplan", class))
		}
	}
	if *signKey != "" {
		text, err := os.ReadFile(*signKey)
		if err != nil {
			return err
		}
		if build.key, err = prices.SigningKey(text, []byte(os.Getenv(passwordVariable))); err != nil {
			return fmt.Errorf("--sign-key %s: %w", *signKey, err)
		}
	}
	if build.providers == nil {
		build.providers = []*providerBuild{{provider: *provider, services: serviceList, regions: regionList, classes: classList}}
	}
	started := now()
	manifest, err := build.writeShards(ctx, now, stderr)
	if err != nil {
		return err
	}
	printBuilt(stdout, *out, manifest, *signKey, now().Sub(started))
	return nil
}

// priceBuild is one build of price shards: what each provider's build reads,
// where the bundle goes, the mirrors it reads in place of the providers' own
// price lists, by provider, and the key that signs it, if any.
type priceBuild struct {
	providers []*providerBuild
	out       string
	mirrors   map[string]string
	key       *ecdsa.PrivateKey
}

// named lists what the builds of all providers read, each name once.
func (b *priceBuild) named(of func(*providerBuild) []string) []string {
	var names []string
	for _, p := range b.providers {
		names = append(names, of(p)...)
	}
	return slices.Compact(slices.Sorted(slices.Values(names)))
}

// buildsOf is what each provider's build reads for the prices a plan needs.
func buildsOf(needs []estimate.Need) []*providerBuild {
	var builds []*providerBuild
	for _, need := range needs {
		i := slices.IndexFunc(builds, func(b *providerBuild) bool { return b.provider == need.Provider })
		if i < 0 {
			builds = append(builds, &providerBuild{provider: need.Provider, only: map[[2]string]bool{}, localZonesOf: map[[2]string]bool{}})
			if need.Provider == azure.Provider {
				builds[len(builds)-1].narrow = azure.ForPlan
			}
			i = len(builds) - 1
		}
		b := builds[i]
		b.only[[2]string{need.Service, need.Location}] = true
		if need.LocalZones {
			b.localZonesOf[[2]string{need.Service, need.Location}] = true
		}
		b.services, b.regions, b.classes = append(b.services, need.Service), append(b.regions, need.Location), append(b.classes, need.Class)
	}
	slices.SortFunc(builds, func(a, b *providerBuild) int { return strings.Compare(a.provider, b.provider) })
	for _, b := range builds {
		b.services = slices.Compact(slices.Sorted(slices.Values(b.services)))
		b.regions = slices.Compact(slices.Sorted(slices.Values(b.regions)))
		b.classes = slices.Compact(slices.Sorted(slices.Values(b.classes)))
	}
	return builds
}

// writeShards reads the price lists and writes the bundle.
func (b *priceBuild) writeShards(ctx context.Context, now func() time.Time, stderr io.Writer) (*prices.Manifest, error) {
	if os.Getenv("GOMEMLIMIT") == "" {
		// A build holds about 600 MB of rows for EC2 and its savings plans
		// in one large region. Without a limit the collector lets the heap
		// double before it runs, past 1 GiB; at this one it holds about
		// 800 MB and takes about a tenth longer.
		defer debug.SetMemoryLimit(debug.SetMemoryLimit(buildMemory))
	}
	builder, err := prices.NewBuilder(b.out)
	if err != nil {
		return nil, err
	}
	defer builder.Abort()
	classes := b.named(func(b *providerBuild) []string { return b.classes })
	var sources []prices.Source
	var absent, needsKey []prices.Absent
	var providers []string
	for _, p := range b.providers {
		if p.provider == google.Provider && os.Getenv(google.KeyVariable) == "" {
			// A plan's Google resources wait for a key: the bundle names
			// each service and region it set aside, so the estimate names
			// the key, and the rest is built. Only --for-plan comes here:
			// --provider google without the key is refused above.
			cli.Say(stderr, "costroid: %s; the plan's Google resources are left out of this bundle\n", google.NeedsKey)
			for _, pair := range slices.SortedFunc(maps.Keys(p.only), func(a, b [2]string) int {
				return cmp.Or(strings.Compare(a[0], b[0]), strings.Compare(a[1], b[1]))
			}) {
				needsKey = append(needsKey, prices.Absent{Provider: google.Provider, Service: pair[0], Region: pair[1]})
			}
			continue
		}
		providers = append(providers, p.provider)
		var built []prices.Source
		var missing []prices.Absent
		if p.provider == aws.Provider {
			var result aws.Result
			result, err = aws.Build(ctx, aws.Options{
				PriceList: b.mirrors[p.provider], Now: now, Regions: p.regions, Services: p.services, Classes: p.classes, Only: p.only, LocalZonesOf: p.localZonesOf,
				Reading: func(service, region string, bytes int64) {
					cli.Say(stderr, "costroid: reading %s %s, %s\n", service, region, size(bytes))
				},
			}, builder)
			built, missing = result.Sources, result.Absent
			if len(result.Added) > 0 {
				classes = result.Classes
				cli.Say(stderr, "costroid: --class savingsplan builds the %s prices too: a Savings Plans rate takes the product attributes of the on-demand price it discounts\n", strings.Join(result.Added, ", "))
			}
		} else if p.provider == google.Provider {
			var result google.Result
			result, err = google.Build(ctx, google.Options{
				Endpoint: b.mirrors[p.provider], Key: os.Getenv(google.KeyVariable), Now: now, Locations: p.regions, Services: p.services, Classes: p.classes, Only: p.only,
				Reading: func(service string) {
					cli.Say(stderr, "costroid: reading %s, every region, a page a second\n", service)
				},
			}, builder)
			built = result.Sources
		} else {
			var result azure.Result
			result, err = azure.Build(ctx, azure.Options{
				Endpoint: b.mirrors[p.provider], Now: now, Regions: p.regions, Services: p.services, Classes: p.classes, Only: p.only, Narrow: p.narrow,
				Reading: func(service, region string) {
					cli.Say(stderr, "costroid: reading %s %s, a page a second\n", service, region)
				},
				Waiting: func(reason string, wait time.Duration) {
					cli.Say(stderr, "costroid: the Azure Retail Prices API did not give a page (%s), so it is asked again in %s\n", reason, waitText(wait))
				},
			}, builder)
			built = result.Sources
		}
		if err != nil {
			return nil, err
		}
		if len(b.providers) > 1 {
			for i := range built {
				built[i].Provider = p.provider
			}
			for i := range missing {
				missing[i].Provider = p.provider
			}
		}
		sources, absent = append(sources, built...), append(absent, missing...)
	}
	return builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: version, Commit: commit},
		BuiltAt:   now().UTC().Format(prices.TimeLayout),
		Request: prices.Request{Provider: strings.Join(providers, ","), Services: b.named(func(b *providerBuild) []string { return b.services }),
			Regions: b.named(func(b *providerBuild) []string { return b.regions }), Classes: slices.Sorted(slices.Values(classes))},
		Sources:  sources,
		Absent:   absent,
		NeedsKey: needsKey,
	}, b.key)
}

// printBuilt says what the build wrote: a line for each shard and attribute
// table; for each source, the rows it stated twice, the rates it could not
// join to a SKU, the prices it left out and how it was read; for each class
// asked for, the services and regions that hold none of it; for each service
// and region with no price list, a line; then the total and the signature.
func printBuilt(stdout io.Writer, out string, m *prices.Manifest, signKey string, took time.Duration) {
	versions := map[string]string{}
	for _, source := range m.Sources {
		versions[source.URL] = source.Version
	}
	var rows, bytes int64
	var shards, tables int
	table := [][]string{}
	for _, shard := range m.Shards {
		if shard.Class == prices.AttributesClass {
			table = append(table, []string{shard.Provider, shard.Service, shard.Region, shard.Class, fmt.Sprintf("%d sets", shard.Rows), size(shard.Bytes), "product attributes"})
			tables++
		} else {
			table = append(table, []string{shard.Provider, shard.Service, shard.Region, shard.Class, fmt.Sprintf("%d rows", shard.Rows), size(shard.Bytes), "price list " + versions[shard.Source]})
			rows += shard.Rows
			shards++
		}
		bytes += shard.Bytes
	}
	lacking := map[[3]string][]string{}
	for _, source := range m.Sources {
		if source.DuplicateRows > 0 {
			table = append(table, []string{m.ProviderOf(source.Provider), source.Service, source.Region, "-", fmt.Sprintf("%d %s the price list states twice, kept once", source.DuplicateRows, plural("row", int(source.DuplicateRows)))})
		}
		if source.Unjoined > 0 {
			table = append(table, []string{m.ProviderOf(source.Provider), source.Service, source.Region, prices.ClassSavingsPlan, fmt.Sprintf("%d %s for a SKU the price list does not state, kept with the attributes the rate names", source.Unjoined, plural("rate", int(source.Unjoined)))})
		}
		if source.LeftOut > 0 {
			table = append(table, []string{m.ProviderOf(source.Provider), source.Service, source.Region, "-", fmt.Sprintf("%d Dev/Test %s left out", source.LeftOut, plural("price", int(source.LeftOut)))})
		}
		if source.Unread > 0 {
			table = append(table, []string{m.ProviderOf(source.Provider), source.Service, source.Region, "-", fmt.Sprintf("%d %s of a shape this build cannot read left out", source.Unread, plural("price", int(source.Unread)))})
			for _, reason := range source.UnreadReasons {
				table = append(table, []string{m.ProviderOf(source.Provider), source.Service, source.Region, "-", "left out: " + reason})
			}
			if more := source.Unread - int64(len(source.UnreadReasons)); more > 0 {
				table = append(table, []string{m.ProviderOf(source.Provider), source.Service, source.Region, "-", fmt.Sprintf("left out: %d more, not named", more)})
			}
		}
		if source.Note != "" {
			table = append(table, []string{m.ProviderOf(source.Provider), source.Service, source.Region, "-", source.Note})
		}
		if source.SavingsPlans {
			if source.NotAsked > 0 {
				table = append(table, []string{m.ProviderOf(source.Provider), source.Service, source.Region, prices.ClassSavingsPlan, fmt.Sprintf("%d %s for a service or region not asked for left out", source.NotAsked, plural("rate", int(source.NotAsked)))})
			}
			// Its rates sit in the shards of the services they discount.
			continue
		}
		for _, class := range m.Request.Classes {
			at := prices.ShardPath(m.ProviderOf(source.Provider), source.Service, source.Region, class)
			if !slices.ContainsFunc(m.Shards, func(s prices.Shard) bool { return s.Path == at }) {
				lacking[[3]string{m.ProviderOf(source.Provider), class, source.Region}] = append(lacking[[3]string{m.ProviderOf(source.Provider), class, source.Region}], source.Service)
			}
		}
	}
	for _, key := range slices.SortedFunc(maps.Keys(lacking), func(a, b [3]string) int {
		return cmp.Or(strings.Compare(a[0], b[0]), strings.Compare(a[1], b[1]), strings.Compare(a[2], b[2]))
	}) {
		table = append(table, []string{key[0], "-", key[2], key[1], "no prices of this class for " + strings.Join(lacking[key], ", ")})
	}
	for _, absent := range m.Absent {
		table = append(table, []string{m.ProviderOf(absent.Provider), absent.Service, absent.Region, "-", "no price list for this region"})
	}
	for _, set := range m.NeedsKey {
		table = append(table, []string{set.Provider, set.Service, set.Region, "-", "set aside: the prices need an API key"})
	}
	printTable(stdout, table)
	fmt.Fprintf(stdout, "wrote %d %s and %d attribute %s, %d rows, %s, to %s in %s\n", shards, plural("shard", shards), tables, plural("table", tables), rows, size(bytes), filepath.Join(out, m.BundleID), took.Round(time.Second))
	if m.Signer == nil {
		fmt.Fprintln(stdout, "unsigned: no --sign-key was named, so a reader checks the shards' hashes and no signature")
		return
	}
	public := strings.TrimSuffix(signKey, ".key") + ".pub"
	fmt.Fprintf(stdout, "signed with key sha256:%s; check it offline with: costroid prices verify --trust-key %s %s\n", m.Signer.KeySHA256[:8], public, out)
}

// printTable sets each column as wide as its widest cell. The last cell of a
// row is never padded.
// printMatches prints, under an ambiguous lookup's reason, each price named
// with its value of the attributes that tell the prices apart, so that the
// next --where or --term can name one. It prints up to ten attributes, and
// "-" for one a price does not state.
func printMatches(stdout io.Writer, refusal *prices.Refusal) {
	columns := min(len(refusal.Deciding), 10)
	if columns == 0 || len(refusal.Matches) == 0 {
		return
	}
	// The empty first cell indents the table by two spaces.
	table := [][]string{append([]string{""}, refusal.Deciding[:columns]...)}
	for _, match := range refusal.Matches {
		row := []string{""}
		for _, value := range match.Values[:columns] {
			row = append(row, cmp.Or(value, "-"))
		}
		table = append(table, row)
	}
	printTable(stdout, table)
}

func printTable(stdout io.Writer, table [][]string) {
	widths := map[int]int{}
	for _, row := range table {
		for i, cell := range row[:len(row)-1] {
			widths[i] = max(widths[i], len(cell))
		}
	}
	for _, row := range table {
		var line strings.Builder
		for i, cell := range row {
			if i == len(row)-1 {
				line.WriteString(cell)
				break
			}
			fmt.Fprintf(&line, "%-*s  ", widths[i], cell)
		}
		fmt.Fprintln(stdout, line.String())
	}
}

// size gives a byte count in MB to one decimal, or in kB below a megabyte.
func size(bytes int64) string {
	if bytes < 1_000_000 {
		return fmt.Sprintf("%d kB", (bytes+500)/1000)
	}
	tenths := (bytes + 50_000) / 100_000
	return fmt.Sprintf("%d.%d MB", tenths/10, tenths%10)
}

// pricesVerify checks a bundle and answers whether it failed the check.
func pricesVerify(args []string, stdout, stderr io.Writer) (bool, error) {
	set := flag.NewFlagSet("prices verify", flag.ContinueOnError)
	trustKey := set.String("trust-key", "", "")
	if err := parseFlags(set, args, pricesUsage, stdout, stderr); err != nil {
		return false, err
	}
	if set.NArg() != 1 {
		return false, cli.Mistaken("prices", errors.New("prices verify takes one directory: a bundle, or the --out of a build"))
	}
	trust, err := readTrustKey(*trustKey)
	if err != nil {
		return false, err
	}
	bundle, err := prices.Open(set.Arg(0), trust)
	var mismatch *prices.SignatureMismatch
	var layout *prices.LayoutMismatch
	if errors.As(err, &mismatch) || errors.As(err, &layout) {
		fmt.Fprintf(stdout, "fail  %s\n", err.Error())
		return true, nil
	}
	if err != nil {
		return false, err
	}
	failed := map[string]string{}
	for _, problem := range bundle.Verify() {
		var shard *prices.ShardMismatch
		if !errors.As(problem, &shard) {
			return false, problem
		}
		failed[shard.Path] = shard.Reason
	}
	for _, shard := range bundle.Manifest.Shards {
		if reason, ok := failed[shard.Path]; ok {
			fmt.Fprintf(stdout, "fail  %s: %s\n", shard.Path, reason)
			continue
		}
		unit := "rows"
		if shard.Class == prices.AttributesClass {
			unit = "sets"
		}
		fmt.Fprintf(stdout, "ok    %s  %d %s\n", shard.Path, shard.Rows, unit)
	}
	m := bundle.Manifest
	if len(failed) > 0 {
		fmt.Fprintf(stdout, "bundle %s: %d of %d shards do not match the manifest\n", m.BundleID, len(failed), len(m.Shards))
		return true, nil
	}
	switch {
	case bundle.Checked:
		fmt.Fprintf(stdout, "bundle %s: %d %s the manifest, signed with key sha256:%s\n", m.BundleID, len(m.Shards), matchWord(len(m.Shards)), m.Signer.KeySHA256[:8])
	case m.Signer != nil:
		fmt.Fprintf(stdout, "bundle %s: %d %s the manifest; it names key sha256:%s, and no --trust-key was named to check the signature\n", m.BundleID, len(m.Shards), matchWord(len(m.Shards)), m.Signer.KeySHA256[:8])
	default:
		fmt.Fprintf(stdout, "bundle %s: %d %s the manifest; the bundle is unsigned, so no signature was checked\n", m.BundleID, len(m.Shards), matchWord(len(m.Shards)))
	}
	return false, nil
}

// readTrustKey reads the public key --trust-key names, or none when it names
// no file.
func readTrustKey(name string) (*ecdsa.PublicKey, error) {
	if name == "" {
		return nil, nil
	}
	text, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	key, err := prices.TrustKey(text)
	if err != nil {
		return nil, fmt.Errorf("--trust-key %s: %w", name, err)
	}
	return key, nil
}

// pricesLookup prints the one price a query matches, and answers whether the
// bundle refused the query.
func pricesLookup(args []string, now func() time.Time, stdout, stderr io.Writer) (bool, error) {
	if os.Getenv("GOMEMLIMIT") == "" {
		// A lookup in EC2's shards of us-east-1 holds less than 64 MiB live,
		// and without a limit the collector lets the heap double: a lookup
		// that matched past 1,000 prices peaked at 144 MB resident, and at
		// 102 MB under this limit, in the same time.
		defer debug.SetMemoryLimit(debug.SetMemoryLimit(lookupMemory))
	}
	set := flag.NewFlagSet("prices lookup", flag.ContinueOnError)
	q := prices.Query{Provider: aws.Provider, Attributes: map[string]string{}, Term: map[string]string{}}
	set.StringVar(&q.Service, "service", "", "")
	set.StringVar(&q.Region, "region", "", "")
	set.StringVar(&q.Class, "class", prices.ClassOnDemand, "")
	set.StringVar(&q.Provider, "provider", aws.Provider, "")
	set.Func("where", "", pairInto("--where", q.Attributes))
	set.Func("term", "", pairInto("--term", q.Term))
	set.StringVar(&q.TierMinimum, "tier-minimum", "", "")
	at := set.String("at", "", "")
	trustKey := set.String("trust-key", "", "")
	if err := parseFlags(set, args, pricesUsage, stdout, stderr); err != nil {
		return false, err
	}
	switch {
	case set.NArg() != 1:
		return false, cli.Mistaken("prices", errors.New("prices lookup takes one directory: a bundle, or the --out of a build"))
	case q.Service == "" || q.Region == "":
		return false, cli.Mistaken("prices", errors.New("prices lookup needs --service and --region, such as --service AmazonEC2 --region eu-central-1"))
	case !slices.Contains(prices.Classes, q.Class):
		return false, cli.Mistaken("prices", fmt.Errorf("--class %q: a class is ondemand, commitment or savingsplan", q.Class))
	}
	q.At = now().UTC()
	if *at != "" {
		parsed, err := prices.ParseTime(*at)
		if err != nil {
			return false, cli.Mistaken("prices", fmt.Errorf("--at %q: %w", *at, err))
		}
		q.At = parsed
	}
	trust, err := readTrustKey(*trustKey)
	if err != nil {
		return false, err
	}
	bundle, err := prices.Open(set.Arg(0), trust)
	var mismatch *prices.SignatureMismatch
	var layout *prices.LayoutMismatch
	if errors.As(err, &mismatch) || errors.As(err, &layout) {
		fmt.Fprintf(stdout, "no price: %s\n", err.Error())
		return true, nil
	}
	if err != nil {
		return false, err
	}
	answer, err := bundle.Lookup(q)
	var refusal *prices.Refusal
	if errors.As(err, &refusal) {
		fmt.Fprintf(stdout, "no price: %s\n", refusal.Reason)
		printMatches(stdout, refusal)
		return true, nil
	}
	if err != nil {
		return false, err
	}
	printRow(stdout, answer.Row)
	fmt.Fprintf(stdout, "from bundle %s, manifest sha256:%s\n", answer.BundleID, answer.ManifestSHA256[:8])
	if note := prices.SetAsideNote(q.Provider, answer.SetAside); note != "" {
		fmt.Fprintf(stdout, "left out: %s\n", note)
	}
	if answer.Unsigned != "" {
		fmt.Fprintf(stdout, "unsigned: %s\n", answer.Unsigned)
	}
	return false, nil
}

// pairInto reads a KEY=VALUE flag into pairs. A key given twice is refused,
// because a price states one value for it.
func pairInto(flagName string, pairs map[string]string) func(string) error {
	return func(value string) error {
		key, val, ok := strings.Cut(value, "=")
		switch {
		case !ok || key == "":
			return fmt.Errorf("takes KEY=VALUE, not %q", value)
		case pairs[key] != "":
			return fmt.Errorf("names %s twice", key)
		}
		pairs[key] = val
		return nil
	}
}

// printRow prints a price's columns that hold a value, one a line, by their
// FOCUS names.
func printRow(stdout io.Writer, r prices.Row) {
	table := [][]string{}
	add := func(name string, value *string) {
		if value != nil {
			table = append(table, []string{name, *value})
		}
	}
	add("SkuPriceId", &r.SkuPriceId)
	add("SkuId", &r.SkuId)
	add("UnitPrice", &r.UnitPrice)
	add("PricingCurrency", &r.PricingCurrency)
	add("PricingUnit", &r.PricingUnit)
	add("QuantityTierMinimum", &r.QuantityTierMinimum)
	add("QuantityTierMaximum", r.QuantityTierMaximum)
	add("ChargeCategory", &r.ChargeCategory)
	add("CommitmentDiscountCategory", r.CommitmentDiscountCategory)
	add("PurchaseDurationType", r.PurchaseDurationType)
	add("PurchasePaymentModel", r.PurchasePaymentModel)
	add("SkuPriceEffectiveStart", r.SkuPriceEffectiveStart)
	add("SkuPriceEffectiveEnd", r.SkuPriceEffectiveEnd)
	add("SkuPriceDescription", &r.SkuPriceDescription)
	add("x_CostroidPriceBasis", &r.PriceBasis)
	add("x_CostroidProviderUnit", &r.ProviderUnit)
	add("x_CostroidTermAttributes", &r.TermAttributes)
	add("x_CostroidSourceUrl", &r.SourceUrl)
	add("x_CostroidSourceVersion", &r.SourceVersion)
	printTable(stdout, table)
}

// matchWord is "shard matches" or "shards match".
func matchWord(n int) string {
	if n == 1 {
		return "shard matches"
	}
	return "shards match"
}

func pricesKey(args []string, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("prices key", flag.ContinueOnError)
	out := set.String("out", "", "")
	if err := parseFlags(set, args, pricesUsage, stdout, stderr); err != nil {
		return err
	}
	if err := cli.NoArgument(set); err != nil {
		return err
	}
	if *out == "" {
		return cli.Mistaken("prices", errors.New("prices key needs --out NAME: it writes NAME.key and NAME.pub"))
	}
	password, given := os.LookupEnv(passwordVariable)
	private, public, err := prices.NewKeyPair([]byte(password))
	if err != nil {
		return err
	}
	if err := writePrivate(*out+".key", private); err != nil {
		return err
	}
	if err := writeNew(*out+".pub", string(public)); err != nil {
		os.Remove(*out + ".key")
		return err
	}
	fmt.Fprintf(stdout, "wrote %s.key, the private half, and %s.pub, the public half\n", *out, *out)
	if !given || password == "" {
		cli.Say(stderr, "costroid: the private half has no password: set %s before key to give it one\n", passwordVariable)
	}
	return nil
}

// writePrivate writes a private key that only its owner can read, to a file
// that must not be there yet.
func writePrivate(name string, data []byte) error {
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

// waitText is a wait as a person reads it: whole minutes as 1 minute or 4
// minutes, and any other in seconds.
func waitText(wait time.Duration) string {
	if wait >= time.Minute && wait%time.Minute == 0 {
		return count(int(wait/time.Minute), "minute", "minutes")
	}
	return count(int(wait/time.Second), "second", "seconds")
}

// planNeeds answers the groups of prices an estimate of the plan reads. A
// plan that needs none is said so, with each resource no mapping prices.
func planNeeds(planPath, usagePath, at string, now func() time.Time, stderr io.Writer) ([]estimate.Need, error) {
	moment := now().UTC()
	if at != "" {
		var err error
		if moment, err = prices.ParseTime(at); err != nil {
			return nil, cli.Mistaken("prices", fmt.Errorf("--at %q: %w", at, err))
		}
	}
	info, err := os.Stat(planPath)
	if err != nil {
		return nil, fmt.Errorf("--for-plan: %w", err)
	}
	ask := estimateAsk{planPath: planPath, usagePath: usagePath, moment: moment}
	if !info.IsDir() {
		return needsOf(ask, stderr)
	}
	found, err := readPlanDirectory(planPath)
	if err == nil && len(found.projects) == 0 && !found.reported {
		err = fmt.Errorf("the directory %s %w", planPath, errNoPlans)
	}
	if err != nil {
		return nil, fmt.Errorf("--for-plan: %w", err)
	}
	if ask.mappings, err = mapping.Open(mappings.Files); err != nil {
		return nil, err
	}
	return found.neededBy(ask, stderr), nil
}

// needsOf is what one plan needs at the moment it is asked of.
func needsOf(ask estimateAsk, stderr io.Writer) ([]estimate.Need, error) {
	planPath := ask.planPath
	data, err := os.ReadFile(planPath)
	if err != nil {
		return nil, fmt.Errorf("--for-plan: %w", err)
	}
	p, err := parsePlan(planPath, data, ask.within)
	if errors.Is(err, plan.ErrUnchanged) {
		cli.Say(stderr, "costroid: the change set %s holds no change, so no prices were built\n", planPath)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	set, err := ask.mappingsFor(p)
	if err != nil {
		return nil, err
	}
	file, err := readUsage(usageFile(ask.usagePath, planPath), set)
	if err != nil {
		return nil, err
	}
	needs, unmapped, err := estimate.Needs(p, set, file, ask.moment)
	if err != nil {
		return nil, err
	}
	if len(needs) == 0 {
		for _, resource := range unmapped {
			cli.Say(stderr, "costroid: %s is not priced: no mapping prices %s of %s yet\n", resource.Address, resource.Type, resource.Provider)
		}
		cli.Say(stderr, "costroid: no resource of plan %s is one a mapping prices, so no prices were built\n", planPath)
	}
	return needs, nil
}

// needsKey names this release and the prices a plan needs, for a cache: the
// same key on the same day is the same bundle. A plan with Google resources
// is built without their prices when COSTROID_GCP_API_KEY is not set, so
// whether it is set, never its value, is part of the key: a bundle built
// without it is never the one a later run with it reads.
func needsKey(needs []estimate.Need, googleKey bool) string {
	sum := sha256.New()
	for _, need := range needs {
		fmt.Fprintf(sum, "%s\t%s\t%s\t%s\t%t\n", need.Provider, need.Service, need.Location, need.Class, need.LocalZones)
	}
	if !googleKey && slices.ContainsFunc(needs, func(need estimate.Need) bool { return need.Provider == google.Provider }) {
		fmt.Fprintln(sum, "without "+google.KeyVariable)
	}
	return fmt.Sprintf("costroid-prices-v1-%s-%x", version, sum.Sum(nil)[:8])
}

// providerBuild is what one provider's build reads: its services, regions
// and classes, and for a plan only the pairs it names and, of Azure, only
// the products its resources are priced from.
type providerBuild struct {
	provider                   string
	services, regions, classes []string
	only, localZonesOf         map[[2]string]bool
	narrow                     map[string]string
}

// mirrorsOf reads --price-list: a mirror's URL, for the build's provider or,
// with --for-plan, for aws; or provider=URL items, comma-separated, as
// aws=http://127.0.0.1:8080,azure=http://127.0.0.1:8081,google=http://127.0.0.1:8082.
func mirrorsOf(text, provider string) (map[string]string, error) {
	mirrors := map[string]string{}
	if text == "" {
		return mirrors, nil
	}
	for _, item := range strings.Split(text, ",") {
		name, address, named := strings.Cut(item, "=")
		if !named {
			name, address = provider, item
		}
		switch {
		case name != aws.Provider && name != azure.Provider && name != google.Provider:
			return nil, fmt.Errorf("--price-list %q: %s is not a provider this release builds, aws, azure or google", text, name)
		case !strings.HasPrefix(address, "https://") && !strings.HasPrefix(address, "http://"):
			return nil, fmt.Errorf("--price-list %q: a mirror is an http or https URL", text)
		case mirrors[name] != "":
			return nil, fmt.Errorf("--price-list %q names two mirrors of %s", text, name)
		}
		mirrors[name] = address
	}
	return mirrors, nil
}
