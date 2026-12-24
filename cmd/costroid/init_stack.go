package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

// foundStack is what a repository's files say of the CloudFormation it
// deploys: the template the workflow prices or the CDK app that writes it, and
// what SAM's settings name.
type foundStack struct {
	// template is the one the workflow prices, by its path from the root, and
	// others are those it leaves. Both are empty for a CDK app.
	template string
	others   []string
	// sam says that the template is one of SAM, whose code AWS reads from a
	// bucket.
	sam bool
	// app is the directory of the CDK app, stacks the ones its code names, and
	// apps the directories of the other apps.
	app          string
	stacks, apps []string
	// qualifier is the part of the CDK's bucket that an app can choose.
	qualifier string
	// installs are the commands that install what the app needs, run in its
	// directory, and hosts are the ones they reach. ownCDK says that a
	// package.json of the app or above it names its packages, and so the CDK's
	// command.
	installs []string
	hosts    []string
	ownCDK   bool
	// unread says that init found no list of the packages of the app.
	unread bool
	// settings are the name of the stack, its Region and the bucket, where the
	// repository states them, by the setting of the workflow.
	settings map[string]string
}

const (
	samSettings = "samconfig.toml"
	cdkSettings = "cdk.json"
	// cdkOutput is where the CDK writes its templates, in the app's directory.
	cdkOutput = "cdk.out"
	npmHost   = "registry.npmjs.org:443"
)

var (
	samTransform = []byte("AWS::Serverless-2016-10-31")
	// samSetting is a line of SAM's settings that the workflow has a setting
	// for, and stackSettings are those settings, in the workflow's order.
	// samSection is a line that starts the settings of an environment.
	samSection    = regexp.MustCompile(`^\s*\[\s*"?([A-Za-z0-9_-]+)"?\s*[.\]]`)
	samSetting    = regexp.MustCompile(`^\s*(stack_name|region|s3_bucket)\s*=\s*"([A-Za-z0-9][A-Za-z0-9.-]*)"\s*(?:#.*)?$`)
	samSettingOf  = map[string]string{"stack_name": stackName, "region": stackRegion, "s3_bucket": stackBucket}
	stackSettings = []string{stackName, stackRegion, stackBucket}
	// cdkStack is a stack that the code of an app makes, by the name the CDK
	// lists it under.
	cdkStack = regexp.MustCompile("\\b\\w*Stack\\w*\\(\\s*(?:app|self\\.app|this\\.app)\\s*,\\s*[\"'`]([A-Za-z][A-Za-z0-9-]*)[\"'`]")
	// commentLine is a line of the code that is a comment, in the languages init
	// reads an app in.
	commentLine = regexp.MustCompile(`(?m)^[ \t]*(?://|#|\*).*$`)
	// cdkQualifier is a word the CDK takes for the name of its bucket.
	cdkQualifier = regexp.MustCompile(`^[a-z0-9]{1,10}$`)

	// The parts of the recipe that change for a CDK app.
	stackTemplateLines = regexp.MustCompile(`(?m)^()  # The template, from the repository's root, and the stack it is deployed to\.\n(?:  #.*\n)*  TEMPLATE_FILE: .*$`)
	stackBucketLines   = regexp.MustCompile(`(?m)^()  # A bucket of yours in that Region.*\n(?:  #.*\n)*  TEMPLATE_BUCKET: ""\n`)
	stackTemplateOf    = regexp.MustCompile(`(?m)^()            template=\$TEMPLATE_FILE\n            case \$stack in .*\n`)
	stackPlaced        = regexp.MustCompile(`(?m)^()              set --$`)
	stackStep          = regexp.MustCompile(`(?m)^()      # A change set holds the resources before the change and after it, and$`)
	awsHost            = regexp.MustCompile(`(?m)^( +)\*\.amazonaws\.com:443$`)
	// cdkHeader words the recipe's header for a CDK app.
	cdkHeader = strings.NewReplacer("Set TEMPLATE_FILE, STACK_NAME and", "Set STACK_NAME and", "what the key needs, and what to change for SAM and the CDK.", "what the key needs.")
)

// The settings of a workflow that prices a stack.
const (
	stackTemplate = "TEMPLATE_FILE"
	stackName     = "STACK_NAME"
	stackRegion   = "AWS_REGION"
	stackBucket   = "TEMPLATE_BUCKET"
)

// stackSetting finds the line of a setting.
func stackSetting(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^( +` + name + `: ).*$`)
}

// findStack reads the CloudFormation a repository deploys. A CDK app writes
// its own templates, so where there is one the others are what its tests or its
// build keep. Of several templates it takes the one of SAM's settings, or else
// the longest.
func findStack(root string) foundStack {
	var templates, apps, settings []string
	sizes, sam := map[string]int64{}, map[string]bool{}
	walkOwn(root, func(file, name string, entry fs.DirEntry) {
		switch {
		case filepath.Base(file) == cdkSettings:
			apps = append(apps, path.Dir(name))
		case filepath.Base(file) == samSettings:
			settings = append(settings, name)
		case isStack(file) && nameable(name):
			templates = append(templates, name)
			text, _ := readStart(file)
			sam[name] = bytes.Contains(text, samTransform)
			if info, err := entry.Info(); err == nil {
				sizes[name] = info.Size()
			}
		}
	})
	if apps = slices.DeleteFunc(apps, func(app string) bool { return !nameable(app) }); len(apps) > 0 {
		// The app nearest to the root is the repository's, and one below it is
		// more often an example or a test.
		slices.SortStableFunc(apps, func(a, b string) int { return cmp.Compare(depth(a), depth(b)) })
		found := findApp(root, apps[0])
		found.apps = apps[1:]
		return found
	}
	found := foundStack{settings: map[string]string{}}
	beside := ""
	if len(settings) > 0 {
		beside = path.Dir(settings[0])
		text, _ := readStart(filepath.Join(root, filepath.FromSlash(settings[0])))
		found.settings = samSettingsOf(string(text))
	}
	if len(templates) == 0 {
		return found
	}
	for _, name := range templates {
		if beside != "" && sam[name] && path.Dir(name) == beside && strings.HasPrefix(path.Base(name), "template.") {
			// The one SAM deploys with those settings comes before any other.
			sizes[name] = math.MaxInt64
		}
	}
	found.template = slices.MaxFunc(templates, func(a, b string) int { return cmp.Compare(sizes[a], sizes[b]) })
	found.others = slices.DeleteFunc(templates, func(name string) bool { return name == found.template })
	found.sam = sam[found.template]
	return found
}

// depth is how many directories a path goes down.
func depth(directory string) int {
	if directory == "." {
		return 0
	}
	return 1 + strings.Count(directory, "/")
}

// samSettingsOf reads the settings of the default environment, which sam deploy
// takes when it is given none, or else of the first that states one. Those of
// two environments are never one stack's.
func samSettingsOf(text string) map[string]string {
	of, first, environment := map[string]map[string]string{}, "", ""
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if section := samSection.FindStringSubmatch(line); section != nil {
			environment = section[1]
		}
		match := samSetting.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		if len(of) == 0 {
			first = environment
		}
		if of[environment] == nil {
			of[environment] = map[string]string{}
		}
		if name := samSettingOf[match[1]]; of[environment][name] == "" {
			of[environment][name] = match[2]
		}
	}
	if stated := of["default"]; stated != nil {
		return stated
	}
	return maps.Clone(of[first])
}

// findApp reads a CDK app: the stacks its code names, and how what it needs is
// installed.
func findApp(root, app string) foundStack {
	found := foundStack{app: app, qualifier: "hnb659fds"}
	at := func(names ...string) string {
		return filepath.Join(append([]string{root, filepath.FromSlash(app)}, names...)...)
	}
	var settings struct {
		// App is the command that runs the app.
		App     string         `json:"app"`
		Context map[string]any `json:"context"`
	}
	if text, err := readStart(at(cdkSettings)); err == nil && json.Unmarshal(text, &settings) == nil {
		if stated, _ := settings.Context["@aws-cdk/core:bootstrapQualifier"].(string); cdkQualifier.MatchString(stated) {
			found.qualifier = stated
		}
	}
	for _, directory := range []string{".", "bin", "src"} {
		sources, _ := os.ReadDir(at(directory))
		for _, source := range sources {
			if !slices.Contains([]string{".ts", ".js", ".mjs", ".py"}, filepath.Ext(source.Name())) {
				continue
			}
			text, _ := readStart(at(directory, source.Name()))
			for _, match := range cdkStack.FindAllSubmatch(codeOf(text), -1) {
				if name := string(match[1]); !slices.Contains(found.stacks, name) {
					found.stacks = append(found.stacks, name)
				}
			}
		}
	}
	found.install(root, strings.Contains(settings.App, "python"))
	return found
}

// codeOf is a source with no line that is a comment alone.
func codeOf(source []byte) []byte { return commentLine.ReplaceAll(source, nil) }

// install says how the packages of the CDK app are installed, by the lock file
// nearest to it, and which hosts that reaches. An app in Python can have a
// package.json too, for the CDK's command alone. For an app in another language
// it names no command.
func (f *foundStack) install(root string, python bool) {
	holds := func(directory, name string) bool {
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(directory), name))
		return err == nil && info.Mode().IsRegular()
	}
	f.hosts = []string{npmHost}
	if holds(f.app, "requirements.txt") && (python || !holds(f.app, "package.json")) {
		f.installs = []string{"python3 -m venv .venv", ". .venv/bin/activate", "pip install --requirement requirements.txt"}
		f.hosts = append(f.hosts, "pypi.org:443", "files.pythonhosted.org:443")
		if !holds(f.app, "package.json") {
			return
		}
	} else if python {
		f.unread = true
	}
	install := func(up, command string, hosts ...string) {
		if up != "" {
			command = "(cd " + strings.TrimSuffix(up, "/") + " && " + command + ")"
		}
		f.ownCDK, f.installs, f.hosts = true, append(f.installs, command), append(f.hosts, hosts...)
	}
	// named is the way to the nearest package.json, for an app with no lock file.
	named, found := "", false
	for directory, up := f.app, ""; ; directory, up = path.Dir(directory), up+"../" {
		if !found && holds(directory, "package.json") {
			named, found = up, true
		}
		switch {
		case holds(directory, "package-lock.json"):
			install(up, "npm ci")
		case holds(directory, "yarn.lock"):
			install(up, "yarn install --frozen-lockfile", "registry.yarnpkg.com:443")
		case holds(directory, "pnpm-lock.yaml"):
			install(up, "npx --yes pnpm install --frozen-lockfile")
		case directory != ".":
			continue
		case found:
			install(named, "npm install")
		default:
			f.unread = true
		}
		return
	}
}

// synthesizes is the command that writes the templates of the stack. An app
// with no package.json has no package of its own that holds the CDK's command.
func (f foundStack) synthesizes() string {
	command := "npx --yes aws-cdk@2 synth"
	if f.ownCDK {
		command = "npx cdk synth"
	}
	// The list goes through xargs, which gives the CDK each name of it alone.
	return "xargs " + command + ` --quiet --no-notices <<<"$STACK_NAME"
` + nestedTemplates
}

// nestedTemplates has each template of the CDK's name that of a nested stack by
// its file, so that the step after it uploads both. The CDK names the place it
// is at once cdk deploy has uploaded it.
const nestedTemplates = `# Names the template of each nested stack by its file, for the next step to
# upload.
find ` + cdkOutput + ` -name '*.template.json' | while read -r template; do
  jq '(.Resources[]? | select(.Metadata["aws:asset:property"]? == "TemplateURL")) |= (.Properties.TemplateURL = .Metadata["aws:asset:path"])' "$template" >"$RUNNER_TEMP/template.json"
  cp "$RUNNER_TEMP/template.json" "$template"
done`

// lines are those the workflow or the template takes from what init found. A
// CDK app needs a step of its own, which only GitHub's workflow has room for.
func (f foundStack) lines(host string) []recipeLine {
	if f.app == "" {
		var lines []recipeLine
		if f.template != "" {
			lines = append(lines, recipeLine{stackSetting(stackTemplate), f.template})
		}
		for _, name := range stackSettings {
			if value := f.settings[name]; value != "" {
				lines = append(lines, recipeLine{stackSetting(name), value})
			}
		}
		return lines
	}
	var lines []recipeLine
	if host != githubHost {
		if len(f.stacks) > 0 {
			lines = append(lines, recipeLine{stackSetting(stackName), f.stacks[0]})
		}
		return lines
	}
	if len(f.stacks) > 0 {
		lines = append(lines, recipeLine{stackSetting(stackName), strings.Join(f.stacks[:min(len(f.stacks), maxPlanJobs)], " ")})
	}
	const inScript, inStack = "          ", "              "
	output := path.Join(f.app, cdkOutput)
	placed := strings.Join([]string{
		"# The CDK says which template is the stack's, what AWS calls it, and which",
		"# account and Region it is for where the code states them. Its own bucket is",
		"# named after both. Each stage of an app has a directory with a manifest.",
		"found=$(find " + output + ` -name manifest.json -exec jq -r --arg stack "$stack" '`,
		`  (input_filename | rtrimstr("manifest.json")) as $in | .artifacts // empty | to_entries[]`,
		`  | select(.value.type == "aws:cloudformation:stack" and (.value.displayName // .key) == $stack)`,
		`  | "\($in)\(.value.properties.templateFile) \(.value.properties.stackName // .key) \(.value.environment)"' {} +)`,
		`if [ -z "$found" ]; then`,
		`  echo "::error::The app has no stack named $stack. The command npx cdk list names those it has."`,
		"  exit 1",
		"fi",
		`read -r template name place <<<"$found"`,
		"account=$(aws sts get-caller-identity --query Account --output text)",
		`IFS=/ read -r _ _ owner region <<<"$place"`,
		`if [ "$owner" != unknown-account ] && [ "$owner" != "$account" ]; then`,
		`  echo "::error::$stack is for another AWS account than the one the key is of."`,
		"  exit 1",
		"fi",
		`[ "$region" = unknown-region ] || AWS_REGION=$region`,
		"TEMPLATE_BUCKET=cdk-" + f.qualifier + "-assets-$account-$AWS_REGION",
		"stack=$name",
		"set --",
	}, "\n"+inStack)
	step := `      # Has the CDK write the templates, which runs the branch's code, so this step
      # gets no credential. Put what else your app needs to be built before it.
      - name: Synthesize
`
	if f.app != "." {
		step += "        working-directory: " + f.app + "\n"
	}
	step += "        run: |\n" + inScript + strings.ReplaceAll(strings.Join(append(slices.Clone(f.installs), f.synthesizes()), "\n"), "\n", "\n"+inScript) + "\n"
	return append(lines,
		recipeLine{stackTemplateLines, "  # The stack, by the name npx cdk list gives it. For several, list them with a\n  # space between."},
		recipeLine{stackBucketLines, ""},
		recipeLine{stackTemplateOf, ""},
		recipeLine{stackPlaced, strings.ReplaceAll(inStack+placed, "$", "$$")},
		recipeLine{stackStep, strings.ReplaceAll(step, "$", "$$") + "      # A change set holds the resources before the change and after it, and"},
		recipeLine{awsHost, strings.Join(f.hosts, "\n            ") + "\n            *.amazonaws.com:443"},
	)
}

// needs writes what init says the recipe leaves to the person for what it
// found: which stack the workflow prices, and which settings are still the
// recipe's own.
func (f foundStack) needs(shipped string) string {
	const (
		prices  = "prices a CloudFormation stack."
		sets    = "Set TEMPLATE_FILE, STACK_NAME and AWS_REGION in it to your own."
		changes = "says what the key needs, and what to change for SAM and the CDK."
	)
	var left []string
	for _, name := range stackSettings {
		if f.settings[name] == "" && (name != stackBucket || f.sam) {
			left = append(left, name)
		}
	}
	var words []string
	switch {
	case f.app != "":
		if len(f.stacks) > 0 {
			left = []string{stackRegion}
		}
		stacks := "prices a stack of it."
		if len(f.stacks) > 1 {
			stacks = "prices the stacks of it."
		}
		where := "the repository's root"
		if f.app != "." {
			where = f.app
		}
		words = []string{"holds CloudFormation and", "holds a CDK app and", prices, stacks + " The step Synthesize builds the app of " + where + "."}
	case f.template == "":
		return shipped
	case f.sam:
		words = []string{"holds CloudFormation and", "holds a SAM app and", prices, "prices the stack of " + f.template + "."}
	default:
		words = []string{prices, "prices the stack of " + f.template + "."}
	}
	setting := "Set " + joinNames(left) + " in it to your own."
	if len(left) == 0 {
		setting = "Its settings come from " + samSettings + ": compare them with your own."
	}
	if f.sam && f.settings[stackBucket] == "" {
		setting += " TEMPLATE_BUCKET names a bucket the key can write to, since AWS reads the code of a SAM app from one."
	}
	if f.app != "" {
		setting += " The change set step uploads each template to the bucket that cdk bootstrap made."
	}
	return strings.NewReplacer(append(words, sets, setting, changes, "says what the key needs.")...).Replace(shipped)
}

// notes say which stacks the workflow prices and which it leaves, and what its
// step leaves to the person.
func (f foundStack) notes() []string {
	var notes []string
	if f.unread {
		notes = append(notes, "init found no requirements.txt or package.json of the app, so the step Synthesize does not install its packages. Add the command that does, and the hosts it reaches to allowed-endpoints.")
	}
	switch len(f.apps) {
	case 0:
	case 1:
		notes = append(notes, "init found another CDK app, "+f.apps[0]+", and the workflow does not price it.")
	default:
		notes = append(notes, fmt.Sprintf("init found %d other CDK apps, %s, and the workflow does not price them.", len(f.apps), firstOf(f.apps)))
	}
	return append(notes, f.stackNotes()...)
}

func (f foundStack) stackNotes() []string {
	const (
		list    = " To price it too, name its stack in STACK_NAME after the first, as jobs="
		several = " " + cli.Documentation + "/infrastructure#several-stacks says more."
	)
	switch {
	case len(f.stacks) > maxPlanJobs:
		return []string{fmt.Sprintf("init found %d stacks in the app, %s, and STACK_NAME lists the first %d. Keep those you deploy.", len(f.stacks), firstOf(f.stacks), maxPlanJobs) + several}
	case len(f.stacks) > 1:
		return []string{fmt.Sprintf("init found %d stacks in the app, and STACK_NAME lists them: %s. Take out those you do not deploy.", len(f.stacks), firstOf(f.stacks)) + several}
	case len(f.others) == 1:
		return []string{"init found another template, " + f.others[0] + ", and the workflow does not price it." + list + f.others[0] + "." + several}
	case len(f.others) > 1:
		return []string{fmt.Sprintf("init found %d other templates, %s, and the workflow does not price them.", len(f.others), firstOf(f.others)) + strings.Replace(list, "price it too", "price one too", 1) + f.others[0] + "." + several}
	}
	return nil
}

// walkOwn visits each file of a repository that is its own, by its path from
// the root too: not one of a directory whose name starts with a dot, of the
// packages npm installed or of what the CDK writes.
func walkOwn(root string, visit func(file, name string, entry fs.DirEntry)) {
	// A directory that cannot be read names no file, and is no reason to stop.
	_ = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		name := entry.Name()
		if entry.IsDir() {
			if file != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == cdkOutput) {
				return fs.SkipDir
			}
			return nil
		}
		if from, err := filepath.Rel(root, file); err == nil {
			visit(file, filepath.ToSlash(from), entry)
		}
		return nil
	})
}

// maxSource is how much of a file init reads for what it says.
const maxSource = 1 << 20

// readStart reads the start of a file, and none of a link or a pipe.
func readStart(file string) ([]byte, error) {
	info, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	opened, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer opened.Close()
	return io.ReadAll(io.LimitReader(opened, maxSource))
}
