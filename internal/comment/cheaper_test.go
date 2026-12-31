package comment

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/opportunity"
)

// carriedRules are the rules the program carries, as a report reads them.
func carriedRules(t *testing.T) []opportunity.CheaperRule {
	t.Helper()
	carried, err := mapping.ReadCheaper(mappings.Files)
	if err != nil {
		t.Fatal(err)
	}
	var rules []opportunity.CheaperRule
	for _, rule := range carried {
		rules = append(rules, opportunity.CheaperRule{
			Name: rule.Name, Page: rule.Page, Read: rule.Read,
			Keeps: rule.Keeps, Down: rule.Down, Steps: rule.Apply.Steps, Now: rule.Now, Product: rule.Product, Support: rule.Support, MadeFrom: rule.MadeFrom, Check: rule.Check,
		})
	}
	return rules
}

// cheaperOffer is an offer of one setting, as infra estimate notes it.
func cheaperOffer(address, rule, path, from, to, less string) opportunity.CheaperOffer {
	return opportunity.CheaperOffer{
		Address: address, Instances: 1, Rule: rule, Less: less, Quality: opportunity.Complete,
		Settings: []opportunity.CheaperSetting{{Path: path, From: opportunity.SettingValue(from), To: opportunity.SettingValue(to)}},
	}
}

func cheaperFound(t *testing.T, note opportunity.CheaperNote) *opportunity.CheaperFound {
	t.Helper()
	whole := noteOf(nil)
	whole.Cheaper = &note
	text, err := whole.Encode()
	if err != nil {
		t.Fatal(err)
	}
	read, err := opportunity.ParseNotes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return read.CheaperSettings(carriedRules(t), func(string) bool { return false })
}

// cheaperStates are reports with cheaper settings: of a block of two volumes,
// of a database that runs and of one that is new, on assumed usage and on a
// default, of more than the comment states, and of none with a resource that
// leaves a value out.
func cheaperStates(t *testing.T) map[string]Input {
	t.Helper()
	disks := cheaperOffer("aws_ebs_volume.data", "ebs_gp2_to_gp3", "type", "gp2", "gp3", "32.234375")
	disks.Instances = 2
	disks.Settings = append(disks.Settings,
		opportunity.CheaperSetting{Path: "iops", From: opportunity.SettingValue(nil), To: opportunity.SettingValue(3600)},
		opportunity.CheaperSetting{Path: "throughput", From: opportunity.SettingValue(nil), To: opportunity.SettingValue(250)})
	orders := cheaperOffer("module.db.aws_db_instance.orders", "rds_postgres_extended_support", "engine_version", "13.20", "15", "297.6")
	orders.Until = "2028-03-01T00:00:00Z"
	fresh := orders
	orders.Runs, fresh.Quality = true, opportunity.Defaulted
	pages := cheaperOffer("aws_elasticache_serverless_cache.pages", "elasticache_serverless_redis_to_valkey", "engine", "redis", "valkey", "131.688")
	pages.Quality = opportunity.AssumedUsage
	cache := cheaperOffer("aws_memorydb_cluster.profiles", "memorydb_redis_to_valkey", "engine", "redis", "valkey", "178.56")
	cache.Settings = append(cache.Settings, cheaperOffer("a", "b", "engine_version", "7.1", "7.2", "1").Settings...)
	cache.Runs = true
	web := cheaperOffer("aws_launch_template.web", "launch_template_previous_generation", "instance_type", "m4.large", "m5.large", "12.4")
	pools := cheaperOffer("aws_launch_template.pool", "launch_template_i2_to_i3", "instance_type", "i2.xlarge", "i3.xlarge", "9.5")
	pools.Instances = 2
	small := cheaperOffer("aws_ebs_volume.small", "ebs_io1_to_io2", "type", "io1", "io2", "0.99")
	stock := cheaperOffer("aws_db_instance.stock", "rds_to_graviton", "instance_class", "db.t3.medium", "db.t4g.medium", "29.76")
	stock.Runs = true
	shop := cheaperOffer("aws_rds_cluster_instance.shop", "aurora_to_graviton", "instance_class", "db.r5.large", "db.r6g.large", "27.528")

	states := map[string]Input{}
	for name, note := range map[string]opportunity.CheaperNote{
		"cheaper-settings":         {Offers: []opportunity.CheaperOffer{orders, pages, disks}, Unknown: 1},
		"cheaper-settings-new":     {Offers: []opportunity.CheaperOffer{fresh, small}},
		"cheaper-settings-more":    {Offers: []opportunity.CheaperOffer{small, disks, orders, cache, pages}, Omitted: 2},
		"cheaper-settings-class":   {Offers: []opportunity.CheaperOffer{stock, shop}},
		"cheaper-settings-made":    {Offers: []opportunity.CheaperOffer{web, pools}},
		"cheaper-settings-unknown": {Unknown: 3},
	} {
		input := withHCPEstimate(t, realInput(t), hcpEstimateLines(t, "USD"))
		input.CheaperSettings = cheaperFound(t, note)
		states[name] = input
	}
	states["cheaper-settings-withheld"] = withheld(states["cheaper-settings"])
	return states
}

// payLessFold is the comment's fold with the ways to pay less.
var payLessFold = regexp.MustCompile(`(?s)<details>\n<summary>[0-9]+ ways? to pay less.*?\n</details>`)

// TestTheCommentStatesTheCheaperSettings reads the paragraphs of each state.
// The comment folds them under a label that counts them, and a copy that
// withholds amounts has none.
func TestTheCommentStatesTheCheaperSettings(t *testing.T) {
	const rds = "The instance class and the storage stay as they are ([page](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/extended-support-charges.html))."
	const graviton = "The class has the same vCPUs and memory, and AWS says that the move needs no change of code ([page](https://aws.amazon.com/blogs/database/key-considerations-in-moving-to-graviton2-for-amazon-rds-and-amazon-aurora-databases/))."
	orders := "`module.db.aws_db_instance.orders` pays for Extended Support. PostgreSQL `15` would cost USD 297.60 a month less at list price. It is an upgrade to plan and test, and standard support for `15` ends on 2028-02-29. " + rds
	pages := "`aws_elasticache_serverless_cache.pages` would cost USD 131.69 a month less at list price with `engine` set to `valkey`. The limits of the cache stay as they are ([page](https://aws.amazon.com/elasticache/faqs/)). Check first: the client works with Valkey. The figure rests on assumed usage."
	want := map[string][]string{
		"cheaper-settings": {orders, pages,
			"2 of `aws_ebs_volume.data` would together cost USD 32.23 a month less at list price with `type` set to `gp3`, `iops` to `3600` and `throughput` to `250`. It keeps the IOPS and the throughput that `gp2` gives at this size ([page](https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html))."},
		"cheaper-settings-new": {
			"`module.db.aws_db_instance.orders` would cost USD 297.60 a month less at list price with `engine_version` set to `15`. Standard support for `15` ends on 2028-02-29. " + rds + " Check first: the application and any parameter group fit the newer version. The figure takes a default for a value the plan does not state."},
		"cheaper-settings-more": {orders,
			"`aws_memorydb_cluster.profiles` runs Redis OSS. Valkey `7.2` would cost USD 178.56 a month less at list price. It is an upgrade to plan and test. The node type and the number of nodes stay as they are ([page](https://aws.amazon.com/blogs/database/amazon-elasticache-and-amazon-memorydb-announce-support-for-valkey/)).",
			pages + " The machine block counts 4 more like these."},
		"cheaper-settings-class": {
			"`aws_db_instance.stock` would cost USD 29.76 a month less at list price with `instance_class` set to `db.t4g.medium`. " + graviton + " The database is down while AWS changes its class, in its next maintenance window unless the change is applied immediately.",
			"`aws_rds_cluster_instance.shop` would cost USD 27.53 a month less at list price with `instance_class` set to `db.r6g.large`. " + graviton},
		"cheaper-settings-made": {
			"The instances made from `aws_launch_template.web` would together cost USD 12.40 a month less at list price with `instance_type` set to `m5.large`. The newer type has the same vCPUs and at least the memory ([page](https://docs.aws.amazon.com/ec2/latest/instancetypes/pg.html)). Check first: the image needs the NVMe and ENA drivers.",
			"The instances made from 2 of `aws_launch_template.pool` would together cost USD 9.50 a month less at list price with `instance_type` set to `i3.xlarge`. The newer type has the same vCPUs and memory, and more local storage ([page](https://aws.amazon.com/ec2/previous-generation/)). Check first: the image needs the NVMe and ENA drivers."},
		"cheaper-settings-unknown":  nil,
		"cheaper-settings-withheld": nil,
	}
	states := cheaperStates(t)
	if len(states) != len(want) {
		t.Fatalf("%d states, and %d are told", len(states), len(want))
	}
	for name, input := range states {
		if got := input.cheaperParagraphs(input.Amounts == AmountsShown); !slices.Equal(got, want[name]) {
			t.Errorf("%s reads\n%s\nwant\n%s", name, strings.Join(got, "\n\n"), strings.Join(want[name], "\n\n"))
		}
		comment, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		for _, paragraph := range want[name] {
			if fold := payLessFold.FindString(comment); !strings.Contains(fold, "\n"+paragraph+"\n") {
				t.Errorf("%s: the fold with the ways to pay less does not say\n%s", name, paragraph)
			}
		}
		if len(want[name]) == 0 && strings.Contains(readable(comment), "at list price") {
			t.Errorf("%s: the comment states a cheaper setting", name)
		}
	}
}

// A provider that moves one version at a time refuses the one that ends the
// charge until the versions between are done, so the comment says so of a
// resource that runs, and not of one the pull request creates.
func TestTheCommentSaysThatAnUpgradeTakesSteps(t *testing.T) {
	carts := cheaperOffer("azurerm_mysql_flexible_server.carts", "azure_mysql_extended_support", "version", "5.7", "8.4", "44.64")
	for _, runs := range []bool{true, false} {
		carts.Runs = runs
		input := realInput(t)
		input.CheaperSettings = cheaperFound(t, opportunity.CheaperNote{Offers: []opportunity.CheaperOffer{carts}})
		got := input.cheaperParagraphs(true)
		if len(got) != 1 || strings.HasSuffix(got[0], " Azure moves MySQL one major version at a time, so 5.7 goes to 8.0 first.") != runs {
			t.Errorf("where the server runs is %t the comment reads %q", runs, got)
		}
	}
}

// TestCheaperSettingsAreWrittenAsV021 holds the objects of each state to the
// copied schema. They change neither the check's conclusion nor its title, and
// a copy that withholds amounts is the object the same report writes without
// them.
func TestCheaperSettingsAreWrittenAsV021(t *testing.T) {
	schema := compileSchemaFile(t, resultV021SchemaPath)
	for name, input := range cheaperStates(t) {
		input = whole(input)
		without := input
		without.CheaperSettings = nil
		if input.Conclusion() != without.Conclusion() || VerdictSentence(input) != VerdictSentence(without) {
			t.Errorf("%s: the cheaper settings change the check's conclusion or its title", name)
		}
		before := copies(t, without)
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if block.Amounts != amountsShown {
				if object != before[copied] {
					t.Errorf("%s, %s: a withheld copy states them:\n%s", name, copied, object)
				}
				continue
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV021 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.21: %v\n%s", name, copied, block.Schema, err, object)
			}
			if copied == "run before a check" {
				continue
			}
			again, err := ParseResult(fenced(object))
			if err != nil {
				t.Errorf("%s, %s is not read: %v", name, copied, err)
				continue
			}
			if written, err := again.encode(); err != nil || written != object {
				t.Errorf("%s, %s is not written again byte for byte: %v", name, copied, err)
			}
			withheld, err := again.withoutAmounts().encode()
			if err != nil || strings.Contains(withheld, "cheaper_settings") {
				t.Errorf("%s, %s: a copy without amounts holds them: %v", name, copied, err)
			}
			older := strings.Replace(object, `"`+schemaV021+`"`, `"`+schemaV020+`"`, 1)
			if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.21 defines") {
				t.Errorf("%s, stated as 0.20: %v", name, err)
			}
		}
	}
}

// TestManyCheaperSettingsStayInsideTheCommentsLimit renders as many offers as
// a note holds, each text of the note's at its longest.
func TestManyCheaperSettingsStayInsideTheCommentsLimit(t *testing.T) {
	var note opportunity.CheaperNote
	for n := range opportunity.MaxCheaper {
		offer := cheaperOffer(fmt.Sprintf("%s.db%03d", strings.Repeat("a", 250), n), "rds_postgres_extended_support", strings.Repeat("p", 96), strings.Repeat("v", 48), strings.Repeat("w", 48), "99999999999999999999999999.999999999999")
		for len(offer.Settings) < 4 {
			offer.Settings = append(offer.Settings, offer.Settings[0])
		}
		note.Offers = append(note.Offers, offer)
	}
	input := goldenStates(t)["infrastructure"]
	input.CheaperSettings = cheaperFound(t, note)
	if found := input.CheaperSettings; len(found.Entries) != 20 || found.EntriesOmitted != opportunity.MaxCheaper-20 {
		t.Errorf("%d entries, %d omitted", len(found.Entries), found.EntriesOmitted)
	}
	for _, problem := range goldenProblems(input, renderState(t, input)) {
		t.Error(problem)
	}
}

// TestTheFoldSaysHowManyCouldBeSuggested counts the ways to pay less that a
// report could put on their lines. A comment without amounts has no fold.
func TestTheFoldSaysHowManyCouldBeSuggested(t *testing.T) {
	const after = ", to accept with a press ([page](https://docs.costroid.com/suggestions))."
	for _, tc := range []struct {
		state string
		could int
		want  string
	}{
		{"cheaper-settings", 0, ""},
		{"cheaper-settings", 1, "one of these on its line"},
		{"cheaper-settings", 2, "2 of these on their lines"},
		{"cheaper-settings", 3, "these on their lines"},
		{"cheaper-settings", 9, "these on their lines"},
		{"cheaper-settings-new", 1, "this on its line"},
	} {
		input := cheaperStates(t)[tc.state]
		input.CouldSuggest = tc.could
		comment, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if tc.want == "" {
			if strings.Contains(comment, "comment.suggestions") {
				t.Errorf("%s: a line for no suggestion:\n%s", tc.state, comment)
			}
			continue
		}
		if line := "\n\n`comment.suggestions: true` in `costroid.yml` puts " + tc.want + after + "\n\n</details>"; !strings.Contains(payLessFold.FindString(comment), line) {
			t.Errorf("%s with %d: no\n%s\nin\n%s", tc.state, tc.could, line, payLessFold.FindString(comment))
		}
		input.Amounts = AmountsOff
		if comment, err = Comment(input); err != nil || strings.Contains(comment, "comment.suggestions") {
			t.Errorf("%s: %v, and without amounts it reads\n%s", tc.state, err, comment)
		}
	}
}
