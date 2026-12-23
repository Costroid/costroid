package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// usePlan doubles the memory of a function and moves an on-demand table to the
// infrequent-access class.
const usePlan = `{"format_version": "1.2", "resource_changes": [
	{"address": "aws_lambda_function.resize", "mode": "managed", "type": "aws_lambda_function", "name": "resize", "provider_name": "registry.terraform.io/hashicorp/aws",
		"change": {"actions": ["update"], "after_unknown": {},
			"before": {"function_name": "resize", "memory_size": 512, "architectures": ["x86_64"], "ephemeral_storage": [{"size": 512}]},
			"after": {"function_name": "resize", "memory_size": 1024, "architectures": ["x86_64"], "ephemeral_storage": [{"size": 512}]}}},
	{"address": "aws_dynamodb_table.orders", "mode": "managed", "type": "aws_dynamodb_table", "name": "orders", "provider_name": "registry.terraform.io/hashicorp/aws",
		"change": {"actions": ["update"], "after_unknown": {},
			"before": {"name": "orders", "billing_mode": "PAY_PER_REQUEST", "table_class": "STANDARD", "replica": []},
			"after": {"name": "orders", "billing_mode": "PAY_PER_REQUEST", "table_class": "STANDARD_INFREQUENT_ACCESS", "replica": []}}}],
	"configuration": {
		"provider_config": {"aws": {"name": "aws", "full_name": "registry.terraform.io/hashicorp/aws", "expressions": {"region": {"constant_value": "eu-central-1"}}}},
		"root_module": {"resources": [
			{"address": "aws_lambda_function.resize", "mode": "managed", "type": "aws_lambda_function", "name": "resize", "provider_config_key": "aws",
				"expressions": {"function_name": {}, "memory_size": {"constant_value": 1024}, "architectures": {}, "ephemeral_storage": [{"size": {}}]}},
			{"address": "aws_dynamodb_table.orders", "mode": "managed", "type": "aws_dynamodb_table", "name": "orders", "provider_config_key": "aws",
				"expressions": {"name": {}, "billing_mode": {}, "table_class": {}}}]}}}`

// TestTheGuideShowsWhatAChangeDoesToThePriceOfUse takes the guide's change from
// the plan to the comment, with no usage file and with one that states the use.
func TestTheGuideShowsWhatAChangeDoesToThePriceOfUse(t *testing.T) {
	inPullRequest(t)
	dir := t.TempDir()
	file, rows := filepath.Join(dir, "plan.json"), filepath.Join(dir, "rows.jsonl")
	writeFile(t, file, usePlan)
	estimate := []string{"infra", "estimate", "--plan", file, "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z"}
	code, _, stderr := execute(t, append(estimate, "--out", rows)...)
	for _, want := range []string{
		"costroid: at the same use, average_duration_ms of aws_lambda_function.resize costs 100% more\n",
		"costroid: at the same use, storage_gb of aws_dynamodb_table.orders costs 57.1% less\n",
	} {
		if code != 0 || !strings.Contains(stderr, want) {
			t.Errorf("exit %d, and standard error lacks %q:\n%s", code, want, stderr)
		}
	}
	code, comment, stderr := execute(t, "report", "--rows", rows, "--preview")
	for _, shown := range docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/infrastructure.md", Heading: "What a change does to the price of use", Language: "markdown"}) {
		if code != 0 || !strings.Contains(comment, shown) {
			t.Errorf("exit %d, and the comment lacks\n%s\nin\n%s%s", code, shown, comment, stderr)
		}
	}

	stated := filepath.Join(dir, "costroid-usage.yaml")
	writeFile(t, stated, "version: 1\nresources:\n  aws_lambda_function:\n    requests: 1000000\n    average_duration_ms: 120\n  aws_dynamodb_table:\n    read_request_units: 5\n    write_request_units: 5\n    storage_gb: 5\n")
	if code, _, stderr = execute(t, append(estimate, "--usage", stated)...); code != 0 || strings.Contains(stderr, "at the same use") {
		t.Errorf("exit %d with the use stated:\n%s", code, stderr)
	}
}
