package comment

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/configdoc"
	"github.com/Costroid/costroid/internal/policy"
)

// Config is what the comment reads from costroid.yml.
type Config struct {
	ShowCost bool
	// ReceiptsOff is true when comment.receipts turns receipts off, or is
	// not a switch, so a report reads none whatever the workflow asks.
	ReceiptsOff bool
	// Opportunities is comment.opportunities, nil when the file does not set
	// it, and false when its value is not a switch.
	Opportunities *bool
	// CheaperSettingsOff is true when comment.cheaper_settings turns every
	// cheaper setting off, or is of no form this release reads, and
	// CheaperExcept are the addresses its except list leaves out.
	CheaperSettingsOff bool
	CheaperExcept      []string
	// Suggestions is true when comment.suggestions asks for a suggestion on
	// the line that a cheaper setting changes.
	Suggestions bool
	// SuggestionsStated is true where the file sets comment.suggestions, to
	// whatever value.
	SuggestionsStated bool
}

// CheaperLeftOut says whether the file leaves the cheaper settings of a
// resource out. An entry of the except list is an address as the comment
// writes it, or the start of one before a *.
func (c Config) CheaperLeftOut(address string) bool {
	return c.CheaperSettingsOff || slices.ContainsFunc(c.CheaperExcept, func(entry string) bool {
		start, open := strings.CutSuffix(entry, "*")
		return entry == address || open && strings.HasPrefix(address, start)
	})
}

// OpportunitiesOn says whether a report states the savings opportunities that
// name a resource the pull request changes. Unset, it does on a repository
// known to be private: to name one says that the organization's bill holds
// that cost.
func (c Config) OpportunitiesOn(private bool) bool {
	if c.Opportunities == nil {
		return private
	}
	return *c.Opportunities
}

// reservedKeys are named by the schema and read by nothing yet.
var reservedKeys = map[string]bool{
	"budget_owner": true,
	"assumptions":  true,
	"catalog":      true,
	"agents":       true,
}

// knownKeys are the keys this release reads, by the mapping that holds them.
// The policy's own parser names its keys, so the two never drift apart.
var knownKeys = map[string]map[string]bool{
	"":         {"comment": true, "policy": true, "approval": true, policy.PackKey: true, "prices": true, "workload": true, "kubernetes": true},
	"comment":  {"show_cost": true, "receipts": true, "opportunities": true, "cheaper_settings": true, "suggestions": true},
	"prices":   {"models": true},
	"policy":   keySet(policy.Keys()),
	"approval": keySet(policy.ApprovalKeys()),
}

func keySet(keys []string) map[string]bool {
	set := make(map[string]bool, len(keys))
	for _, key := range keys {
		set[key] = true
	}
	return set
}

// printableKey is what a key may hold to be named in the job log. A key is the
// repository's own text, and a log line must never carry a workflow command.
var printableKey = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// ParseConfig reads costroid.yml. A file that is empty, ~, null or only ---,
// a section with no value, or an absent key leaves the default. A key the
// comment does not read never fails the read: it is a warning. The warnings
// come back in the file's order, with or without an error, each the line a
// job's log shows for it, without its line feed. The caller prints or logs
// them: the report job's log is where a reader of costroid.yml looks, and a
// service's log has a form of its own.
func ParseConfig(data []byte) (Config, []string, error) {
	root, err := configdoc.Parse(data)
	if err != nil {
		return Config{}, nil, fmt.Errorf("comment: parse costroid.yml: %w", err)
	}
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 && root.Content[0].Kind != yaml.MappingNode && root.Content[0].Tag != "!!null" {
		return Config{}, nil, errors.New("comment: costroid.yml is not a mapping")
	}
	var warnings []string
	for _, unread := range unreadKeys(&root) {
		warnings = append(warnings, fmt.Sprintf("costroid: warning: costroid.yml: %s", unread))
	}
	if err := statedOnce(&root); err != nil {
		return Config{}, warnings, err
	}
	showCost, word, err := readSwitch(&root, "show_cost")
	warnings = append(warnings, word...)
	if err != nil {
		return Config{}, warnings, err
	}
	// A receipts value that is not a switch turns receipts off, and leaves
	// show_cost as the file sets it.
	receipts, word, err := readSwitch(&root, "receipts")
	warnings = append(warnings, word...)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("costroid: warning: no receipt is read: %s", strings.TrimPrefix(err.Error(), "comment: ")))
	}
	config := Config{ShowCost: showCost, ReceiptsOff: !receipts || err != nil}
	// An opportunities value that is not a switch turns them off.
	if section := child(&root, "comment"); section != nil && child(section, "opportunities") != nil {
		opportunities, word, err := readSwitch(&root, "opportunities")
		warnings = append(warnings, word...)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("costroid: warning: no savings opportunity is read: %s", strings.TrimPrefix(err.Error(), "comment: ")))
		}
		config.Opportunities = &opportunities
	}
	except, word, err := readExcept(&root)
	warnings = append(warnings, word...)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("costroid: warning: no cheaper setting is stated: %s", strings.TrimPrefix(err.Error(), "comment: ")))
	}
	config.CheaperSettingsOff, config.CheaperExcept = except == nil, except
	// Suggestions are made only where the file asks for them.
	if section := child(&root, "comment"); section != nil && child(section, "suggestions") != nil {
		config.SuggestionsStated = true
		config.Suggestions, word, err = readSwitch(&root, "suggestions")
		warnings = append(warnings, word...)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("costroid: warning: no suggestion is made: %s", strings.TrimPrefix(err.Error(), "comment: ")))
		}
	}
	return config, warnings, nil
}

// maxExcept bounds the except list of comment.cheaper_settings, and
// maxExceptEntry one address of it, in bytes.
const (
	maxExcept      = 200
	maxExceptEntry = 512
)

// readExcept reads comment.cheaper_settings: a switch, or a mapping whose
// except lists the addresses to leave out. It answers nil when every cheaper
// setting is off, and an empty list when none is.
func readExcept(root *yaml.Node) (except []string, warnings []string, err error) {
	section := child(root, "comment")
	if section == nil || child(section, "cheaper_settings") == nil {
		return []string{}, nil, nil
	}
	value := child(section, "cheaper_settings")
	if value.Kind != yaml.MappingNode {
		on, warnings, err := readSwitch(root, "cheaper_settings")
		switch {
		case err != nil:
			return nil, warnings, errors.New("comment: comment.cheaper_settings in costroid.yml must be true, false, or a mapping with except")
		case !on:
			return nil, warnings, nil
		}
		return []string{}, warnings, nil
	}
	list := child(value, "except")
	off := fmt.Errorf("comment: comment.cheaper_settings in costroid.yml must hold except alone, a list of up to %d addresses, each a text of up to %d bytes with a * at its end or none", maxExcept, maxExceptEntry)
	if len(value.Content) != 2 || list == nil || list.Kind != yaml.SequenceNode || len(list.Content) > maxExcept {
		return nil, nil, off
	}
	except = []string{}
	for _, entry := range list.Content {
		if entry.Kind == yaml.AliasNode {
			entry = entry.Alias
		}
		if entry.Kind != yaml.ScalarNode || entry.Tag != "!!str" || entry.Value == "" || len(entry.Value) > maxExceptEntry || strings.Contains(strings.TrimSuffix(entry.Value, "*"), "*") {
			return nil, nil, off
		}
		except = append(except, entry.Value)
	}
	return except, nil, nil
}

// statedOnce refuses a file that states comment, or a key under it, twice: the
// one passed over could be the show_cost that withholds the amounts.
func statedOnce(root *yaml.Node) error {
	if len(root.Content) == 0 {
		return nil
	}
	err := configdoc.Once(root.Content[0], "comment")
	if err == nil {
		err = configdoc.Once(child(root, "comment"))
	}
	if err != nil {
		return fmt.Errorf("comment: %w", err)
	}
	return nil
}

// readSwitch reads one of the comment's switches, true when absent. A YAML
// 1.1 word such as yes or no keeps its meaning and comes back with a warning,
// because YAML 1.2 reads it as a string. Any other value is an error. The
// error never repeats the value, which is the repository's own text.
func readSwitch(root *yaml.Node, key string) (on bool, warnings []string, err error) {
	section := child(root, "comment")
	if section == nil || section.Tag == "!!null" {
		return true, nil, nil
	}
	if section.Kind != yaml.MappingNode {
		return false, nil, errors.New("comment: comment in costroid.yml is not a mapping")
	}
	value := child(section, key)
	if value == nil {
		return true, nil, nil
	}
	if value.Kind == yaml.ScalarNode && value.Tag == "!!bool" && value.Decode(&on) == nil {
		return on, nil, nil
	}
	if value.Kind == yaml.ScalarNode && value.Decode(&on) == nil {
		return on, []string{fmt.Sprintf("costroid: warning: costroid.yml: comment.%s is a YAML 1.1 word and reads as %t; write true or false", key, on)}, nil
	}
	return false, nil, fmt.Errorf("comment: comment.%s in costroid.yml must be true or false", key)
}

// child is the value of a mapping's key, nil when the node is not a mapping
// or lacks the key. A document is read as the mapping it holds, and an alias
// as the node it names, as validate reads it.
func child(node *yaml.Node, key string) *yaml.Node {
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value != key {
			continue
		}
		if value := node.Content[i+1]; value.Kind != yaml.AliasNode {
			return value
		}
		return node.Content[i+1].Alias
	}
	return nil
}

// unreadKeys says, for each key this release does not read, why it has no
// effect, in the file's order.
func unreadKeys(root *yaml.Node) []string {
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return nil
	}
	var warnings []string
	var walk func(node *yaml.Node, parent string)
	walk = func(node *yaml.Node, parent string) {
		if node.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i].Value, node.Content[i+1]
			path := key
			if parent != "" {
				path = parent + "." + key
			}
			switch {
			case parent == "" && reservedKeys[key]:
				warnings = append(warnings, key+" is reserved and not read yet, so it has no effect")
			case !knownKeys[parent][key]:
				warnings = append(warnings, unknownKey(path))
			case knownKeys[path] != nil:
				walk(value, path)
			}
		}
	}
	walk(root.Content[0], "")
	return warnings
}

func unknownKey(path string) string {
	if !printableKey.MatchString(path) {
		return "a key with characters outside A-Z, a-z, 0-9, _, . and - is not one Costroid reads, so it has no effect"
	}
	return path + " is not a key Costroid reads, so it has no effect"
}
