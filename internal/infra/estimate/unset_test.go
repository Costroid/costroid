package estimate

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// zeroed is a value with an empty text, a 0 or a false in the place of each null
// inside a block, and of each empty text at the top. A provider states these
// for what nobody set when a resource changes.
func zeroed(value, zero any, inBlock bool) any {
	switch v := value.(type) {
	case nil:
		if inBlock {
			return zero
		}
	case []any:
		out := make([]any, len(v))
		for n, item := range v {
			out[n] = item
			if _, isBlock := item.(map[string]any); isBlock {
				out[n] = zeroed(item, zero, true)
			}
		}
		return out
	case map[string]any:
		out := maps.Clone(v)
		for name, item := range v {
			if _, isMap := item.(map[string]any); !isMap {
				out[name] = zeroed(item, zero, inBlock)
			}
		}
		return out
	}
	return value
}

// TestAValueNobodySetPricesNothingWhenAResourceChanges holds each golden
// Terraform plan, as one that changes what it makes, to the same plan with what
// a provider states for the values nobody set.
func TestAValueNobodySetPricesNothingWhenAResourceChanges(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		doc := readDocument(t, dir)
		if doc.ofStack() || doc.ofPreview() || doc.ofWhatIf() {
			t.Skip()
		}
		changes, _ := doc.applied()
		file := usageOf(t, dir)
		updated := func(zero any) *Result {
			return estimateOf(t, f, doc.with(remade(changes, func(inner map[string]any) map[string]any {
				after, isObject := inner["after"].(map[string]any)
				if !isObject {
					return nil
				}
				before, now := any(after), any(after)
				if zero != nil {
					now = zeroed(after, zero, false)
				}
				if zero == "" {
					before = now
				}
				return map[string]any{"actions": []any{"update"}, "before": before, "after": now, "after_unknown": map[string]any{}}
			})), file)
		}
		plain := updated(nil)
		for name, zero := range map[string]any{"an empty text": "", "a 0": json.Number("0"), "a false": false} {
			other := updated(zero)
			alike(t, name+", before", plain, other, false, false, true)
			alike(t, name+", after", plain, other, true, true, true)
		}
	})
}

// TestAnUpdateOfWhatRunsKeepsItsPrice holds what Terraform plans for resources
// that run to figures made by hand from the list prices. A new display name, a
// new image or a new threshold costs nothing, whichever way the configuration
// gives a setting, or leaves it out.
func TestAnUpdateOfWhatRunsKeepsItsPrice(t *testing.T) {
	const (
		// Three nodes of Enterprise Plus for 744 hours.
		spanner = "7566.48"
		// Three instances of two vCPUs and 4 GiB.
		pool = "376.690176"
		// Two instances of one vCPU and 1 GiB that wait for requests.
		waiting = "55.71072"
		// One metric, of standard and of high resolution.
		alarm, quick = "0.12", "0.35"
	)
	want := map[string]map[string][2]string{
		"gcp-unset-running": {
			"google_spanner_instance.counted[0]":                            {spanner, spanner},
			"google_spanner_instance.counted[1]":                            {spanner, spanner},
			`google_spanner_instance.each["x"]`:                             {spanner, spanner},
			"google_spanner_instance.dynamic":                               {spanner, spanner},
			"google_spanner_instance.by_variable":                           {spanner, spanner},
			"google_spanner_instance.by_local":                              {spanner, spanner},
			"module.shop.google_spanner_instance.in_module":                 {spanner, spanner},
			`module.shops["a"].google_spanner_instance.in_module`:           {spanner, spanner},
			"google_cloud_run_v2_worker_pool.w":                             {pool, pool},
			"google_cloud_run_v2_service.least_constant":                    {waiting, "0"},
			"google_cloud_run_v2_service.least_variable":                    {waiting, "0"},
			"google_cloud_run_v2_service.least_local":                       {waiting, "0"},
			"google_cloud_run_v2_service.least_removed":                     {waiting, "0"},
			"module.shop.google_cloud_run_v2_service.least_in_module":       {waiting, "0"},
			`module.shops["a"].google_cloud_run_v2_service.least_in_module`: {waiting, "0"},
			"google_cloud_run_v2_service.least_from_unset":                  {"0", "0"},
			"google_cloud_run_v2_service.least_unset":                       {"0", "0"},
			"google_cloud_run_v2_service.least_raised":                      {"0", waiting},
			// Not known until the apply, so it has no price after it.
			"google_cloud_run_v2_service.least_unknown": {waiting, "0"},
		},
		"aws-unset-running": {
			"aws_cloudwatch_metric_alarm.kept":             {alarm, alarm},
			"aws_cloudwatch_metric_alarm.kept_dynamic":     {alarm, alarm},
			"aws_cloudwatch_metric_alarm.kept_variable":    {alarm, alarm},
			"aws_cloudwatch_metric_alarm.removed":          {quick, alarm},
			"aws_cloudwatch_metric_alarm.removed_dynamic":  {quick, alarm},
			"aws_cloudwatch_metric_alarm.removed_variable": {quick, alarm},
			"aws_cloudwatch_metric_alarm.quicker":          {alarm, quick},
		},
	}
	f := newFixture(t)
	for name, resources := range want {
		result := estimateOf(t, f, readPlan(t, filepath.Join("testdata", "plans", name)), &usage.File{})
		for _, r := range result.Resources {
			sides, listed := resources[r.Address]
			if !listed {
				continue
			}
			delete(resources, r.Address)
			for n, parts := range [][]Priced{r.Before, r.After} {
				var sum decimal.Decimal
				for _, p := range parts {
					sum = sum.Add(p.Cost)
				}
				if sum.String() != sides[n] {
					t.Errorf("%s costs USD %s %s the change, want %s", r.Address, sum, []string{"before", "after"}[n], sides[n])
				}
			}
		}
		for address := range resources {
			t.Errorf("%s: the estimate names no %s", name, address)
		}
	}
}

// TestADeletedResourceCostWhatItDid deletes the resources of three golden plans
// together with their blocks, each with what its provider keeps in the state for
// a setting nobody made. No configuration tells then that nobody did.
func TestADeletedResourceCostWhatItDid(t *testing.T) {
	kept := map[string]struct {
		golden string
		values map[string]any
	}{
		"aws_cloudwatch_metric_alarm":          {"cloudwatch-typical", map[string]any{"period": json.Number("0")}},
		"aws_emr_cluster":                      {"emr-typical", map[string]any{"ebs_root_volume_size": json.Number("0")}},
		"azurerm_kubernetes_cluster_node_pool": {"az-aks-typical", map[string]any{"node_public_ip_prefix_id": ""}},
	}
	f := newFixture(t)
	for kind, of := range kept {
		dir := filepath.Join("testdata", "plans", of.golden)
		doc := readDocument(t, dir)
		changes, _ := doc.applied()
		file, filled := usageOf(t, dir), 0
		deleted := func(fill bool) *Result {
			var gone []map[string]any
			for _, one := range changes {
				gone = append(gone, remade([]map[string]any{one}, func(inner map[string]any) map[string]any {
					before, isObject := inner["after"].(map[string]any)
					if !isObject {
						return nil
					}
					if before = maps.Clone(before); fill && one["type"] == kind {
						for name, value := range of.values {
							if before[name] == nil {
								before[name], filled = value, filled+1
							}
						}
					}
					return map[string]any{"actions": []any{"delete"}, "before": before, "after": nil, "after_unknown": map[string]any{}}
				})...)
			}
			return estimateOf(t, f, doc.withoutBlocks().with(gone), file)
		}
		alike(t, kind+", deleted", deleted(false), deleted(true), false, false, true)
		if filled == 0 {
			t.Errorf("%s: no %s leaves the setting out", of.golden, kind)
		}
	}
}
