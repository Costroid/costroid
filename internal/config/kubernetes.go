package config

import (
	"fmt"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/manifests"
)

// keyKubernetes is the top-level key that states the clusters which the
// repository's manifests are deployed to.
const keyKubernetes = "kubernetes"

// Clusters are those a costroid.yml states, by the name of the deployment. The
// one with no name stands for each deployment that no other names.
type Clusters map[string]manifests.Cluster

// Of is the cluster of a deployment, and false where the file states none.
func (c Clusters) Of(deployment string) (manifests.Cluster, bool) {
	cluster, stated := c[deployment]
	if !stated {
		cluster, stated = c[""]
	}
	return cluster, stated
}

// billedByRequests is the one value of billed_by.
const billedByRequests = "requests"

// ReadClusters reads kubernetes from a costroid.yml. An entry that cannot be
// read is a problem, and then no cluster is stated. A file that is not YAML is
// an error.
func ReadClusters(data []byte) (Clusters, *Problem, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, nil, fmt.Errorf("config: parse costroid.yml: %w", err)
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return nil, nil, nil
	}
	node := valueOf(resolved(root.Content[0]), keyKubernetes)
	if node == nil {
		return nil, nil, nil
	}
	var entries []struct {
		Name     string            `yaml:"name"`
		Region   string            `yaml:"region"`
		BilledBy string            `yaml:"billed_by"`
		Classes  map[string]string `yaml:"storage_classes"`
	}
	if err := node.Decode(&entries); err != nil {
		return nil, &Problem{Path: "/" + keyKubernetes, Message: "must be a list of clusters, each with a region. costroid validate names what is wrong"}, nil
	}
	clusters := Clusters{}
	for n, entry := range entries {
		problem := func(key, message string) (Clusters, *Problem, error) {
			return nil, &Problem{Path: fmt.Sprintf("/%s/%d%s", keyKubernetes, n, key), Message: message}, nil
		}
		if entry.Region == "" {
			return problem("", "must state the cluster's region")
		}
		if entry.BilledBy != "" && entry.BilledBy != billedByRequests {
			return problem("/billed_by", "takes requests, for EKS Fargate and GKE Autopilot, or is left out")
		}
		cluster := manifests.Cluster{Region: entry.Region, ByRequests: entry.BilledBy != "", Classes: entry.Classes}
		if err := cluster.Check(); err != nil {
			return problem("/region", err.Error())
		}
		if _, twice := clusters[entry.Name]; twice {
			if entry.Name == "" {
				return problem("", "is the second cluster with no name: give each the name of its deployment")
			}
			return problem("/name", "is the name of another cluster too")
		}
		clusters[entry.Name] = cluster
	}
	return clusters, nil, nil
}
