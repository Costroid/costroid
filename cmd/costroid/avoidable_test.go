package main

import (
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/opportunity"
)

// TestTheGatewaysOfOneBlockAreOneCharge: the instances of a block that pay one
// price are one entry under the block's address, and one that already runs, or
// that pays another price, stands under its own.
func TestTheGatewaysOfOneBlockAreOneCharge(t *testing.T) {
	gateway := func(address, price string, runs bool) estimate.AvoidableCharge {
		return estimate.AvoidableCharge{
			Address: address, Rule: "nat_gateway_data_to_s3", Currency: "USD", Unit: "GB", UnitPrice: dec(t, price), Runs: runs, Add: "aws_vpc_endpoint",
			Settings: []estimate.AddedSetting{{Path: "service_name", To: "com.amazonaws.eu-central-1.s3"}, {Path: "vpc_endpoint_type", To: "Gateway"}},
		}
	}
	note := avoidableNote([]estimate.AvoidableCharge{
		gateway(`module.shop["eu"].aws_nat_gateway.zone[0]`, "0.052", false), gateway(`module.shop["eu"].aws_nat_gateway.zone[1]`, "0.052", false),
		gateway(`module.shop["eu"].aws_nat_gateway.zone[2]`, "0.052", true), gateway("aws_nat_gateway.far[0]", "0.09", false),
	})
	var got []string
	for _, charge := range note.Charges {
		got = append(got, charge.Address)
	}
	if want := []string{"aws_nat_gateway.far[0]", "module.shop.aws_nat_gateway.zone", `module.shop["eu"].aws_nat_gateway.zone[2]`}; !slices.Equal(got, want) || note.Charges[1].Instances != 2 || note.Omitted != 0 {
		t.Fatalf("the note is %+v", note)
	}
	if note := avoidableNote(nil); note != nil {
		t.Errorf("no charge leaves %+v", note)
	}
	carried := opportunity.Notes{{Avoidable: note}}
	for except, want := range map[string]int{"aws_nat_gateway.far": 2, `module.shop["eu"].*`: 2, "module.shop.aws_nat_gateway.zone": 1, "aws_vpc.main": 3} {
		if found := readAvoidableCharges(carried, &comment.Config{CheaperExcept: []string{except}}, io.Discard); found == nil || len(found.Entries) != want {
			t.Errorf("except %s leaves %+v", except, found)
		}
	}
	if found := readAvoidableCharges(carried, nil, io.Discard); found != nil {
		t.Errorf("a costroid.yml that cannot be read leaves %+v", found)
	}
}

// TestAPlansAvoidableChargesReachTheComment estimates a plan and reports it.
// costroid.yml turns the charges off with the cheaper settings, and a result
// with none is written in the form it had before.
func TestAPlansAvoidableChargesReachTheComment(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	const (
		s3   = "costs USD 0.04 a GB at list price. This plan has no gateway endpoint for S3 in its VPC. Adding one is free, and the data then no longer passes the NAT gateway ([page]("
		open = "Check first: open connections to S3 break when the endpoint is added."
	)
	for _, c := range []struct {
		name, plan, config, schema string
		entries                    int
		says, not                  []string
	}{
		{"new", "nat-gateways", "", "costroid.result/0.23", 2, []string{"Data to S3 through each of 2 `aws_nat_gateway.main` " + s3, "Data to DynamoDB through each of 2 `aws_nat_gateway.main` "}, []string{open, "machine block counts"}},
		{"running", "nat-gateways-running", "", "costroid.result/0.23", 1, []string{"Data to S3 through `aws_nat_gateway.main` " + s3, open}, []string{"Data to DynamoDB"}},
		{"off", "nat-gateways", "comment:\n  cheaper_settings: false\n", "costroid.result/0.19", 0, nil, []string{"Data to "}},
		{"one left out", "nat-gateways", "comment:\n  cheaper_settings:\n    except: [aws_nat_gateway.main]\n", "costroid.result/0.19", 0, nil, []string{"Data to "}},
		{"amounts off", "nat-gateways", "comment:\n  show_cost: false\n", "costroid.result/0.23", 2, nil, []string{"Data to "}},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := agentRows(t)
			done(t, "infra", "estimate", "--plan", goldenPlan(t, c.plan), "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", out)
			stub := reportEnvironment(t, describedEvent(t, nil, 1))
			if c.config != "" {
				stub.Files[configFile] = c.config
			}
			code, stdout, stderr := execute(t, "report", "--rows", out, "--json")
			if code != 0 || len(stub.Comments) != 1 {
				t.Fatalf("exit %d, %d comments: %s", code, len(stub.Comments), stderr)
			}
			var result struct {
				Schema    string                     `json:"schema"`
				Avoidable opportunity.AvoidableFound `json:"avoidable_charges"`
			}
			if err := json.Unmarshal([]byte(stdout), &result); err != nil {
				t.Fatal(err)
			}
			if result.Schema != c.schema || len(result.Avoidable.Entries) != c.entries {
				t.Errorf("%s holds %+v", result.Schema, result.Avoidable)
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

// TestTheDocsListEveryAvoidableRule: a rule's page stands in the table of
// docs/infrastructure.md, and its name in that of docs/agents.md.
func TestTheDocsListEveryAvoidableRule(t *testing.T) {
	rules, err := mapping.ReadAvoidable(mappings.Files)
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range []struct {
		path string
		text func(mapping.Avoidable) string
	}{
		{"../../docs/infrastructure.md", func(rule mapping.Avoidable) string { return "](" + rule.Page + ")" }},
		{"../../docs/agents.md", func(rule mapping.Avoidable) string { return "`" + rule.Name + "`" }},
	} {
		text, err := os.ReadFile(page.path)
		if err != nil {
			t.Fatal(err)
		}
		for _, rule := range rules {
			if !strings.Contains(string(text), page.text(rule)) {
				t.Errorf("%s does not hold %s", page.path, page.text(rule))
			}
		}
	}
}
