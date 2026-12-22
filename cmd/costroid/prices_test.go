package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
	"github.com/Costroid/costroid/internal/prices/azure/azuretest"
)

// servePriceList serves an invented EC2 price list of rows records for
// eu-central-1 over HTTP, for --price-list.
func servePriceList(t *testing.T, rows int) string {
	t.Helper()
	server := httptest.NewServer(awstest.NewPriceList(map[[2]string][]byte{
		{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", rows, awstest.Header, awstest.Record),
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestPricesBuildsVerifiesAndLooksUpAnUnsignedBundle(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(passwordVariable, "")
	list := servePriceList(t, 16)
	code, stdout, stderr := execute(t, "prices", "build", "--region", "eu-central-1", "--service", "AmazonEC2", "--out", "prices", "--price-list", list)
	if code != 0 {
		t.Fatalf("build: exit %d, stderr:\n%s", code, stderr)
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if last := lines[len(lines)-1]; !strings.HasPrefix(last, "unsigned: ") {
		t.Errorf("an unsigned build's last line is %q", last)
	}
	if !strings.Contains(stdout, "wrote 2 shards and 1 attribute table, 16 rows") || !strings.Contains(stderr, "costroid: reading AmazonEC2 eu-central-1, ") {
		t.Errorf("build printed:\n%s\nand on stderr:\n%s", stdout, stderr)
	}

	code, stdout, _ = execute(t, "prices", "verify", "prices")
	if code != 0 || !strings.Contains(stdout, "3 shards match the manifest; the bundle is unsigned, so no signature was checked") {
		t.Errorf("verify: exit %d:\n%s", code, stdout)
	}

	code, stdout, _ = execute(t, "prices", "lookup", "--service", "AmazonEC2", "--region", "eu-central-1", "--where", "Instance Type=m7i.large", "prices")
	if code != 0 || !strings.Contains(stdout, "TESTSKU000000000.JRTCKXETXF.6YS6EN2CT7") || !strings.Contains(stdout, "unsigned: the price comes from an unsigned bundle") {
		t.Errorf("lookup: exit %d:\n%s", code, stdout)
	}
	code, stdout, _ = execute(t, "prices", "lookup", "--service", "AmazonEC2", "--region", "eu-central-1", "--class", "commitment", "--where", "Instance Type=m7i.large", "prices")
	if code != exitRejected || !strings.HasPrefix(stdout, "no price: 3 prices match: ") ||
		!strings.Contains(stdout, "\n  term LeaseContractLength  term OfferTermCode  term PurchaseOption  term PurchasePaymentModel\n") ||
		!strings.Contains(stdout, "\n  3 yr                      TERM000002          Partial Upfront      Partial Upfront\n") {
		t.Errorf("a lookup three prices match: exit %d:\n%s", code, stdout)
	}
	code, stdout, _ = execute(t, "prices", "lookup", "--service", "AmazonRDS", "--region", "eu-central-1", "prices")
	if code != exitRejected || !strings.Contains(stdout, "holds no ondemand prices of aws AmazonRDS in eu-central-1") {
		t.Errorf("a lookup of a service not built: exit %d:\n%s", code, stdout)
	}
}

func TestPricesVerifyNamesTheShardWhoseByteChangedAndExitsOne(t *testing.T) {
	t.Chdir(t.TempDir())
	if code, _, stderr := execute(t, "prices", "build", "--region", "eu-central-1", "--service", "AmazonEC2", "--out", "prices", "--price-list", servePriceList(t, 16)); code != 0 {
		t.Fatalf("build: exit %d, stderr:\n%s", code, stderr)
	}
	current, err := os.ReadFile(filepath.Join("prices", "CURRENT"))
	if err != nil {
		t.Fatal(err)
	}
	shard := filepath.Join("prices", strings.TrimSpace(string(current)), "aws", "AmazonEC2", "eu-central-1", "ondemand.parquet")
	data, err := os.ReadFile(shard)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 1
	if err := os.WriteFile(shard, data, 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := execute(t, "prices", "verify", "prices")
	if code != exitRejected || !strings.Contains(stdout, "fail  aws/AmazonEC2/eu-central-1/ondemand.parquet: sha256 ") || !strings.Contains(stdout, "ok    aws/AmazonEC2/eu-central-1/commitment.parquet") {
		t.Errorf("verify of a changed shard: exit %d:\n%s", code, stdout)
	}
	code, stdout, _ = execute(t, "prices", "lookup", "--service", "AmazonEC2", "--region", "eu-central-1", "--where", "Instance Type=m7i.large", "prices")
	if code != exitFailure || stdout != "" {
		t.Errorf("a lookup over a changed shard: exit %d:\n%s", code, stdout)
	}
}

func TestPricesKeySignsABundleThatVerifiesOnlyWithItsPublicHalf(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(passwordVariable, "an invented password")
	for _, name := range []string{"ours", "theirs"} {
		if code, _, stderr := execute(t, "prices", "key", "--out", name); code != 0 || stderr != "" {
			t.Fatalf("key --out %s: exit %d, stderr:\n%s", name, code, stderr)
		}
	}
	if info, err := os.Stat("ours.key"); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("ours.key: %v, %v", info, err)
	}
	if code, _, stderr := execute(t, "prices", "key", "--out", "ours"); code != exitFailure || !strings.Contains(stderr, "exists") {
		t.Errorf("key over a key: exit %d, stderr:\n%s", code, stderr)
	}
	code, stdout, stderr := execute(t, "prices", "build", "--region", "eu-central-1", "--service", "AmazonEC2", "--out", "prices", "--price-list", servePriceList(t, 16), "--sign-key", "ours.key")
	if code != 0 || !strings.Contains(stdout, "check it offline with: costroid prices verify --trust-key ours.pub prices") {
		t.Fatalf("a signed build: exit %d:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if code, stdout, _ := execute(t, "prices", "verify", "--trust-key", "ours.pub", "prices"); code != 0 || !strings.Contains(stdout, "3 shards match the manifest, signed with key sha256:") {
		t.Errorf("verify with the signing key: exit %d:\n%s", code, stdout)
	}
	if code, stdout, _ := execute(t, "prices", "verify", "--trust-key", "theirs.pub", "prices"); code != exitRejected || !strings.Contains(stdout, "not by the trust key") {
		t.Errorf("verify with another key: exit %d:\n%s", code, stdout)
	}
	if code, stdout, _ := execute(t, "prices", "lookup", "--trust-key", "ours.pub", "--service", "AmazonEC2", "--region", "eu-central-1", "--where", "Instance Type=m7i.large", "prices"); code != 0 || strings.Contains(stdout, "unsigned") {
		t.Errorf("a lookup over a checked signature: exit %d:\n%s", code, stdout)
	}

	t.Setenv(passwordVariable, "another password")
	if code, _, stderr := execute(t, "prices", "build", "--region", "eu-central-1", "--service", "AmazonEC2", "--out", "prices", "--price-list", servePriceList(t, 16), "--sign-key", "ours.key"); code != exitFailure || !strings.Contains(stderr, "--sign-key ours.key: the password does not open the private key") {
		t.Errorf("a build with the wrong password: exit %d, stderr:\n%s", code, stderr)
	}

	// A manifest that is no longer JSON, and a signature removed, are a
	// signature that does not hold: exit 1, never a bundle that could not be
	// read.
	current, err := os.ReadFile(filepath.Join("prices", "CURRENT"))
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join("prices", strings.TrimSpace(string(current)))
	manifest, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(bundle, "manifest.json"), append([]byte("["), manifest[1:]...), 0o644)
	if code, stdout, stderr := execute(t, "prices", "verify", "--trust-key", "ours.pub", "prices"); code != exitRejected || !strings.Contains(stdout, "does not hold the trust key's signature") {
		t.Errorf("verify of a manifest that is no longer JSON: exit %d:\n%s%s", code, stdout, stderr)
	}
	os.WriteFile(filepath.Join(bundle, "manifest.json"), manifest, 0o644)
	os.Remove(filepath.Join(bundle, "manifest.sig"))
	if code, stdout, stderr := execute(t, "prices", "verify", "--trust-key", "ours.pub", "prices"); code != exitRejected || !strings.Contains(stdout, "has no manifest.sig") {
		t.Errorf("verify of a bundle whose signature was removed: exit %d:\n%s%s", code, stdout, stderr)
	}
	if code, stdout, _ := execute(t, "prices", "lookup", "--trust-key", "ours.pub", "--service", "AmazonEC2", "--region", "eu-central-1", "prices"); code != exitRejected || !strings.HasPrefix(stdout, "no price: bundle ") {
		t.Errorf("lookup in a bundle whose signature was removed: exit %d:\n%s", code, stdout)
	}
}

// TestThePricesPageChecksASignatureAsItSays runs the page's lines that check a
// signed bundle with no Costroid: openssl's always, and cosign's where cosign
// is installed. Where it is not, the line must still tell cosign that the
// signature is in no transparency log.
func TestThePricesPageChecksASignatureAsItSays(t *testing.T) {
	var lines []string
	for _, body := range docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/prices.md", Heading: "Sign a bundle", Language: "sh"}) {
		if strings.Contains(body, "verify-blob") {
			lines = strings.Split(body, "\n")
		}
	}
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "cosign verify-blob --insecure-ignore-tlog=true ") {
		t.Fatalf("the page's lines that check a signature read:\n%s", strings.Join(lines, "\n"))
	}
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("openssl is not on PATH")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv(passwordVariable, "an invented password")
	if code, _, stderr := execute(t, "prices", "key", "--out", "costroid-prices"); code != 0 {
		t.Fatalf("key: exit %d, stderr:\n%s", code, stderr)
	}
	if code, _, stderr := execute(t, "prices", "build", "--region", "eu-central-1", "--service", "AmazonEC2", "--out", "prices", "--price-list", servePriceList(t, 16), "--sign-key", "costroid-prices.key"); code != 0 {
		t.Fatalf("build: exit %d, stderr:\n%s", code, stderr)
	}
	current, err := os.ReadFile(filepath.Join("prices", "CURRENT"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "cosign ") {
			if _, err := exec.LookPath("cosign"); err != nil {
				t.Log("cosign is not on PATH, so its line is not run")
				continue
			}
		}
		command := exec.Command("sh", "-c", strings.ReplaceAll(line, "<bundle id>", strings.TrimSpace(string(current))))
		if out, err := command.CombinedOutput(); err != nil || (strings.Contains(line, "verify") && !strings.Contains(string(out), "Verified OK")) {
			t.Errorf("%s: %v\n%s", line, err, out)
		}
	}
}

func TestPricesBuildSaysHowManyRowsItKeptOnce(t *testing.T) {
	t.Chdir(t.TempDir())
	repeating := func(region string, n int) []string { return awstest.Record(region, n%8) }
	server := httptest.NewServer(awstest.NewPriceList(map[[2]string][]byte{
		{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 10, awstest.Header, repeating),
	}))
	defer server.Close()
	code, stdout, stderr := execute(t, "prices", "build", "--region", "eu-central-1", "--service", "AmazonEC2", "--out", "prices", "--price-list", server.URL)
	if code != 0 || !strings.Contains(stdout, "2 rows the price list states twice, kept once") || !strings.Contains(stdout, "8 rows") {
		t.Errorf("build of a list that repeats two rows: exit %d:\n%s%s", code, stdout, stderr)
	}
}

func TestPricesVerifyAndLookupRefuseABundleOfTheFirstLayoutNamingIt(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(passwordVariable, "")
	if code, _, stderr := execute(t, "prices", "build", "--region", "eu-central-1", "--service", "AmazonEC2", "--out", "prices", "--price-list", servePriceList(t, 8)); code != 0 {
		t.Fatalf("build: exit %d:\n%s", code, stderr)
	}
	current, err := os.ReadFile(filepath.Join("prices", "CURRENT"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join("prices", strings.TrimSpace(string(current)), "manifest.json")
	text, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte(strings.Replace(string(text), prices.Schema, "costroid.price-bundle/v1", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "the bundle has layout costroid.price-bundle/v1, and this costroid reads costroid.price-bundle/v2: build it again with costroid prices build"
	if code, stdout, _ := execute(t, "prices", "verify", "prices"); code != exitRejected || stdout != "fail  "+want+"\n" {
		t.Errorf("verify of a first-layout bundle: exit %d:\n%s", code, stdout)
	}
	if code, stdout, _ := execute(t, "prices", "lookup", "--service", "AmazonEC2", "--region", "eu-central-1", "prices"); code != exitRejected || stdout != "no price: "+want+"\n" {
		t.Errorf("lookup in a first-layout bundle: exit %d:\n%s", code, stdout)
	}
}

// TestPricesBuildForAPlanOfTwoCloudsReadsEachFromItsList builds the prices
// of a plan that holds AWS and Azure resources, each provider's from the
// price list --price-list names for it, reading of Azure's Storage only its
// disks, and estimates the plan as the whole bundle does.
func TestPricesBuildForAPlanOfTwoCloudsReadsEachFromItsList(t *testing.T) {
	awsList := httptest.NewServer(estimatetest.PriceList(t))
	t.Cleanup(awsList.Close)
	retail := estimatetest.RetailPrices(t)
	azureList := httptest.NewServer(retail)
	t.Cleanup(azureList.Close)
	whole, plan := estimatetest.Bundle(t), goldenPlan(t, "two-clouds")
	t.Chdir(t.TempDir())
	code, stdout, stderr := execute(t, "prices", "build", "--for-plan", plan, "--out", "prices", "--price-list", "aws="+awsList.URL+",azure="+azureList.URL+"/api/retail/prices")
	if code != 0 {
		t.Fatalf("build: exit %d, stderr:\n%s", code, stderr)
	}
	var files []string
	for _, match := range regexp.MustCompile(`costroid: reading (.+?), `).FindAllStringSubmatch(stderr, -1) {
		files = append(files, match[1])
	}
	// Two services of one region are read at once, so in either order.
	slices.Sort(files)
	if want := []string{"AWSDataTransfer eu-central-1", "AWSDataTransfer eu-central-1-ist-1", "AmazonEC2 eu-central-1", "AmazonEC2 eu-central-1-ist-1", "AmazonVPC eu-central-1", "AmazonVPC eu-central-1-ist-1", "Bandwidth westeurope", "Storage westeurope", "Virtual Machines westeurope"}; !slices.Equal(files, want) {
		t.Errorf("the build read %q, want %q:\n%s\n%s", files, want, stdout, stderr)
	}
	storage := slices.IndexFunc(retail.Requests, func(r string) bool { return strings.Contains(r, "Storage") })
	if storage < 0 || !strings.Contains(retail.Requests[storage], "%20and%20%28contains%28productName%2C%20%27Managed%20Disks%27%29") {
		t.Errorf("Azure was asked %q", retail.Requests)
	}
	estimates := map[string]string{}
	for name, bundle := range map[string]string{"plan": "prices", "whole": whole} {
		code, table, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z")
		if code != 0 {
			t.Fatalf("estimate from %s: exit %d: %s", name, code, stderr)
		}
		_, figure, _ := strings.Cut(table, "\n\n")
		figure, _, _ = strings.Cut(figure, ", from price bundle")
		estimates[name] = strings.Split(table, "\n\n")[0] + "\n" + figure
	}
	if estimates["plan"] != estimates["whole"] || !strings.Contains(estimates["plan"], "aws_instance.web ") || !strings.Contains(estimates["plan"], "azurerm_managed_disk.data ") {
		t.Errorf("from the plan's prices:\n%s\nfrom every price:\n%s", estimates["plan"], estimates["whole"])
	}
	for list, want := range map[string]string{
		"gcp=http://127.0.0.1:9":                        "gcp is not a provider this release builds, aws, azure or google",
		"aws=ftp://127.0.0.1:9":                         "a mirror is an http or https URL",
		"aws=http://127.0.0.1:9,aws=http://127.0.0.1:9": "names two mirrors of aws",
	} {
		code, _, stderr := execute(t, "prices", "build", "--for-plan", plan, "--out", "x", "--price-list", list)
		if code != exitUsage || !strings.Contains(stderr, want) {
			t.Errorf("--price-list %s: exit %d: %s", list, code, stderr)
		}
	}
}

func TestPricesBuildsAzurePricesAndLooksUpASavingsPlanRateOnlyByItsClass(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(passwordVariable, "")
	items := make([]map[string]any, 12)
	for i := range items {
		items[i] = azuretest.Item("Virtual Machines", "westeurope", i)
	}
	items[7]["reservationTerm"] = "18 Months"
	// The same size as Spot and as Low Priority, each a meter of its own.
	for n, kind := range []string{"Spot", "Low Priority"} {
		other := maps.Clone(items[0])
		other["meterId"] = fmt.Sprintf("00000000-0000-4000-8000-%012d", 100+n)
		other["meterName"], other["skuName"] = "D0 invented "+kind, "D0 "+kind
		other["retailPrice"], other["unitPrice"] = json.Number("0.02"), json.Number("0.02")
		delete(other, "savingsPlan")
		items = append(items, other)
	}
	server := httptest.NewServer(&azuretest.Server{Parts: map[[2]string][]map[string]any{{"Virtual Machines", "westeurope"}: items}})
	t.Cleanup(server.Close)
	code, stdout, stderr := execute(t, "prices", "build", "--provider", "azure", "--region", "westeurope", "--service", "Virtual Machines", "--out", "prices", "--price-list", server.URL+"/api/retail/prices")
	if code != 0 || !strings.Contains(stdout, "azure  Virtual Machines  westeurope  savingsplan") || !strings.Contains(stdout, "1 Dev/Test price left out") ||
		!strings.Contains(stdout, "1 price of a shape this build cannot read left out") ||
		!strings.Contains(stdout, `left out: meter 00000000-0000-4000-8000-000000000003: the reservation term "18 Months", which this build does not read`) {
		t.Fatalf("an Azure build: exit %d:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	where := []string{"prices", "lookup", "--provider", "azure", "--service", "Virtual Machines", "--region", "westeurope", "--where", "armSkuName=Standard_D0", "--where", "skuId=TESTPRODUCT/0000"}
	code, stdout, _ = execute(t, append(where, "prices")...)
	if code != 0 || !strings.Contains(stdout, "UnitPrice                 0.1000") ||
		!strings.Contains(stdout, "\nleft out: 2 Spot or Low Priority prices match and are left out: name meterName or skuName with --where to ask for one\n") {
		t.Errorf("an on-demand lookup: exit %d:\n%s", code, stdout)
	}
	// Named by its meter, a Spot price is the answer, and nothing is left out.
	code, stdout, _ = execute(t, slices.Concat(where[:len(where)-2], []string{"--where", "meterName=D0 invented Spot", "prices"})...)
	if code != 0 || !strings.Contains(stdout, "UnitPrice                 0.02") || strings.Contains(stdout, "left out:") {
		t.Errorf("a Spot lookup: exit %d:\n%s", code, stdout)
	}
	code, stdout, _ = execute(t, slices.Concat(where[:len(where)-2], []string{"--where", "skuName=D0 Low Priority", "prices"})...)
	if code != 0 || !strings.Contains(stdout, "00000000-0000-4000-8000-000000000101") || strings.Contains(stdout, "left out:") {
		t.Errorf("a Low Priority lookup: exit %d:\n%s", code, stdout)
	}
	code, stdout, _ = execute(t, append(where, "--class", "savingsplan", "--term", "term=3 Years", "prices")...)
	if code != 0 || !strings.Contains(stdout, "UnitPrice                   0.05") || !strings.Contains(stdout, "CommitmentDiscountCategory  Spend") {
		t.Errorf("a savings plan lookup: exit %d:\n%s", code, stdout)
	}
	// A reservation is paid at once or monthly: the payment model picks one.
	reserved := []string{"prices", "lookup", "--provider", "azure", "--service", "Virtual Machines", "--region", "westeurope", "--class", "commitment", "--where", "armSkuName=Standard_D1", "--where", "skuId=TESTPRODUCT/0001"}
	code, stdout, _ = execute(t, append(reserved, "prices")...)
	if code != exitRejected || !strings.Contains(stdout, "name one of term PurchasePaymentModel to pick one\n  term PurchasePaymentModel\n  All Upfront\n  No Upfront\n") {
		t.Errorf("a reservation with no payment model: exit %d:\n%s", code, stdout)
	}
	// Two prices share the SKU: the refusal shows what tells them apart.
	code, stdout, _ = execute(t, "prices", "lookup", "--provider", "azure", "--service", "Virtual Machines", "--region", "westeurope", "--where", "armSkuName=Standard_D0", "prices")
	if code != exitRejected || !strings.Contains(stdout, "; name one of skuId to pick one; 2 Spot or Low Priority prices match and are left out: name meterName or skuName with --where to ask for one\n  skuId\n  TESTPRODUCT/0000\n  TESTPRODUCT/0001\n") {
		t.Errorf("a lookup two prices match: exit %d:\n%s", code, stdout)
	}
	code, stdout, _ = execute(t, append(reserved, "--term", "PurchasePaymentModel=No Upfront", "prices")...)
	if code != 0 || !strings.Contains(stdout, "PurchasePaymentModel        No Upfront") {
		t.Errorf("a reservation paid monthly: exit %d:\n%s", code, stdout)
	}
}

func TestAnAmbiguousLookupPrintsADashForAnAttributeAMatchDoesNotState(t *testing.T) {
	var out strings.Builder
	printMatches(&out, &prices.Refusal{Deciding: []string{"License", "Operating System"}, Matches: []prices.Match{
		{SkuPriceId: "A", Values: []string{"", "Linux"}},
		{SkuPriceId: "B", Values: []string{"SQL Std", "Windows"}},
	}})
	if want := "  License  Operating System\n  -        Linux\n  SQL Std  Windows\n"; out.String() != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out.String(), want)
	}
}

// TestPricesBuildForAPlanReadsOnlyWhatThePlanNeeds builds the prices of the
// lb-typical golden from the fixture price list: Elastic Load Balancing, its
// addresses and its data transfer in Frankfurt and Istanbul, and no EC2 or
// EKS file. The estimate from it
// prices the plan as the estimate from the whole fixture bundle does. The
// cache key is the same for the same needs and another for another plan's,
// and a plan no mapping prices builds nothing and says so.
func TestPricesBuildForAPlanReadsOnlyWhatThePlanNeeds(t *testing.T) {
	server := httptest.NewServer(estimatetest.PriceList(t))
	t.Cleanup(server.Close)
	whole, lb, minimal, typical := estimatetest.Bundle(t), goldenPlan(t, "lb-typical"), goldenPlan(t, "lb-minimal"), goldenPlan(t, "typical")
	usage := filepath.Join(filepath.Dir(lb), "usage.yaml")
	t.Chdir(t.TempDir())
	code, stdout, stderr := execute(t, "prices", "build", "--for-plan", lb, "--usage", usage, "--out", "prices", "--price-list", server.URL)
	if code != 0 {
		t.Fatalf("build: exit %d, stderr:\n%s", code, stderr)
	}
	read := regexp.MustCompile(`costroid: reading (\S+ \S+), `).FindAllStringSubmatch(stderr, -1)
	var files []string
	for _, match := range read {
		files = append(files, match[1])
	}
	slices.Sort(files)
	if want := []string{"AWSDataTransfer eu-central-1", "AWSDataTransfer eu-central-1-ist-1", "AWSELB eu-central-1", "AWSELB eu-central-1-ist-1", "AmazonVPC eu-central-1", "AmazonVPC eu-central-1-ist-1"}; !slices.Equal(files, want) {
		t.Errorf("the build read %q, want %q:\n%s\n%s", files, want, stdout, stderr)
	}
	estimates := map[string]string{}
	for name, bundle := range map[string]string{"plan": "prices", "whole": whole} {
		code, table, stderr := execute(t, "infra", "estimate", "--plan", lb, "--usage", usage, "--prices", bundle, "--at", "2026-12-15T12:00:00Z")
		if code != 0 {
			t.Fatalf("estimate from %s: exit %d: %s", name, code, stderr)
		}
		_, figure, _ := strings.Cut(table, "\n\n")
		figure, _, _ = strings.Cut(figure, ", from price bundle")
		estimates[name] = strings.Split(table, "\n\n")[0] + "\n" + figure
	}
	if estimates["plan"] != estimates["whole"] || !strings.Contains(estimates["plan"], "aws_lb.api ") || !strings.Contains(estimates["plan"], " a month for 2026-12") {
		t.Errorf("from the plan's prices:\n%s\nfrom every price:\n%s", estimates["plan"], estimates["whole"])
	}

	key := func(plan string) string {
		t.Helper()
		code, stdout, stderr := execute(t, "prices", "build", "--for-plan", plan, "--cache-key", "--usage", usage)
		if code != 0 {
			t.Fatalf("cache key of %s: exit %d: %s", plan, code, stderr)
		}
		return strings.TrimSuffix(stdout, "\n")
	}
	first := key(lb)
	if !regexp.MustCompile(`^costroid-prices-v1-[^ ]+-[0-9a-f]{16}$`).MatchString(first) || key(lb) != first || key(minimal) == first || key(typical) == first {
		t.Errorf("cache keys %q, %q, %q", first, key(minimal), key(typical))
	}

	unmapped := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(unmapped, []byte(`{"format_version":"1.2","terraform_version":"1.17.3","resource_changes":[{"address":"aws_workspaces_workspace.logs","mode":"managed","type":"aws_workspaces_workspace","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"before":null,"after":{"bucket":"logs"},"after_unknown":{}}}],"configuration":{"provider_config":{"aws":{"name":"aws","expressions":{"region":{"constant_value":"eu-central-1"}}}}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := key(unmapped); got != "" {
		t.Errorf("a plan no mapping prices has the cache key %q", got)
	}
	code, stdout, stderr = execute(t, "prices", "build", "--for-plan", unmapped, "--out", "none", "--price-list", server.URL)
	if _, err := os.Stat("none"); code != 0 || stdout != "" || !os.IsNotExist(err) ||
		!strings.Contains(stderr, "costroid: aws_workspaces_workspace.logs is not priced: no mapping prices aws_workspaces_workspace of hashicorp/aws yet\n") ||
		!strings.Contains(stderr, "costroid: no resource of plan "+unmapped+" is one a mapping prices, so no prices were built\n") {
		t.Errorf("a plan no mapping prices: exit %d, %v:\n%s\n%s", code, err, stdout, stderr)
	}

	for _, args := range [][]string{
		{"--for-plan", lb, "--out", "x", "--region", "eu-central-1"},
		{"--for-plan", lb, "--out", "x", "--provider", "aws"},
		{"--for-plan", lb},
		{"--region", "eu-central-1", "--out", "x", "--cache-key"},
	} {
		if code, _, stderr := execute(t, append([]string{"prices", "build"}, args...)...); code != exitUsage {
			t.Errorf("%q: exit %d: %s", args, code, stderr)
		}
	}
}
