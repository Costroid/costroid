package main

import (
	"cmp"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"go.yaml.in/yaml/v3"
)

// heldIdentity is the sign-in to a cloud that a workflow of the repository
// plans pull requests with, and that stores no key.
type heldIdentity struct {
	workflow, cloud string
	// values are what the recipe's variables take, by name: a literal, or the
	// secret or variable of the repository that the workflow reads. It is empty
	// where the workflow does not say which one identity the job's ID token
	// opens.
	values map[string]string
}

// signInAction is a cloud's own action, and what its inputs name, or the
// variables that have its Terraform provider do the same.
type signInAction struct {
	uses *regexp.Regexp
	// inputs are the action's, by the variable of the recipe that holds the
	// same. optional need not be there.
	inputs   map[string]string
	optional string
	// stored is the input that holds a key, which opens the cloud in place of
	// the job's token.
	stored string
	// asks is the variable that has the cloud's Terraform provider sign in with
	// the job's token by itself, with no action, and keys are those that hold a
	// key, which the provider takes first. The provider's block states each of
	// these, and of the recipe's variables, under the name after ARM_, and what
	// it states goes over the variable.
	asks string
	keys []string
	// noun and kind are how init speaks of the identity, and trust of what
	// decides which workflow may use it.
	noun, kind, trust string
}

// googleAccount is the service account that a Google identity acts as.
const googleAccount = "GOOGLE_SERVICE_ACCOUNT"

var signInActions = map[string]signInAction{
	"aws": {
		uses:   regexp.MustCompile(`^aws-actions/configure-aws-credentials@`),
		inputs: map[string]string{"AWS_ROLE_ARN": "role-to-assume"},
		stored: "aws-access-key-id",
		noun:   "an AWS role", kind: "role", trust: "The role's trust policy",
	},
	"azurerm": {
		uses:   regexp.MustCompile(`(?i)^azure/login@`),
		inputs: map[string]string{"ARM_CLIENT_ID": "client-id", "ARM_TENANT_ID": "tenant-id", "ARM_SUBSCRIPTION_ID": "subscription-id"},
		stored: "creds",
		asks:   "ARM_USE_OIDC",
		keys:   []string{"ARM_CLIENT_CERTIFICATE", "ARM_CLIENT_CERTIFICATE_PATH", "ARM_CLIENT_SECRET", "ARM_CLIENT_SECRET_FILE_PATH"},
		noun:   "an Azure identity", kind: "identity", trust: "The identity's federated credential",
	},
	"google": {
		uses:     regexp.MustCompile(`^google-github-actions/auth@`),
		inputs:   map[string]string{"GOOGLE_WORKLOAD_IDENTITY_PROVIDER": "workload_identity_provider", googleAccount: "service_account"},
		optional: googleAccount,
		stored:   "credentials_json",
		noun:     "a Google Cloud identity", kind: "identity", trust: "The workload identity provider's condition",
	},
}

// identityValues are the forms a variable of the recipe takes, so that nothing
// a shell or a workflow would read goes into a command or a file.
var identityValues = map[string]*regexp.Regexp{
	"AWS_ROLE_ARN":                      regexp.MustCompile(`^arn:aws:iam::[0-9]{12}:role/[A-Za-z0-9+=,.@_/-]+$`),
	"ARM_CLIENT_ID":                     azureID,
	"ARM_TENANT_ID":                     azureID,
	"ARM_SUBSCRIPTION_ID":               azureID,
	"GOOGLE_WORKLOAD_IDENTITY_PROVIDER": regexp.MustCompile(`^projects/[0-9]+/locations/global/workloadIdentityPools/[a-z0-9-]+/providers/[a-z0-9-]+$`),
	googleAccount:                       regexp.MustCompile(`^[a-z0-9-]+@[a-z0-9.-]+\.gserviceaccount\.com$`),
}

var (
	azureID    = regexp.MustCompile(`^[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	makesAPlan = regexp.MustCompile(`(?i)\bplan\b`)
	appliesOne = regexp.MustCompile(`(?i)\bapply\b`)
	// ofRepository is a value the workflow reads from the repository.
	ofRepository = regexp.MustCompile(`^\$\{\{\s*(secrets|vars)\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}$`)
)

// identityHeld finds the identity that the workflows of the repository plan
// with in a cloud. Where they name several, or one the file does not spell
// out, it names the first workflow and no value. block is what the block of the
// cloud's Terraform provider states, where that signs in by itself.
func identityHeld(root, cloud string, block map[string]string) heldIdentity {
	action, known := signInActions[cloud]
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(defaultWorkflows)))
	if !known || err != nil {
		return heldIdentity{}
	}
	var held heldIdentity
	for _, entry := range entries {
		if name := entry.Name(); !entry.Type().IsRegular() || path.Ext(name) != ".yml" && path.Ext(name) != ".yaml" {
			continue
		}
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(defaultWorkflows), entry.Name()))
		if err != nil || !startsOnPush(source) {
			continue
		}
		for _, values := range action.identitiesIn(source, block) {
			switch {
			case held.workflow == "":
				held = heldIdentity{path.Join(defaultWorkflows, entry.Name()), cloud, values}
			case !maps.Equal(held.values, values):
				held.values = nil
			}
		}
	}
	return held
}

// identitiesIn lists the identities that the jobs of a workflow plan with,
// each nil where the file does not spell it out. A job of an environment signs
// in as that environment, so its identity need not trust another job. A job that
// applies, as terraform apply plan.bin does, counts only where no other plans.
func (a signInAction) identitiesIn(source []byte, block map[string]string) []map[string]string {
	var workflow struct {
		Env  yaml.Node `yaml:"env"`
		Jobs map[string]struct {
			Env         yaml.Node `yaml:"env"`
			Environment yaml.Node `yaml:"environment"`
			Steps       []struct {
				Uses string    `yaml:"uses"`
				Run  string    `yaml:"run"`
				With yaml.Node `yaml:"with"`
				Env  yaml.Node `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if yaml.Unmarshal(source, &workflow) != nil {
		return nil
	}
	var planned, applied []map[string]string
	alone := false
	for _, job := range workflow.Jobs {
		// What the provider signs in with by itself goes before the action, and
		// that of a step that only plans before that of one that applies.
		var byAction, byPlan, byApply []map[string]string
		plans, applies := false, false
		for _, step := range job.Steps {
			plan := makesAPlan.MatchString(step.Run) || makesAPlan.MatchString(step.Uses)
			apply := appliesOne.MatchString(step.Run) || appliesOne.MatchString(step.Uses)
			plans, applies = plans || plan, applies || apply
			if a.uses.MatchString(step.Uses) {
				if values, signsIn := a.read(textsOf(&step.With)); signsIn {
					byAction = append(byAction, values)
				}
			}
			if !plan {
				continue
			}
			if values, signsIn := a.readEnv(textsOf(&workflow.Env, &job.Env, &step.Env), block); signsIn && apply {
				byApply = append(byApply, values)
			} else if signsIn {
				byPlan = append(byPlan, values)
			}
		}
		opened := byAction
		if len(byPlan) > 0 {
			opened = byPlan
		} else if len(byApply) > 0 {
			opened = byApply
		}
		if !job.Environment.IsZero() {
			clear(opened)
		}
		switch {
		case plans && applies:
			applied = append(applied, opened...)
		case plans:
			alone, planned = true, append(planned, opened...)
		}
	}
	if alone {
		return planned
	}
	return applied
}

// textsOf reads the keys of mappings that hold a text, the later ones over the
// earlier, as a step's env goes over its job's. One that is empty is not there.
func textsOf(nodes ...*yaml.Node) map[string]string {
	texts := map[string]string{}
	for _, node := range nodes {
		var stated map[string]string
		if node.Decode(&stated) == nil {
			maps.Copy(texts, stated)
		}
	}
	maps.DeleteFunc(texts, func(_, text string) bool { return strings.TrimSpace(text) == "" })
	return texts
}

// read takes the identity from the inputs of the action. It reports false
// where a stored key signs in, or nothing does.
func (a signInAction) read(with map[string]string) (values map[string]string, signsIn bool) {
	if with[a.stored] != "" {
		return nil, false
	}
	return a.identity(func(variable string) string { return with[a.inputs[variable]] })
}

// readEnv takes the identity from the variables of a step that has the provider
// sign in by itself, and from the provider's block where they lack one. It
// reports false like read, and where neither names a client, with which the
// provider goes on to the sign-in of the command line.
func (a signInAction) readEnv(env, block map[string]string) (values map[string]string, signsIn bool) {
	if a.asks == "" {
		return nil, false
	}
	argument := func(variable string) string { return block[strings.ToLower(strings.TrimPrefix(variable, "ARM_"))] }
	// stated is what the block states for a variable. It is empty for one of
	// Terraform that the workflow does not give, which may have no value.
	stated := func(variable string) string {
		text := argument(variable)
		if name, ok := strings.CutPrefix(text, "${var."); ok {
			return env["TF_VAR_"+strings.TrimSuffix(name, "}")]
		}
		return text
	}
	on, err := strconv.ParseBool(stated(a.asks))
	if err != nil {
		on, err = strconv.ParseBool(env[a.asks])
	}
	if err != nil || !on || slices.ContainsFunc(a.keys, func(key string) bool { return cmp.Or(stated(key), env[key]) != "" }) {
		return nil, false
	}
	// The env goes first: the new workflow gives what the team's gives, and the
	// block goes over both.
	of := func(variable string) string { return cmp.Or(env[variable], stated(variable), argument(variable)) }
	if of("ARM_CLIENT_ID") == "" {
		return nil, false
	}
	return a.identity(of)
}

// statedByAll joins what the provider's block of one more directory states to
// what those before it state. One that they do not all state alike is ${}.
func statedByAll(before, block map[string]string) map[string]string {
	if before == nil {
		return block
	}
	if block == nil {
		return before
	}
	joined := maps.Clone(before)
	for name, text := range block {
		if joined[name] != text {
			joined[name] = "${}"
		}
	}
	for name := range before {
		if block[name] == "" {
			joined[name] = "${}"
		}
	}
	return joined
}

// identity is what of tells of each variable of the recipe, or nil where one is
// missing or is not spelled out. It reports false where there is none at all.
func (a signInAction) identity(of func(variable string) string) (values map[string]string, signsIn bool) {
	values, spelled := map[string]string{}, true
	for variable := range a.inputs {
		text := strings.TrimSpace(of(variable))
		if text == "" {
			spelled = spelled && variable == a.optional
			continue
		}
		signsIn = true
		spelled = spelled && (identityValues[variable].MatchString(text) || ofRepository.MatchString(text))
		values[variable] = text
	}
	if !spelled {
		values = nil
	}
	return values, signsIn
}

func (h heldIdentity) known() bool { return len(h.values) > 0 }

// into writes the identity into the recipe that signs in with the job's ID
// token: what the team's workflow reads from the repository is read here too.
func (h heldIdentity) into(recipe []byte) []byte {
	text := string(recipe)
	if account := h.values[googleAccount]; account != "" {
		text = signInAsAccount.Replace(text)
	}
	for variable, value := range h.values {
		if ofRepository.MatchString(value) {
			text = strings.ReplaceAll(text, variable+": ${{ vars."+variable+" }}", variable+": "+value)
		}
	}
	return []byte(text)
}

// signInAsAccount has the plan's step act as a service account, as the file
// that gcloud writes for one does.
var signInAsAccount = strings.NewReplacer(
	"GOOGLE_WORKLOAD_IDENTITY_PROVIDER: ${{ vars.GOOGLE_WORKLOAD_IDENTITY_PROVIDER }}\n",
	"GOOGLE_WORKLOAD_IDENTITY_PROVIDER: ${{ vars.GOOGLE_WORKLOAD_IDENTITY_PROVIDER }}\n          "+googleAccount+": ${{ vars."+googleAccount+" }}\n",
	`  token_url: "https://sts.googleapis.com/v1/token",`+"\n",
	`  token_url: "https://sts.googleapis.com/v1/token",`+"\n          "+
		`  service_account_impersonation_url: "https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/\(env.`+googleAccount+`):generateAccessToken",`+"\n",
)

// reads reports whether the repository holds what name names already, since the
// team's own workflow reads it.
func (h heldIdentity) reads(name string) bool {
	for _, value := range h.values {
		if of := ofRepository.FindStringSubmatch(value); of != nil && of[2] == name {
			return true
		}
	}
	return false
}

// needs is what init says of a plan that signs in with the identity, in place
// of how to make one. It keeps what shipped says of the settings.
func (h heldIdentity) needs(shipped string) string {
	action, told := signInActions[h.cloud], 0
	for _, value := range h.values {
		if !ofRepository.MatchString(value) {
			told++
		}
	}
	named := " It reads the " + action.kind + " from where that workflow does, so there is no " + action.kind + " to set."
	switch {
	case told == 1:
		named = " The command below names it."
	case told > 1:
		named = " The commands below name it."
	}
	said := ownSettings.FindString(shipped) + " " + h.workflow + " plans with " + action.noun + " and stores no key, so this workflow signs in with the same " + action.kind + "." + named +
		" " + action.trust + " must accept this workflow too. One that accepts the repository's pull requests does. One that names a workflow or a branch refuses it, and the plan then fails to sign in. Add this workflow there, or go back to a stored key: costroid init github --agent none --auth " + apiKeyAuth + " --force." +
		" Only the plan step gets the credential: Costroid's step does not. The plan reads and changes nothing, so " + action.noun + " that can only read is enough, and " + cli.Documentation + "/infrastructure#sign-in-with-no-stored-key has the commands that make one."
	if h.cloud == "google" {
		said += googlePriceKey
	}
	return said
}

// note says that a workflow signs in with no stored key, where init cannot say
// with which identity.
func (h heldIdentity) note() string {
	action, signIn := signInActions[h.cloud], awsRole
	if of, ok := tokenSignIns[h.cloud]; ok {
		signIn = of
	}
	verb := " then names the "
	if len(signIn.variables) > 1 {
		verb = " then name the "
	}
	return h.workflow + " plans with " + action.noun + " and stores no key. With --auth oidc, init writes such a sign-in here too, and " + joinNames(signIn.variables) + verb + action.kind + "."
}

// commands set what the identity's variables take, by the names in order.
func (h heldIdentity) commands() []string {
	var commands []string
	for _, name := range slices.Sorted(maps.Keys(h.values)) {
		if value := h.values[name]; !ofRepository.MatchString(value) {
			commands = append(commands, "gh variable set "+name+` --body "`+value+`"`)
		}
	}
	return commands
}
