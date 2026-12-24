package config

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/manifests"
	"github.com/Costroid/costroid/internal/infra/nodes"
)

// keyKubernetes is the top-level key that states the clusters which the
// repository's manifests are deployed to.
const keyKubernetes = "kubernetes"

// Clusters are those a costroid.yml states, by the name of the deployment. The
// one with no name stands for each deployment that no other names.
type Clusters map[string]Cluster

// Cluster is one of them. Its region is empty where the file describes a node
// of a data centre whole, and no cloud bills it.
type Cluster struct {
	manifests.Cluster
	// Node is the machine that the room on the cluster is priced on, nil where
	// the file names none.
	Node *nodes.Named
}

// Of is the cluster of a deployment, and false where the file states none.
func (c Clusters) Of(deployment string) (Cluster, bool) {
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
		Node     yaml.Node         `yaml:"node"`
	}
	if err := node.Decode(&entries); err != nil {
		return nil, &Problem{Path: "/" + keyKubernetes, Message: "must be a list of clusters, each with a region or a node. costroid validate names what is wrong"}, nil
	}
	clusters := Clusters{}
	for n, entry := range entries {
		problem := func(key, message string) (Clusters, *Problem, error) {
			return nil, &Problem{Path: fmt.Sprintf("/%s/%d%s", keyKubernetes, n, key), Message: message}, nil
		}
		if entry.BilledBy != "" && entry.BilledBy != billedByRequests {
			return problem("/billed_by", "takes requests, for EKS Fargate and GKE Autopilot, or is left out")
		}
		cluster := Cluster{Cluster: manifests.Cluster{Region: entry.Region, ByRequests: entry.BilledBy != "", Classes: entry.Classes}}
		if entry.Region != "" {
			if err := cluster.Check(); err != nil {
				return problem("/region", err.Error())
			}
		}
		if !entry.Node.IsZero() {
			if cluster.ByRequests {
				return problem("/node", "is for a cluster with nodes, and this one is billed by requests")
			}
			node, key, err := readNode(resolved(&entry.Node))
			if err == nil {
				node.Region = entry.Region
				err = node.Check()
			}
			if err != nil {
				return problem("/node"+key, err.Error())
			}
			cluster.Node = &node
		} else if entry.Region == "" {
			return problem("", "must state the cluster's region")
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

var (
	// nodeSize and nodePrice are the forms of a node's figures.
	nodeSize  = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,3})?$`)
	nodePrice = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,10})?$`)
	currency  = regexp.MustCompile(`^[A-Z]{3}$`)
)

// readNode reads a node, which is its type alone or a mapping, and names the
// key that is wrong. Each figure is read as it is written, never as a float.
func readNode(node *yaml.Node) (nodes.Named, string, error) {
	if node.Kind == yaml.ScalarNode {
		if value := text(node); value != "" {
			return nodes.Named{Type: value}, "", nil
		}
		return nodes.Named{}, "", errors.New("takes a machine type such as m7g.xlarge, or a mapping of vcpu, memory_gib and price_per_hour")
	}
	var stated struct {
		Type     string    `yaml:"type"`
		CPU      yaml.Node `yaml:"vcpu"`
		Memory   yaml.Node `yaml:"memory_gib"`
		Price    yaml.Node `yaml:"price_per_hour"`
		Currency string    `yaml:"currency"`
	}
	if err := node.Decode(&stated); err != nil {
		return nodes.Named{}, "", errors.New("takes a machine type such as m7g.xlarge, or a mapping of vcpu, memory_gib and price_per_hour")
	}
	read := nodes.Named{Type: stated.Type, PricePerHour: stated.Price.Value, Currency: stated.Currency}
	for _, size := range []struct {
		key    string
		stated yaml.Node
		parts  int64
		into   *int64
	}{{"/vcpu", stated.CPU, 1000, &read.CPU}, {"/memory_gib", stated.Memory, 1 << 30, &read.Memory}} {
		if size.stated.IsZero() {
			continue
		}
		if !nodeSize.MatchString(size.stated.Value) {
			return nodes.Named{}, size.key, errors.New("takes a number above 0, with at most 3 decimal places")
		}
		whole, _ := strconv.ParseInt(decimal.MustParse(size.stated.Value).Mul(decimal.FromInt(size.parts)).Round(0).String(), 10, 64)
		if whole == 0 {
			return nodes.Named{}, size.key, errors.New("takes a number above 0, with at most 3 decimal places")
		}
		*size.into = whole
	}
	switch {
	case stated.Price.IsZero() && stated.Currency == "":
		return read, "", nil
	case !nodePrice.MatchString(read.PricePerHour) || decimal.MustParse(read.PricePerHour).Sign() == 0:
		return nodes.Named{}, "/price_per_hour", errors.New("takes what one node costs in an hour, a number above 0 such as 0.192")
	case !currency.MatchString(stated.Currency):
		return nodes.Named{}, "/currency", errors.New("takes the ISO 4217 code of price_per_hour, such as USD or TRY")
	}
	return read, "", nil
}
