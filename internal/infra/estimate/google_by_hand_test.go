package estimate

import (
	"path/filepath"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// TestGooglesChargesByHand holds the month of each resource to a figure worked
// out by hand, from Google's pages and the prices of the test bundle. The month
// is December, of 744 hours.
func TestGooglesChargesByHand(t *testing.T) {
	f := newFixture(t)
	for golden, want := range map[string]map[string]string{
		"gce-unknowns": {
			// 2 vCPUs of N2D and 24 GiB, of which 8 GiB for each vCPU are at the
			// custom rate: 2 x 744 x 0.0543 + 16 x 744 x 0.00744 + 8 x 744 x 0.014.
			// Its disk is 10 x 0.179.
			"google_compute_instance.amd": "254.48216",
		},
		"bigquery-commitments": {
			// 300 + 100 + 100 slots are committed and 200 reserved, so three
			// fifths of each commitment are left: 180 and 60 slots x 744 x 0.1013.
			"google_bigquery_capacity_commitment.year":    "13566.096",
			"google_bigquery_capacity_commitment.years":   "4522.032",
			"google_bigquery_capacity_commitment.unnamed": "4522.032",
			// 50 slots of Enterprise, which Google takes when none is named.
			"google_bigquery_reservation.unnamed": "3768.36",
		},
		"gcp-other-prices": {
			// The node group is charged for the machines. The cluster adds its
			// disks, 700 GiB x 0.179, and its fee, 28 vCPUs x 744 x 0.0137.
			"google_dataproc_cluster.hosted": "410.6984",
			// 120 GiB written x 0.62.
			"google_vertex_ai_index.archive": "74.4",
			// The reservation is charged for the machines.
			"google_vertex_ai_endpoint_with_model_garden_deployment.reserved": "0",
			// The project's subscription includes its policies and rules.
			"google_compute_security_policy.shop":               "0",
			"google_compute_security_policy_rule.shop":          "0",
			"google_compute_region_security_policy.portal":      "0",
			"google_compute_region_security_policy_rule.portal": "0",
			// One policy and one rule of another project: 744 x (0.0091 + 0.0019).
			"google_compute_security_policy.elsewhere": "8.184",
			// The first price holds from 100 to 2,500 GiB: 2,400 x 3.19 + 200 x 2.41.
			"google_datastream_stream.spanner":  "8138",
			"google_datastream_stream.postgres": "319",
			// The root authority runs at once, and one below it once it is signed.
			"google_privateca_certificate_authority.root":    "290",
			"google_privateca_certificate_authority.issuing": "290",
			"google_privateca_certificate_authority.waiting": "0",
			// 50 x 0.0386 + 10,000 x 0.0000169 + 40,000 x 0.00000128.
			"google_storage_bucket.folders": "2.1502",
			// 4 vCPUs of N4 x 744 x 0.0688 + 16 GiB x 744 x 0.0121.
			"google_sql_database_instance.n4": "348.7872",
			// A gateway of 32 VMs or more x 744 x 0.0017 + 1 address x 744 x 0.0061,
			// which is the address handed to it.
			"google_compute_router_nat.balancers": "45.012",
			"google_compute_address.handed":       "0",
			// The fee alone and the address, as the bundle has no machines of
			// Santiago: 744 x (4 x 0.0091 + 16 x 0.0013 + 0.00672).
			"google_workbench_instance.santiago": "47.55648",
		},
	} {
		dir := filepath.Join("testdata", "plans", golden)
		result := estimateWith(t, Options{Mappings: f.mappings, Usage: usageOf(t, dir), Bundle: f.bundle, At: estimatetest.At}, readPlan(t, dir))
		for address, month := range want {
			var got decimal.Decimal
			for _, part := range resourceOf(t, result, address).After {
				got = got.Add(part.Cost)
			}
			if got.String() != month {
				t.Errorf("%s: %s costs %s a month, want %s", golden, address, got, month)
			}
		}
	}
}

// TestGooglesChargesFollowTheirSettings changes the setting that decides each
// charge, and counts what is then charged.
func TestGooglesChargesFollowTheirSettings(t *testing.T) {
	const golden = "gcp-other-prices"
	checkChanged(t, map[string]changed{
		"a cluster on machines of its own": {
			golden: golden,
			set:    map[string]string{"google_dataproc_cluster.hosted|cluster_config.0.gce_cluster_config.0.node_group_affinity": "[]"},
			want:   map[string]string{"google_dataproc_cluster.hosted": "master vcpus 2976, worker vcpus 11904, secondary worker vcpus 5952, management fee 20832"},
		},
		"a project of Cloud Armor Standard": {
			golden: golden,
			set:    map[string]string{"google_compute_project_cloud_armor_tier.enterprise|cloud_armor_tier": `"CA_STANDARD"`},
			want: map[string]string{
				"google_compute_security_policy.shop":               "policy 744",
				"google_compute_security_policy_rule.shop":          "rule 744",
				"google_compute_region_security_policy.portal":      "policy 744",
				"google_compute_region_security_policy_rule.portal": "rule 744",
			},
		},
		"machines outside a reservation": {
			golden: golden,
			set:    map[string]string{"google_vertex_ai_endpoint_with_model_garden_deployment.reserved|deploy_config.0.dedicated_resources.0.machine_spec.0.reservation_affinity.0.reservation_affinity_type": `"NO_RESERVATION"`},
			want:   map[string]string{"google_vertex_ai_endpoint_with_model_garden_deployment.reserved": "vcpus 8928, memory 35712, gpus 744"},
		},
		"an authority that runs": {
			golden: golden,
			set:    map[string]string{"google_privateca_certificate_authority.waiting|state": `"ENABLED"`},
			want:   map[string]string{"google_privateca_certificate_authority.waiting": "authority 1"},
		},
		// The stream from PostgreSQL has used 100 GiB of the same price's first
		// 2,500.
		"a stream to Cloud Storage": {
			golden: golden,
			set:    map[string]string{"google_datastream_stream.spanner|destination_config.0.bigquery_destination_config": "[]"},
			want:   map[string]string{"google_datastream_stream.spanner": "changes 2400, changes next 2500 gib 200, google changes -"},
		},
		"a bucket without folders": {
			golden: golden,
			set:    map[string]string{"google_storage_bucket.folders|hierarchical_namespace.0.enabled": "false"},
			want:   map[string]string{"google_storage_bucket.folders": "class a operations 10000, class b operations 40000"},
		},
		"a gateway for machines": {
			golden: golden,
			set:    map[string]string{"google_compute_router_nat.balancers|endpoint_types": `["ENDPOINT_TYPE_VM"]`},
			usage:  "google_compute_router_nat.balancers:\n    vm_count: 3",
			want:   map[string]string{"google_compute_router_nat.balancers": "gateway 2232"},
		},
	})
}

// TestABlueGreenDeploymentNamesItsSecondInstance finds the second instance of
// a Cloud SQL deployment among what is left out.
func TestABlueGreenDeploymentNamesItsSecondInstance(t *testing.T) {
	f, dir := newFixture(t), filepath.Join("testdata", "plans", "gcp-other-prices")
	doc := readDocument(t, dir)
	change := changeAt(t, doc, "google_sql_database_instance.n4")
	change["after"] = setAt(change["after"], []string{"blue_green_deployment", "0", "deployment_name"}, "next")
	result := estimateWith(t, Options{Mappings: f.mappings, Bundle: f.bundle, At: estimatetest.At}, doc.with(doc.changes()))
	if reason := leftOutOf(resourceOf(t, result, "google_sql_database_instance.n4"))["blue green deployment"]; reason == "" {
		t.Error("the estimate does not name the second instance")
	}
}
