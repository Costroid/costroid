package flux

import (
	"errors"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/infra/manifests"
)

// Deployed are the manifests that helm printed for a release, without its Secrets
// and its definitions of kinds, and each in the namespace of the release where it
// names none. notRead is what manifests.NotRead says of the release, for each of
// them to carry.
func Deployed(printed []byte, namespace, notRead string) (string, error) {
	found, err := objects(printed)
	if err != nil {
		return "", errors.New("helm printed what is no YAML")
	}
	var text strings.Builder
	for _, of := range found {
		if of.Kind == kindSecret && of.APIVersion == "v1" || of.Kind == "CustomResourceDefinition" {
			continue
		}
		if namespace != "" && of.Metadata.Namespace == "" && !slices.Contains(clusterWide, of.Kind) {
			if err := of.move(namespace); err != nil {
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
