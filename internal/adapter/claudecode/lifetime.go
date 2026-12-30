package claudecode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/focus"
)

// The variables that choose how long Claude Code's cache writes last.
const (
	fiveMinuteCacheVariable      = "FORCE_PROMPT_CACHING_5M"
	conversationLifetimeVariable = "CLAUDE_CODE_PROMPT_CACHE_TTL"
	outsideLifetimeVariable      = "CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL"
	oneHourCacheVariable         = "ENABLE_PROMPT_CACHING_1H"
)

// The settings of the same meaning as the two lifetime variables.
const (
	conversationLifetimeSetting = "promptCacheTtl"
	outsideLifetimeSetting      = "subagentPromptCacheTtl"
)

// The options that choose which settings files Claude Code reads.
const (
	settingSourcesFlag = "--setting-sources"
	restrictedFlag     = "--restricted"
)

// The settings files Claude Code reads, as --setting-sources names them.
const (
	sourceLocal   = "local"
	sourceProject = "project"
	sourceUser    = "user"
)

// settingsBytes is the largest --settings file Claude Code takes.
const settingsBytes = 2 << 20

// cacheLifetimes are the classes that take cache writes with no stated
// lifetime: of the main conversation, and of the requests outside it, such as
// a subagent's. Empty means that nothing chose one.
type cacheLifetimes struct {
	conversation, outside focus.TokenClass
}

// of is the class for a request of the main conversation, or outside it.
func (l cacheLifetimes) of(outside bool) focus.TokenClass {
	if outside {
		return l.outside
	}
	return l.conversation
}

// or fills what nothing chose.
func (l cacheLifetimes) or(other cacheLifetimes) cacheLifetimes {
	if l.conversation == "" {
		l.conversation = other.conversation
	}
	if l.outside == "" {
		l.outside = other.outside
	}
	return l
}

// lifetimeClass reads a lifetime as Claude Code writes it, which takes no
// other spelling. Anything else is empty.
func lifetimeClass(text string) focus.TokenClass {
	switch text {
	case "5m":
		return focus.CacheWrite5m
	case "1h":
		return focus.CacheWrite1h
	}
	return ""
}

// settingsObject is one settings file's keys, and the variables its env sets.
type settingsObject struct {
	keys map[string]json.RawMessage
	env  map[string]string
}

// parseSettings reads a settings object. It is false for one that Claude Code
// passes over whole: not a JSON object, or with an env that is none.
func parseSettings(data []byte) (settingsObject, bool) {
	var object settingsObject
	if json.Unmarshal(data, &object.keys) != nil {
		return settingsObject{}, false
	}
	var env map[string]json.RawMessage
	if raw, ok := object.keys["env"]; ok && json.Unmarshal(raw, &env) != nil {
		return settingsObject{}, false
	}
	object.env = map[string]string{}
	for name, raw := range env {
		text, ok := jsonString(raw)
		// A number and a boolean stand as their text. A list, an object and null
		// set nothing.
		if !ok && !strings.ContainsRune("{[n", rune(raw[0])) {
			text, ok = string(raw), true
		}
		if ok {
			object.env[name] = text
		}
	}
	return object, true
}

// readSettingsFile reads a settings file. It is false for a file that is not
// there, or that Claude Code would not take.
func readSettingsFile(path string) (settingsObject, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > settingsBytes {
		return settingsObject{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return settingsObject{}, false
	}
	return parseSettings(data)
}

// settingsPath is the file of a settings source: the project's two are in the
// directory Claude Code starts in, and the user's is in its config directory.
func settingsPath(source, dir, configDir string) string {
	switch source {
	case sourceLocal:
		return filepath.Join(dir, ".claude", "settings.local.json")
	case sourceProject:
		return filepath.Join(dir, ".claude", "settings.json")
	default:
		return filepath.Join(configDir, "settings.json")
	}
}

// commandSettings are the settings a command's Claude Code reads, the first to
// win first: its --settings, the project's local file, the project's file and
// the user's. --setting-sources names which files are read, and --restricted
// leaves them all out. An organization's managed settings are not read.
func commandSettings(argv []string, dir, configDir string) []settingsObject {
	var read []settingsObject
	add := func(object settingsObject, ok bool) {
		if ok {
			read = append(read, object)
		}
	}
	if value, ok := lastOption(argv, settingsFlag); ok {
		if strings.HasPrefix(strings.TrimSpace(value), "{") {
			add(parseSettings([]byte(value)))
		} else {
			add(readSettingsFile(value))
		}
	}
	if _, restricted := lastOption(argv, restrictedFlag); restricted {
		return read
	}
	sources := []string{sourceLocal, sourceProject, sourceUser}
	if value, ok := lastOption(argv, settingSourcesFlag); ok {
		var named []string
		for _, source := range strings.Split(value, ",") {
			named = append(named, strings.TrimSpace(source))
		}
		sources = slices.DeleteFunc(sources, func(source string) bool { return !slices.Contains(named, source) })
	}
	for _, source := range sources {
		if source == sourceUser && configDir == "" || source != sourceUser && dir == "" {
			continue
		}
		add(readSettingsFile(settingsPath(source, dir, configDir)))
	}
	return read
}

// chosenLifetimes are the lifetimes the environment and the settings choose,
// in Claude Code's own order: FORCE_PROMPT_CACHING_5M, the variable of the
// conversation or of what is outside it, the setting of the same, and
// ENABLE_PROMPT_CACHING_1H. A variable in a settings file's env replaces the
// one the process started with, and a value Claude Code does not know chooses
// nothing.
func chosenLifetimes(settings []settingsObject) cacheLifetimes {
	variable := func(name string) string {
		for _, object := range settings {
			if value, ok := object.env[name]; ok {
				return value
			}
		}
		return os.Getenv(name)
	}
	if turnedOn(variable(fiveMinuteCacheVariable)) {
		return cacheLifetimes{conversation: focus.CacheWrite5m, outside: focus.CacheWrite5m}
	}
	choice := func(name, setting string) focus.TokenClass {
		if class := lifetimeClass(variable(name)); class != "" {
			return class
		}
		for _, object := range settings {
			text, _ := jsonString(object.keys[setting])
			if class := lifetimeClass(text); class != "" {
				return class
			}
		}
		return ""
	}
	chosen := cacheLifetimes{
		conversation: choice(conversationLifetimeVariable, conversationLifetimeSetting),
		outside:      choice(outsideLifetimeVariable, outsideLifetimeSetting),
	}
	if turnedOn(variable(oneHourCacheVariable)) {
		return chosen.or(cacheLifetimes{conversation: focus.CacheWrite1h, outside: focus.CacheWrite1h})
	}
	return chosen
}

// turnedOn says whether a variable's value turns a behaviour of Claude Code
// on: 1, true, yes or on, in any casing.
func turnedOn(value string) bool {
	return slices.Contains([]string{"1", "true", "yes", "on"}, strings.ToLower(value))
}

// noKeyLifetimes are Claude Code's own defaults for a session that states no
// API key, read as a subscription's: an hour for the conversation and five
// minutes for a subagent.
var noKeyLifetimes = cacheLifetimes{conversation: focus.CacheWrite1h, outside: focus.CacheWrite5m}

// unstatedWrites are the classes that take cache writes whose lifetime the
// source did not state: the lifetimes the run chose, and where it chose none
// Claude Code's own defaults. On an API key or behind the run's gateway those
// are five minutes for every request.
func (s *Session) unstatedWrites() cacheLifetimes {
	defaults := noKeyLifetimes
	if s.keyBilled() || s.billedThroughGateway {
		defaults.conversation = focus.CacheWrite5m
	}
	return s.chosen.or(defaults)
}
