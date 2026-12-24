package config

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/docstest"
)

// TestTheClustersOfTheFileAreTheOnesValidateTakes holds the reader that prices
// manifests and costroid validate to one answer on each file.
func TestTheClustersOfTheFileAreTheOnesValidateTakes(t *testing.T) {
	for body, says := range map[string]string{
		"kubernetes: [{region: eu-central-1}]":                                                                "",
		"kubernetes: [{region: europe-west3, billed_by: requests}]":                                           "",
		"kubernetes: [{region: westeurope, storage_classes: {fast: Premium_LRS}}]":                            "",
		"kubernetes: [{name: a, region: eu-central-1}, {region: eu-central-1}]":                               "",
		"kubernetes: {region: eu-central-1}":                                                                  "/kubernetes",
		"kubernetes: [{name: a}]":                                                                             "/kubernetes/0",
		"kubernetes: [{region: frankfurt-1}]":                                                                 "/kubernetes/0/region: the cluster's region is none of AWS, Google Cloud or Azure",
		"kubernetes: [{region: westeurope, billed_by: requests}]":                                             "/kubernetes/0/region: pods are billed by their requests on EKS Fargate and on GKE Autopilot",
		"kubernetes: [{region: eu-central-1, billed_by: nodes}]":                                              "/kubernetes/0/billed_by",
		"kubernetes: [{region: eu-central-1}, {region: eu-west-1}]":                                           "/kubernetes/1: is the second cluster with no name",
		"kubernetes: [{name: a, region: eu-central-1}, {name: a, region: eu-west-1}]":                         "/kubernetes/1/name: is the name of another cluster too",
		"kubernetes: [{region: eu-central-1, storage_classes: {fast: [gp3]}}]":                                "/kubernetes",
		"kubernetes: [{region: eu-central-1, node: m7g.xlarge}]":                                              "",
		"kubernetes: [{region: eu-central-1, node: {type: m7g.xlarge, price_per_hour: 0.11, currency: EUR}}]": "",
		"kubernetes: [{node: {vcpu: 63.5, memory_gib: \"500\", price_per_hour: 85.00, currency: TRY}}]":       "",
		"kubernetes: [{node: m7g.xlarge}]":                                                                    "/kubernetes/0/node: a node named by its type needs the region of its cluster",
		"kubernetes: [{region: westeurope, node: m7g.xlarge}]":                                                "/kubernetes/0/node: m7g.xlarge is a type of AWS",
		"kubernetes: [{region: eu-central-1, billed_by: requests, node: m7g.xlarge}]":                         "/kubernetes/0/node: is for a cluster with nodes",
		"kubernetes: [{region: eu-central-1, node: {vcpu: 4}}]":                                               "/kubernetes/0/node: a node needs its type",
		"kubernetes: [{region: eu-central-1, node: {type: m7g.xlarge, vcpu: 0, memory_gib: 16}}]":             "/kubernetes/0/node/vcpu: takes a number above 0",
		"kubernetes: [{region: eu-central-1, node: {type: m7g.xlarge, vcpu: 4, memory_gib: 16 GiB}}]":         "/kubernetes/0/node/memory_gib: takes a number above 0",
		"kubernetes: [{region: eu-central-1, node: {type: m7g.xlarge, price_per_hour: 1e2, currency: USD}}]":  "/kubernetes/0/node/price_per_hour: takes what one node costs",
		"kubernetes: [{region: eu-central-1, node: {type: m7g.xlarge, price_per_hour: 1}}]":                   "/kubernetes/0/node/currency: takes the ISO 4217 code",
		"kubernetes: [{region: eu-central-1, node: {type: m7g.xlarge, currency: USD}}]":                       "/kubernetes/0/node/price_per_hour: takes what one node costs",
		"kubernetes: [{region: eu-central-1, node: [m7g.xlarge]}]":                                            "/kubernetes/0/node",
	} {
		clusters, problem, err := ReadClusters([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		problems, err := Validate([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		if says == "" {
			if problem != nil || len(clusters) == 0 || len(problems) != 0 {
				t.Errorf("%s: %v, %v, and validate says %v", body, clusters, problem, problems)
			}
			continue
		}
		if problem == nil || len(clusters) != 0 {
			t.Errorf("%s reads as %v", body, clusters)
		}
		if len(problems) != 1 || !strings.HasPrefix(problems[0].String(), says) {
			t.Errorf("%s: validate says %v, want %s", body, problems, says)
		}
	}
	clusters, _, err := ReadClusters([]byte("kubernetes: [{name: production, region: eu-central-1}, {region: europe-west3}]"))
	if err != nil {
		t.Fatal(err)
	}
	for deployment, region := range map[string]string{"production": "eu-central-1", "staging": "europe-west3", "": "europe-west3"} {
		if cluster, stated := clusters.Of(deployment); !stated || cluster.Region != region {
			t.Errorf("%q is deployed to %v, %t, want %s", deployment, cluster, stated, region)
		}
	}
	if _, stated := (Clusters{"production": {}}).Of("staging"); stated {
		t.Error("a deployment that the file does not name has a cluster")
	}
}

// TestThePageShowsClustersThatValidateTakes reads each costroid.yml that the
// page on Kubernetes shows.
func TestThePageShowsClustersThatValidateTakes(t *testing.T) {
	for heading, want := range map[string]int{"Price what is billed apart from the nodes": 1, "Say what the room is worth": 2} {
		read := 0
		for _, block := range docstest.At(t, "../..", docstest.Place{Page: "docs/infrastructure.md", Heading: heading, Language: "yaml"}) {
			if !strings.HasPrefix(block, "kubernetes:") {
				continue
			}
			read++
			if problems, err := Validate([]byte(block)); err != nil || len(problems) != 0 {
				t.Errorf("%s: %v, %v in\n%s", heading, err, problems, block)
			}
			if clusters, problem, err := ReadClusters([]byte(block)); err != nil || problem != nil || len(clusters) == 0 {
				t.Errorf("%s: %v, %v, %v in\n%s", heading, clusters, problem, err, block)
			}
		}
		if read != want {
			t.Errorf("%s shows %d, want %d", heading, read, want)
		}
	}
}
