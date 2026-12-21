package config

import (
	"fmt"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/configdoc"
	"github.com/Costroid/costroid/internal/focus"
)

// keyWorkload is the top-level key that names the repository's workload.
const keyWorkload = "workload"

// Workload reads the workload a costroid.yml names, empty when it names none.
// A value that is not a string, or that misses the rule every label a caller
// names follows, comes back empty with a problem that never repeats it: it can
// be a key pasted by mistake. A file that is not YAML is an error.
func Workload(data []byte) (string, *Problem, error) {
	root, err := configdoc.Parse(data)
	if err != nil {
		return "", nil, fmt.Errorf("config: parse costroid.yml: %w", err)
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return "", nil, nil
	}
	node := valueOf(resolved(root.Content[0]), keyWorkload)
	if node == nil {
		return "", nil, nil
	}
	value := text(node)
	if value == "" {
		return "", &Problem{Path: "/" + keyWorkload, Message: "workload takes a string"}, nil
	}
	if err := focus.CheckNamedTag(focus.TagWorkload, value); err != nil {
		return "", &Problem{Path: "/" + keyWorkload, Message: "workload " + err.Error()}, nil
	}
	return value, nil, nil
}
