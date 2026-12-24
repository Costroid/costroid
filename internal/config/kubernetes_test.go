package config

import (
	"strings"
	"testing"
)

// TestTheClustersOfTheFileAreTheOnesValidateTakes holds the reader that prices
// manifests and costroid validate to one answer on each file.
func TestTheClustersOfTheFileAreTheOnesValidateTakes(t *testing.T) {
	for body, says := range map[string]string{
		"kubernetes: [{region: eu-central-1}]":                                        "",
		"kubernetes: [{region: europe-west3, billed_by: requests}]":                   "",
		"kubernetes: [{region: westeurope, storage_classes: {fast: Premium_LRS}}]":    "",
		"kubernetes: [{name: a, region: eu-central-1}, {region: eu-central-1}]":       "",
		"kubernetes: {region: eu-central-1}":                                          "/kubernetes",
		"kubernetes: [{name: a}]":                                                     "/kubernetes/0",
		"kubernetes: [{region: frankfurt-1}]":                                         "/kubernetes/0/region: the cluster's region is none of AWS, Google Cloud or Azure",
		"kubernetes: [{region: westeurope, billed_by: requests}]":                     "/kubernetes/0/region: pods are billed by their requests on EKS Fargate and on GKE Autopilot",
		"kubernetes: [{region: eu-central-1, billed_by: nodes}]":                      "/kubernetes/0/billed_by",
		"kubernetes: [{region: eu-central-1}, {region: eu-west-1}]":                   "/kubernetes/1: is the second cluster with no name",
		"kubernetes: [{name: a, region: eu-central-1}, {name: a, region: eu-west-1}]": "/kubernetes/1/name: is the name of another cluster too",
		"kubernetes: [{region: eu-central-1, storage_classes: {fast: [gp3]}}]":        "/kubernetes",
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
