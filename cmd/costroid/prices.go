package main

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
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
		"costroid prices build --region REGION[,REGION] --out DIR",
		"                      [--service NAME[,NAME]] [--class CLASS[,CLASS]]",
		"                      [--sign-key FILE] [--price-list URL] [--provider aws]",
		"costroid prices verify [--trust-key FILE] DIR",
		"costroid prices lookup --service NAME --region REGION [--class CLASS]",
		"                       [--where KEY=VALUE]... [--term KEY=VALUE]...",
		"                       [--tier-minimum N] [--at TIME] [--trust-key FILE] DIR",
		"costroid prices key --out NAME",
	},
	Examples: []string{
		"costroid prices build --region eu-central-1,eu-central-1-ist-1 --out prices",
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
		{"--region REGION", "with build, the provider's region codes to read, comma-separated"},
		{"--out DIR", "with build, the directory the bundle goes to"},
		{"--service NAME", "with build, the service codes to read, comma-separated, such as AmazonEC2; nine services unless given, which the page below lists"},
		{"--class CLASS", "with build, ondemand, commitment or both, comma-separated; both unless given"},
		{"--sign-key FILE", "with build, a cosign private key that signs the manifest"},
		{"--price-list URL", "with build, a mirror of " + aws.PriceList + " to read from"},
		{"--provider NAME", "with build, the provider: aws"},
		{"--trust-key FILE", "with verify and lookup, the public key the bundle must be signed with; an unsigned bundle is then refused"},
		{"--service NAME", "with lookup, the service code of the price"},
		{"--region REGION", "with lookup, the region code of the price"},
		{"--class CLASS", "with lookup, ondemand or commitment; ondemand unless given"},
		{"--where KEY=VALUE", "with lookup, a product attribute the price states, as x_CostroidSkuAttributes names it; repeat it for each"},
		{"--term KEY=VALUE", "with lookup, a term attribute the price states, as x_CostroidTermAttributes names it; repeat it for each"},
		{"--tier-minimum N", "with lookup, the QuantityTierMinimum of the tier"},
		{"--at TIME", "with lookup, the moment the price holds at, as 2006-01-02T15:04:05Z; now unless given"},
		{"--out NAME", "with key, writes NAME.key, the private half, and NAME.pub"},
	},
	Sections: []cli.Section{
		{Heading: "build", Body: []cli.Block{cli.Text(`build reads the provider's public price list for each service and region
asked for, one file at a time, as a stream, and writes one Parquet shard for
each service, region and class, in the shape of FOCUS 1.5's SkuPrice dataset.
AWS needs no account and no key. The bundle goes to a directory of its own
under DIR, and DIR/CURRENT names it only once every file is written, so a build
that stops leaves the bundle in use as it was. A service with no price list for
a region is named, never priced at zero. Prices stay on your machine: Costroid
publishes none.`)}},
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
	}},
	Exits: []cli.Row{
		{"0", "built, written, or every shard matches"},
		{"1", "verify: a shard or the signature does not match; lookup: no one price matches; the lines say why"},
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

func pricesBuild(ctx context.Context, args []string, now func() time.Time, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("prices build", flag.ContinueOnError)
	regions := set.String("region", "", "")
	out := set.String("out", "", "")
	services := set.String("service", strings.Join(aws.Services, ","), "")
	classes := set.String("class", strings.Join(prices.Classes, ","), "")
	signKey := set.String("sign-key", "", "")
	priceList := set.String("price-list", aws.PriceList, "")
	provider := set.String("provider", aws.Provider, "")
	if err := parseFlags(set, args, pricesUsage, stdout, stderr); err != nil {
		return err
	}
	if err := cli.NoArgument(set); err != nil {
		return err
	}
	switch {
	case *regions == "":
		return cli.Mistaken("prices", errors.New("prices build needs --region, the regions to read, such as --region eu-central-1: every region of AWS is several gigabytes"))
	case *out == "":
		return cli.Mistaken("prices", errors.New("prices build needs --out, the directory the bundle goes to"))
	case *provider != aws.Provider:
		return cli.Mistaken("prices", fmt.Errorf("--provider %q: this release builds the prices of aws", *provider))
	case !strings.HasPrefix(*priceList, "https://") && !strings.HasPrefix(*priceList, "http://"):
		return cli.Mistaken("prices", fmt.Errorf("--price-list %q: a mirror is an http or https URL", *priceList))
	}
	opts := aws.Options{PriceList: *priceList, Now: now}
	var err error
	if opts.Regions, err = list("--region", *regions); err != nil {
		return cli.Mistaken("prices", err)
	}
	if opts.Services, err = list("--service", *services); err != nil {
		return cli.Mistaken("prices", err)
	}
	if opts.Classes, err = list("--class", *classes); err != nil {
		return cli.Mistaken("prices", err)
	}
	for _, class := range opts.Classes {
		if !slices.Contains(prices.Classes, class) {
			return cli.Mistaken("prices", fmt.Errorf("--class %q: a class is ondemand or commitment", class))
		}
	}
	var key *ecdsa.PrivateKey
	if *signKey != "" {
		text, err := os.ReadFile(*signKey)
		if err != nil {
			return err
		}
		if key, err = prices.SigningKey(text, []byte(os.Getenv(passwordVariable))); err != nil {
			return fmt.Errorf("--sign-key %s: %w", *signKey, err)
		}
	}
	builder, err := prices.NewBuilder(*out)
	if err != nil {
		return err
	}
	defer builder.Abort()
	opts.Reading = func(service, region string, bytes int64) {
		cli.Say(stderr, "costroid: reading %s %s, %s\n", service, region, size(bytes))
	}
	started := now()
	result, err := aws.Build(ctx, opts, builder)
	if err != nil {
		return err
	}
	manifest, err := builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: version, Commit: commit},
		BuiltAt:   now().UTC().Format(prices.TimeLayout),
		Request:   prices.Request{Provider: aws.Provider, Services: slices.Sorted(slices.Values(opts.Services)), Regions: slices.Sorted(slices.Values(opts.Regions)), Classes: slices.Sorted(slices.Values(opts.Classes))},
		Sources:   result.Sources,
		Absent:    result.Absent,
	}, key)
	if err != nil {
		return err
	}
	printBuilt(stdout, *out, manifest, *signKey, now().Sub(started))
	return nil
}

// printBuilt says what the build wrote: a line for each shard, for rows a
// price list states twice, for each class a price list held no price of, and
// for each service and region with no price list, then the total and the
// signature.
func printBuilt(stdout io.Writer, out string, m *prices.Manifest, signKey string, took time.Duration) {
	versions := map[string]string{}
	for _, source := range m.Sources {
		versions[source.URL] = source.Version
	}
	var rows, bytes int64
	table := [][]string{}
	for _, shard := range m.Shards {
		table = append(table, []string{shard.Provider, shard.Service, shard.Region, shard.Class, fmt.Sprintf("%d rows", shard.Rows), size(shard.Bytes), "price list " + versions[shard.Source]})
		rows += shard.Rows
		bytes += shard.Bytes
	}
	for _, source := range m.Sources {
		if source.DuplicateRows > 0 {
			table = append(table, []string{m.Request.Provider, source.Service, source.Region, "-", fmt.Sprintf("%d %s the price list states twice, kept once", source.DuplicateRows, plural("row", int(source.DuplicateRows)))})
		}
		for _, class := range m.Request.Classes {
			at := prices.ShardPath(m.Request.Provider, source.Service, source.Region, class)
			if !slices.ContainsFunc(m.Shards, func(s prices.Shard) bool { return s.Path == at }) {
				table = append(table, []string{m.Request.Provider, source.Service, source.Region, class, "no " + class + " prices in the price list"})
			}
		}
	}
	for _, absent := range m.Absent {
		table = append(table, []string{m.Request.Provider, absent.Service, absent.Region, "-", "no price list for this region"})
	}
	printTable(stdout, table)
	fmt.Fprintf(stdout, "wrote %d %s, %d rows, %s, to %s in %s\n", len(m.Shards), plural("shard", len(m.Shards)), rows, size(bytes), filepath.Join(out, m.BundleID), took.Round(time.Second))
	if m.Signer == nil {
		fmt.Fprintln(stdout, "unsigned: no --sign-key was named, so a reader checks the shards' hashes and no signature")
		return
	}
	public := strings.TrimSuffix(signKey, ".key") + ".pub"
	fmt.Fprintf(stdout, "signed with key sha256:%s; check it offline with: costroid prices verify --trust-key %s %s\n", m.Signer.KeySHA256[:8], public, out)
}

// printTable sets each column as wide as its widest cell. The last cell of a
// row is never padded.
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
	if errors.As(err, &mismatch) {
		fmt.Fprintf(stdout, "fail  %s\n", mismatch.Error())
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
		fmt.Fprintf(stdout, "ok    %s  %d rows\n", shard.Path, shard.Rows)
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
	set := flag.NewFlagSet("prices lookup", flag.ContinueOnError)
	q := prices.Query{Provider: aws.Provider, Attributes: map[string]string{}, Term: map[string]string{}}
	set.StringVar(&q.Service, "service", "", "")
	set.StringVar(&q.Region, "region", "", "")
	set.StringVar(&q.Class, "class", prices.ClassOnDemand, "")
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
		return false, cli.Mistaken("prices", fmt.Errorf("--class %q: a class is ondemand or commitment", q.Class))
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
	if errors.As(err, &mismatch) {
		fmt.Fprintf(stdout, "no price: %s\n", mismatch.Reason)
		return true, nil
	}
	if err != nil {
		return false, err
	}
	answer, err := bundle.Lookup(q)
	var refusal *prices.Refusal
	if errors.As(err, &refusal) {
		fmt.Fprintf(stdout, "no price: %s\n", refusal.Reason)
		return true, nil
	}
	if err != nil {
		return false, err
	}
	printRow(stdout, answer.Row)
	fmt.Fprintf(stdout, "from bundle %s, manifest sha256:%s\n", answer.BundleID, answer.ManifestSHA256[:8])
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
	add("x_CostroidProviderUnit", &r.ProviderUnit)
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
