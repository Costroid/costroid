package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/config"
	"go.yaml.in/yaml/v3"
)

// namesPage is the section of the configuration page on prices.models.
const namesPage = "https://docs.costroid.com/configuration#name-a-model-a-gateway-or-a-cloud-renames"

// workflowModelPattern holds a model name to the characters a row's
// costroid/model takes. A value outside it is not read as a model.
var workflowModelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,127}$`)

// modelAgents are the agents whose command line a step's run names a model
// on, each with whether it takes -m for --model.
var modelAgents = map[string]bool{"claude": false, "codex": true, "opencode": true}

// workflowModel is a model a workflow names, and the workflow.
type workflowModel struct {
	path, name string
}

// modelLines warn of each model a workflow names that no sheet of the
// catalog prices and no entry of costroid.yml's prices.models names, since
// its requests then take a fallback price. The fix says where to name the
// model, and the entry to write when a cloud's shape of the name reads as one.
// A name that shows an earlier version of a model a sheet prices is the
// provider's own, so the fix is a newer release.
func modelLines(root string, flows []workflow) ([]finding, error) {
	named := workflowModels(flows)
	if len(named) == 0 {
		return nil, nil
	}
	pinned, err := catalog.Load()
	if err != nil {
		return nil, err
	}
	names, err := repositoryNames(root, pinned)
	if err != nil {
		return nil, err
	}
	var lines []finding
	for _, model := range named {
		if _, stated := names.PriceAs(model.name); stated || !pinned.Unpriced(model.name) {
			continue
		}
		if pinned.Earlier(model.name) {
			lines = append(lines, warn(fmt.Sprintf("%s names the model %s, which no sheet of catalog %s prices, so its requests take the price of the nearest version a sheet does",
				model.path, model.name, pinned.Version()), "install the newest release, whose catalog may price it"))
			continue
		}
		fix := fmt.Sprintf("if %s is a name your gateway or cloud gives a model, say which model it is under prices.models in %s, as %s shows", model.name, configFile, namesPage)
		if target, found := pinned.Suggest(model.name); found {
			fix += "; it reads as " + target.String()
		}
		lines = append(lines, warn(fmt.Sprintf("%s names the model %s, which no sheet of catalog %s prices and no entry of prices.models in %s names, so its requests are priced at the sheet's fallback",
			model.path, model.name, pinned.Version(), configFile), fix))
	}
	return lines, nil
}

// endedLines warn of each price of the embedded catalog that ended by at's day
// for a model a workflow names, by its own name or by what prices.models says
// it is. The others are one ok line that counts them: doctor cannot see the
// model an agent picks when no workflow names one, and a team can do nothing
// about the price of a model it does not run.
func endedLines(root string, flows []workflow, at time.Time) ([]finding, error) {
	pinned, err := catalogCarried()
	if err != nil {
		return nil, err
	}
	all := pinned.Ended(at)
	if len(all) == 0 {
		return nil, nil
	}
	named := workflowModels(flows)
	var names catalog.Names
	if len(named) > 0 {
		if names, err = repositoryNames(root, pinned); err != nil {
			return nil, err
		}
	}
	var lines []finding
	others := 0
	for _, ended := range all {
		if !slices.ContainsFunc(named, func(model workflowModel) bool {
			if target, stated := names.PriceAs(model.name); stated {
				return target.Provider == ended.Provider && target.Model == ended.Model
			}
			return model.name == ended.Model || model.name == ended.Provider+"/"+ended.Model
		}) {
			others++
			continue
		}
		lines = append(lines, endedLine(pinned.Version(), ended))
	}
	switch others {
	case 0:
	case 1:
		lines = append(lines, ok("1 price of catalog %s ended, for a model no workflow here names: costroid version --verbose names it", pinned.Version()))
	default:
		lines = append(lines, ok("%d prices of catalog %s ended, each for a model no workflow here names: costroid version --verbose names them", others, pinned.Version()))
	}
	return lines, nil
}

// repositoryNames is what costroid.yml at root states under prices.models. A
// missing file, or one that is not YAML, which configLines names, states
// nothing.
func repositoryNames(root string, pinned *catalog.Catalog) (catalog.Names, error) {
	data, err := os.ReadFile(filepath.Join(root, configFile))
	if errors.Is(err, fs.ErrNotExist) {
		return catalog.Names{}, nil
	}
	if err != nil {
		return catalog.Names{}, fmt.Errorf("read %s: %w", configFile, err)
	}
	names, _, err := config.Names(data, func() (*catalog.Catalog, error) { return pinned, nil })
	if err != nil {
		return catalog.Names{}, nil
	}
	return names, nil
}

// workflowModels lists, once each and in order, the models the workflows
// name for an agent: --model after claude, codex or opencode in a step's run,
// and -m after codex or opencode; --model in claude_args; the model input of
// openai/codex-action; and ANTHROPIC_MODEL in an env. A value that holds $
// is an expression or a variable, which doctor does not resolve.
func workflowModels(flows []workflow) []workflowModel {
	var found []workflowModel
	add := func(flow workflow, value string) {
		value = strings.Trim(value, `"'`)
		model := workflowModel{path: flow.path, name: value}
		if strings.Contains(value, "$") || !workflowModelPattern.MatchString(value) || slices.Contains(found, model) {
			return
		}
		found = append(found, model)
	}
	for _, flow := range flows {
		if flow.root == nil {
			continue
		}
		eachEntry(flow.root, func(holder, key, value *yaml.Node) {
			if value.Kind != yaml.ScalarNode {
				return
			}
			switch key.Value {
			case "run":
				for _, model := range runModels(value.Value) {
					add(flow, model)
				}
			case "claude_args":
				for _, model := range flagModels(strings.Fields(value.Value), false) {
					add(flow, model)
				}
			case "ANTHROPIC_MODEL":
				add(flow, value.Value)
			case "model":
				if strings.HasPrefix(stepUses(holder), codexAction+"@") {
					add(flow, value.Value)
				}
			}
		})
	}
	return found
}

// stepUses is the uses of a step, the mapping that holds a with, or empty.
func stepUses(step *yaml.Node) string {
	if step == nil {
		return ""
	}
	for i := 0; i+1 < len(step.Content); i += 2 {
		if step.Content[i].Value == "uses" && step.Content[i+1].Kind == yaml.ScalarNode {
			return step.Content[i+1].Value
		}
	}
	return ""
}

// eachEntry calls visit for every key and value of every mapping under node,
// with the mapping that holds that mapping under a key, nil at the top, and
// aliases followed once.
func eachEntry(node *yaml.Node, visit func(holder, key, value *yaml.Node)) {
	seen := map[*yaml.Node]bool{}
	var walk func(node, holder *yaml.Node)
	walk = func(node, holder *yaml.Node) {
		node = dealiased(node)
		if node == nil || seen[node] {
			return
		}
		seen[node] = true
		if node.Kind != yaml.MappingNode {
			for _, child := range node.Content {
				walk(child, holder)
			}
			return
		}
		for i := 0; i+1 < len(node.Content); i += 2 {
			value := dealiased(node.Content[i+1])
			visit(holder, node.Content[i], value)
			walk(value, node)
		}
	}
	walk(node, nil)
}

// dealiased is the node an alias marks, or the node itself.
func dealiased(node *yaml.Node) *yaml.Node {
	for node != nil && node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	return node
}

// runModels reads the models a step's run names on an agent's command line,
// a line continued with a backslash read as one.
func runModels(script string) []string {
	var models []string
	for line := range strings.Lines(strings.ReplaceAll(script, "\\\n", " ")) {
		words := strings.Fields(line)
		for index, word := range words {
			short, agent := modelAgents[path.Base(word)]
			if agent {
				models = append(models, flagModels(words[index+1:], short)...)
				break
			}
		}
	}
	return models
}

// flagModels reads the values of --model, and of -m where short says the
// agent takes it, in a command line's words.
func flagModels(words []string, short bool) []string {
	var models []string
	for index, word := range words {
		if value, found := strings.CutPrefix(word, "--model="); found {
			models = append(models, value)
			continue
		}
		if (word == "--model" || short && word == "-m") && index+1 < len(words) {
			models = append(models, words[index+1])
		}
	}
	return models
}
