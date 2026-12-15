package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/docstest"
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
