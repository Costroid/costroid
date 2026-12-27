package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/opportunity"
)

func dec(t *testing.T, text string) decimal.Decimal {
	t.Helper()
	value, err := decimal.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// TestTheVolumesOfOneBlockAreOneOffer: the instances of a count and a
// for_each that take the same settings are summed under the block's address,
// and one that takes others stands alone under its own.
func TestTheVolumesOfOneBlockAreOneOffer(t *testing.T) {
	disk := func(address string, iops int64, less string, quality mapping.Quality) estimate.CheaperOffer {
		return estimate.CheaperOffer{
			Address: address, Rule: "ebs_gp2_to_gp3", Less: dec(t, less), Quality: quality,
			Settings: []estimate.CheaperSetting{{Path: "type", From: "gp2", To: "gp3"}, {Path: "iops", To: iops}},
		}
	}
	note := cheaperNote(estimate.CheaperOffers{Unknown: 2, Offers: []estimate.CheaperOffer{
		disk(`module.shop["eu"].aws_ebs_volume.data[0]`, 3000, "1.5", mapping.Complete),
		disk(`module.shop["eu"].aws_ebs_volume.data[1]`, 3600, "9", mapping.Complete),
		disk(`module.shop["us"].aws_ebs_volume.data[0]`, 3000, "1.5", mapping.AssumedUsage),
		disk(`aws_ebs_volume.tiny`, 3000, "0.0000000000001", mapping.Complete),
	}})
	if note.Unknown != 2 || note.Omitted != 0 || len(note.Offers) != 2 {
		t.Fatalf("the note is %+v", note)
	}
	one, both := note.Offers[0], note.Offers[1]
	if one.Address != `module.shop["eu"].aws_ebs_volume.data[1]` || one.Instances != 1 || one.Less != "9" || one.Quality != opportunity.Complete {
		t.Errorf("the largest is %+v", one)
	}
	if both.Address != "module.shop.aws_ebs_volume.data" || both.Instances != 2 || both.Less != "3" && both.Less != "3.0" || both.Quality != opportunity.AssumedUsage {
		t.Errorf("the sum is %+v", both)
	}
	// An address without an index leaves out the block, and with one the
	// instance that stands alone.
	carried := opportunity.Notes{{Cheaper: note}}
	for except, want := range map[string][2]int{"module.shop.aws_ebs_volume.data": {3, 0}, `module.shop["eu"].aws_ebs_volume.data[1]`: {1, 1}, `module.shop["eu"].*`: {1, 1}, "module.shop": {0, 2}} {
		found := readCheaperSettings(carried, &comment.Config{CheaperExcept: []string{except}}, io.Discard)
		if found == nil || found.NotOffered.TurnedOff != want[0] || len(found.Entries) != want[1] {
			t.Errorf("except %s leaves %+v", except, found)
		}
	}
	if found := readCheaperSettings(carried, nil, io.Discard); found == nil || len(found.Entries) != 0 {
		t.Errorf("a costroid.yml that cannot be read leaves %+v", found)
	}
	if note := cheaperNote(estimate.CheaperOffers{}); note != nil {
		t.Errorf("no offer leaves %+v", note)
	}
}

// TestAPlansCheaperSettingsReachTheComment estimates a plan and reports it:
// the three largest stand in the comment, the result holds them all, and
// costroid.yml leaves out what it names.
func TestAPlansCheaperSettingsReachTheComment(t *testing.T) {
	bundle, disks := estimatetest.Bundle(t), "`aws_ebs_volume.data`"
	for _, c := range []struct {
		name, plan, config string
		entries, off       int
		says, not          []string
	}{
		{"on", "cheaper-settings", "", 12, 0, []string{
			"`aws_instance.index` would cost USD 595.20 a month less at list price with `instance_type` set to `i3.xlarge`.",
			"`aws_memorydb_cluster.profiles` would cost USD 178.56 a month less at list price with `engine` set to `valkey` and `engine_version` to `7.2`.",
			"`aws_ebs_volume.ledger` would cost USD 156.00 a month less at list price with `type` set to `io2`.",
			"The machine block counts 9 more like these.",
		}, []string{disks}},
		{"two left out", "cheaper-settings", "comment:\n  cheaper_settings:\n    except: [aws_instance.*, aws_memorydb_cluster.profiles, aws_ebs_volume.ledger, aws_elasticache_serverless_cache.pages, aws_elasticache_cluster.session, aws_db_instance.stock, aws_rds_cluster_instance.shop]\n", 3, 9, []string{
			"2 of " + disks + " would together cost USD 32.234375 a month less",
		}, []string{"aws_instance.index` would", "machine block counts"}},
		{"off", "cheaper-settings", "comment:\n  cheaper_settings: false\n", 0, 13, nil, []string{"a month less at list price"}},
		{"amounts off", "cheaper-settings", "comment:\n  show_cost: false\n", 12, 0, nil, []string{"a month less at list price"}},
		{"running", "cheaper-settings-running", "", 4, 0, []string{
			"`aws_db_instance.orders` pays for Extended Support. PostgreSQL `15` would cost USD 297.60 a month less at list price. It is an upgrade to plan and test, and standard support for `15` ends on 2028-02-29.",
			"`aws_ebs_volume.data` would cost USD 16.1171875 a month less at list price with `type` set to `gp3`, `iops` to `3600` and `throughput` to `250`. It keeps the IOPS and the throughput that `gp2` gives at this size",
		}, []string{"aws_instance.web` would"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := agentRows(t)
			if code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, c.plan), "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", out); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			stub := reportEnvironment(t, describedEvent(t, nil, 1))
			if c.config != "" {
				stub.Files[configFile] = c.config
			}
			code, stdout, stderr := execute(t, "report", "--rows", out, "--json")
			if code != 0 || len(stub.Comments) != 1 {
				t.Fatalf("exit %d, %d comments: %s", code, len(stub.Comments), stderr)
			}
			var result struct {
				Schema  string                    `json:"schema"`
				Cheaper *opportunity.CheaperFound `json:"cheaper_settings"`
			}
			if err := json.Unmarshal([]byte(stdout), &result); err != nil {
				t.Fatal(err)
			}
			if result.Cheaper == nil || result.Schema != "costroid.result/0.32" || len(result.Cheaper.Entries) != c.entries || result.Cheaper.NotOffered.TurnedOff != c.off {
				t.Fatalf("%s holds %+v", result.Schema, result.Cheaper)
			}
			body, _, _ := strings.Cut(stub.Comments[0].Body, "<details>\n<summary>Machine")
			for _, want := range c.says {
				if !strings.Contains(body, want) {
					t.Errorf("no %q in\n%s", want, body)
				}
			}
			if slices.ContainsFunc(c.not, func(never string) bool { return strings.Contains(body, never) }) {
				t.Errorf("one of %q in\n%s", c.not, body)
			}
		})
	}
}

// TestTheDocsListEveryRule: a rule's resource type stands beside its page in
// the table of docs/infrastructure.md.
func TestTheDocsListEveryRule(t *testing.T) {
	page, err := os.ReadFile("../../docs/infrastructure.md")
	if err != nil {
		t.Fatal(err)
	}
	rules, err := mapping.ReadCheaper(mappings.Files)
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range rules {
		if !slices.ContainsFunc(strings.Split(string(page), "\n"), func(line string) bool {
			return strings.HasPrefix(line, "| `") && strings.Contains(line, "`"+rule.Type+"`") && strings.Contains(line, "]("+rule.Page+")")
		}) {
			t.Errorf("no row holds %s and %s", rule.Type, rule.Page)
		}
	}
}

// TestAPreviewOfAPlanReadsAsTheReportDoes prints the comment of a plan that a
// person priced on their own machine. It speaks of no agent and names the
// cheaper settings, as the report of a job does, and the costroid.yml in the
// directory leaves them out.
func TestAPreviewOfAPlanReadsAsTheReportDoes(t *testing.T) {
	bundle, plan := estimatetest.Bundle(t), goldenPlan(t, "cheaper-settings")
	t.Chdir(t.TempDir())
	done(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", "rows.jsonl")
	const offer = "`aws_instance.index` would cost USD 595.20 a month less at list price"
	for _, c := range []struct {
		config string
		offers bool
	}{{"", true}, {"comment:\n  cheaper_settings: false\n", false}, {"comment: [\n", false}} {
		if c.config != "" {
			writeFile(t, configFile, c.config)
		}
		_, body, stderr := execute(t, "report", "--preview", "--rows", "rows.jsonl")
		if !strings.HasPrefix(body, "<!-- costroid:comment -->\n**Infrastructure, estimated: the change ") || strings.Contains(body, "No figure") || strings.Contains(body, offer) != c.offers {
			t.Errorf("with the settings %q the preview reads\n%s%s", c.config, body, stderr)
		}
	}
}

// TestEveryPlanKeepsItsCheaperSettings reports two plans of one pull request,
// from one rows file and from a directory of two: neither plan's note takes
// the other's place, and a plan priced again counts once.
func TestEveryPlanKeepsItsCheaperSettings(t *testing.T) {
	bundle, plans := estimatetest.Bundle(t), []string{goldenPlan(t, "cheaper-settings"), goldenPlan(t, "cheaper-settings-running")}
	price := func(t *testing.T, plan, out string, more ...string) {
		t.Helper()
		done(t, append([]string{"infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", out}, more...)...)
	}
	offered := func(t *testing.T, rows string) (int, string) {
		t.Helper()
		stub := reportEnvironment(t, describedEvent(t, nil, 1))
		code, stdout, stderr := execute(t, "report", "--rows", rows, "--json")
		if code != 0 || len(stub.Comments) != 1 {
			t.Fatalf("exit %d, %d comments: %s", code, len(stub.Comments), stderr)
		}
		var result struct {
			Cheaper opportunity.CheaperFound `json:"cheaper_settings"`
		}
		if err := json.Unmarshal([]byte(stdout), &result); err != nil {
			t.Fatal(err)
		}
		return len(result.Cheaper.Entries), stub.Comments[0].Body
	}
	// The three largest of both, the middle one of the second plan.
	largest := []string{"`aws_instance.index` would cost USD 595.20", "PostgreSQL `15` would cost USD 297.60", "`aws_memorydb_cluster.profiles` would cost USD 178.56", "counts 13 more like these"}

	t.Run("one rows file", func(t *testing.T) {
		out := agentRows(t)
		price(t, plans[0], out)
		price(t, plans[1], out)
		// A third that is missing leaves what the others say.
		done(t, "infra", "estimate", "--unavailable", "plan_failed", "--out", out)
		price(t, plans[0], out)
		entries, body := offered(t, out)
		for _, want := range largest {
			if entries != 16 || !strings.Contains(body, want) {
				t.Errorf("%d entries, and no %q in\n%s", entries, want, body)
			}
		}
	})
	t.Run("a directory", func(t *testing.T) {
		directory := t.TempDir()
		shop, network := filepath.Join(directory, "shop.jsonl"), filepath.Join(directory, "network.jsonl")
		price(t, plans[0], shop, "--replace")
		price(t, plans[1], network, "--replace")
		entries, body := offered(t, directory)
		for _, want := range largest {
			if entries != 16 || !strings.Contains(body, want) {
				t.Errorf("%d entries, and no %q in\n%s", entries, want, body)
			}
		}
		done(t, missingPlan(shop)...)
		if entries, _ := offered(t, directory); entries != 4 {
			t.Errorf("a project whose newest plan failed leaves %d entries", entries)
		}
		price(t, plans[1], shop, "--replace")
		// Two workspaces planned in the same second can have the same plan.
		if entries, _ := offered(t, directory); entries != 8 {
			t.Errorf("two projects with the same plan leave %d entries", entries)
		}
		// One note that is off its form costs its own part alone.
		if err := os.WriteFile(opportunityNotePath(shop), []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
		if entries, _ := offered(t, directory); entries != 4 {
			t.Errorf("beside a damaged note the other leaves %d entries", entries)
		}
	})
}
