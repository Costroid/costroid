package flux

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/infra/manifests"
)

// Deployed are the manifests that helm printed for a release, without its Secrets
// and its definitions of kinds, and each in the namespace of the release where it
// names none. cluster is empty, or it goes before each namespace, where a release
// of that name goes to more than one cluster. notRead is what manifests.NotRead
// says of the release, for each of them to carry.
func Deployed(printed []byte, cluster, namespace, notRead string) (string, error) {
	found, err := objects(printed)
	if err != nil {
		return "", errors.New("helm printed what is no YAML")
	}
	var text strings.Builder
	for _, of := range found {
		if of.Kind == kindSecret && of.APIVersion == "v1" || of.Kind == "CustomResourceDefinition" {
			continue
		}
		if in := InCluster(cluster, cmp.Or(of.Metadata.Namespace, namespace)); in != of.Metadata.Namespace && !slices.Contains(clusterWide, of.Kind) {
			if err := of.move(in); err != nil {
				return "", err
			}
		}
		if notRead != "" {
			if err := of.annotate(manifests.NotReadAnnotation, notRead); err != nil {
				return "", err
			}
		}
		text.WriteString("---\n" + of.text)
	}
	return text.String(), nil
}

// notOfAName is what the name of a cluster can hold and that of a namespace not,
// and maxCluster bounds what is left of it.
var notOfAName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

const maxCluster = 100

// ClusterName is the name of a cluster as it can stand before a namespace, empty
// where nothing is left of it.
func ClusterName(name string) string {
	name = notOfAName.ReplaceAllString(name, "-")
	return strings.Trim(name[max(0, len(name)-maxCluster):], "-._")
}

// InCluster is the namespace of one of several clusters.
func InCluster(cluster, namespace string) string {
	return strings.Trim(cluster+":"+namespace, ":")
}
