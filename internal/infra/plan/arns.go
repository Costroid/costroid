package plan

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

// CloudFormationARNs is the file, among the mapping files, that says how the
// ARN of a resource is made of the id a stack knows it by.
const CloudFormationARNs = "aws/cloudformation/arns.yaml"

// arnsSchema is the version of the format of CloudFormationARNs.
const arnsSchema = "costroid.arns/v1"

type arnFile struct {
	Schema string             `yaml:"schema"`
	Types  map[string]arnForm `yaml:"types"`
	None   map[string]string  `yaml:"none"`
}

// arnForm is how the ARN of a type is written.
type arnForm struct {
	ARN     string      `yaml:"arn"`
	ID      string      `yaml:"id"`
	Sources []arnSource `yaml:"sources"`

	id *regexp.Regexp
}

// arnSource is a page that states a part of the form.
type arnSource struct {
	URL       string `yaml:"url"`
	Retrieved string `yaml:"retrieved"`
	Quote     string `yaml:"quote"`
}

// arnItself is the form of a type whose id is its ARN.
const arnItself = "${Id}"

var (
	// anARN and noARN are the ids of a type by whether its id is its ARN.
	anARN = regexp.MustCompile(`^(?P<Id>arn:[^:]+:[^:]+:[^:]*:[^:]*:.+)$`)
	noARN = regexp.MustCompile(`^(?P<Id>.+)$`)
	// arnPart is a part of a form that a resource fills.
	arnPart = regexp.MustCompile(`\$\{([A-Za-z]+)\}`)
	// arnStart is the start of a form, up to the account.
	arnStart = regexp.MustCompile(`^arn:\$\{Partition\}:[a-z0-9-]+:(\$\{Region\})?:(\$\{Account\})?:.*\$\{Id\}$`)
)

// arnForms reads CloudFormationARNs once, by the names of the types in lower
// case.
var arnForms = sync.OnceValues(func() (map[string]arnForm, error) {
	text, err := fs.ReadFile(mappings.Files, CloudFormationARNs)
	if err != nil {
		return nil, err
	}
	return readARNs(text)
})

func readARNs(text []byte) (map[string]arnForm, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	var file arnFile
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s: %w", CloudFormationARNs, err)
	}
	if file.Schema != arnsSchema {
		return nil, fmt.Errorf("%s: schema is %q, and this release reads %s", CloudFormationARNs, file.Schema, arnsSchema)
	}
	forms := make(map[string]arnForm, len(file.Types))
	for name, form := range file.Types {
		if err := form.ready(); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", CloudFormationARNs, name, err)
		}
		if _, twice := file.None[name]; twice {
			return nil, fmt.Errorf("%s: %s: has a form and a reason it has none", CloudFormationARNs, name)
		}
		forms[strings.ToLower(name)] = form
	}
	return forms, nil
}

// ready checks a form and compiles what reads the id.
func (f *arnForm) ready() error {
	switch {
	case f.ARN == arnItself && f.ID == "":
		f.id = anARN
	case !arnStart.MatchString(f.ARN):
		return errors.New("arn needs a partition, a service, a Region, an account and an id")
	case f.ID == "":
		f.id = noARN
	default:
		var err error
		if f.id, err = regexp.Compile(f.ID); err != nil {
			return fmt.Errorf("id: %w", err)
		}
	}
	for _, part := range arnPart.FindAllStringSubmatch(f.ARN, -1) {
		if !slices.Contains([]string{"Partition", "Region", "Account"}, part[1]) && f.id.SubexpIndex(part[1]) < 0 {
			return fmt.Errorf("nothing gives %s", part[0])
		}
	}
	if len(f.Sources) == 0 {
		return errors.New("a form needs a source")
	}
	for _, source := range f.Sources {
		if _, err := time.Parse(time.DateOnly, source.Retrieved); err != nil || source.Quote == "" || !strings.HasPrefix(source.URL, "https://") {
			return errors.New("a source needs a page, the day it was read and what it says")
		}
	}
	return nil
}

// of answers the ARN of the resource that a stack knows by the id, and nothing
// when the id has not the type's form or the type has none. home is the ARN of
// the stack up to the account.
func (f arnForm) of(id, home string) string {
	if f.id == nil {
		return ""
	}
	parts := strings.Split(home, ":")
	match := f.id.FindStringSubmatch(id)
	switch {
	case match == nil:
		return ""
	case f.ARN == arnItself:
		return id
	case len(parts) != 5 || strings.HasPrefix(id, "arn:"):
		return ""
	}
	return arnPart.ReplaceAllStringFunc(f.ARN, func(part string) string {
		switch name := part[2 : len(part)-1]; name {
		case "Partition":
			return parts[1]
		case "Region":
			return parts[3]
		case "Account":
			return parts[4]
		default:
			return match[f.id.SubexpIndex(name)]
		}
	})
}
