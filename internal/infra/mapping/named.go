package mapping

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"go.yaml.in/yaml/v3"
)

// KubernetesFree is the list of the types of the Kubernetes provider that make
// objects a cluster keeps, which nothing bills.
const KubernetesFree = "kubernetes.yaml"

// NamedTypes is the file, beside the providers' directories, of the types that
// make something a plan does not state, as helm_release does, each with why it
// has no price.
const NamedTypes = "named.yaml"

// namedFile is the file NamedTypes names.
type namedFile struct {
	Schema string `yaml:"schema"`
	Groups []struct {
		Provider string   `yaml:"provider"`
		Reason   string   `yaml:"reason"`
		Types    []string `yaml:"types"`
	} `yaml:"groups"`
}

// Named answers why a type of NamedTypes has no price, and nothing for any
// other.
func (s *Set) Named(provider, resourceType string) string {
	return s.named[freeKey(provider, resourceType)]
}

// readNamed adds the types of NamedTypes to the set, when files has it. None of
// them has a mapping or is free.
func (s *Set) readNamed(files fs.FS) error {
	text, err := fs.ReadFile(files, NamedTypes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	var file namedFile
	if err := decoder.Decode(&file); err != nil {
		return fmt.Errorf("%s: %w", NamedTypes, err)
	}
	if file.Schema != Schema {
		return fmt.Errorf("%s: schema is %q, and this release reads %s", NamedTypes, file.Schema, Schema)
	}
	for _, group := range file.Groups {
		if !providerName.MatchString(group.Provider) || !strings.HasSuffix(group.Reason, ".") || len(group.Types) == 0 {
			return fmt.Errorf("%s: a group of %q needs a provider, a reason in sentences and types", NamedTypes, group.Provider)
		}
		for _, resourceType := range group.Types {
			key := freeKey(group.Provider, resourceType)
			_, mapped := s.byType[key]
			_, free := s.free[key]
			switch {
			case !typeName.MatchString(resourceType):
				return fmt.Errorf("%s: %q is not a resource type", NamedTypes, resourceType)
			case mapped || free:
				return fmt.Errorf("%s: %s is priced or free elsewhere", NamedTypes, resourceType)
			case s.named[key] != "":
				return fmt.Errorf("%s: lists %s twice", NamedTypes, resourceType)
			}
			s.named[key] = group.Reason
		}
	}
	return nil
}
