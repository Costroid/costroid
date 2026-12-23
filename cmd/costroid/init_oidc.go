package main

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

// tokenSignIn is how a step signs in to a cloud with the job's ID token, in
// place of a stored key: what its env holds, and what its script runs first.
type tokenSignIn struct {
	// variables are the repository variables that name the identity. None of
	// them is a secret.
	variables []string
	env       []string
	script    string
	// identity is how init speaks of what the variables name.
	identity string
}

// jobToken asks GitHub for the job's ID token, for the audience of a cloud. A
// request GitHub refuses, and an answer with no token, end the step.
func jobToken(audience string) string {
	return `token=$(curl --fail --silent --show-error --header "Authorization: bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" \
  "$ACTIONS_ID_TOKEN_REQUEST_URL&audience=` + audience + `" | jq --exit-status --raw-output .value)
`
}

var (
	// awsRole trades the token itself, so no file holds it and the role's
	// credential ends with the step. The Region is the one that answers, and any
	// does.
	awsRole = tokenSignIn{
		variables: []string{"AWS_ROLE_ARN"},
		identity:  "an AWS role",
		script: "# Signs this step alone in to the role, with the job's ID token.\n" +
			jobToken("sts.amazonaws.com") +
			`role=$(aws sts assume-role-with-web-identity --region "${AWS_REGION:-us-east-1}" \
  --role-arn "$AWS_ROLE_ARN" --role-session-name costroid-plan --web-identity-token "$token" \
  --query 'Credentials.[AccessKeyId,SecretAccessKey,SessionToken]' --output text)
read -r AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN <<<"$role"
export AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN
`,
	}
	// azureIdentity needs no script: Azure's provider asks GitHub itself.
	azureIdentity = tokenSignIn{
		variables: []string{"ARM_CLIENT_ID", "ARM_SUBSCRIPTION_ID", "ARM_TENANT_ID"},
		env:       []string{`ARM_USE_OIDC: "true"`},
		identity:  "an Azure identity",
	}
	// googleIdentity writes the file Google's libraries read. It tells them
	// where to ask GitHub for the token, and goes when the step ends.
	googleIdentity = tokenSignIn{
		variables: []string{"GOOGLE_WORKLOAD_IDENTITY_PROVIDER"},
		env:       []string{"GOOGLE_APPLICATION_CREDENTIALS: ${{ runner.temp }}/google.json"},
		identity:  "a workload identity provider",
		script: `# Signs this step alone in, with the job's ID token. The file says where to
# ask for it.
umask 077
trap 'rm -f "$GOOGLE_APPLICATION_CREDENTIALS"' EXIT
jq --null-input '{
  type: "external_account",
  audience: "//iam.googleapis.com/\(env.GOOGLE_WORKLOAD_IDENTITY_PROVIDER)",
  subject_token_type: "urn:ietf:params:oauth:token-type:jwt",
  token_url: "https://sts.googleapis.com/v1/token",
  credential_source: {
    url: "\(env.ACTIONS_ID_TOKEN_REQUEST_URL)&audience=https://iam.googleapis.com/\(env.GOOGLE_WORKLOAD_IDENTITY_PROVIDER)",
    headers: {Authorization: "bearer \(env.ACTIONS_ID_TOKEN_REQUEST_TOKEN)"},
    format: {type: "json", subject_token_field_name: "value"}
  }
}' >"$GOOGLE_APPLICATION_CREDENTIALS"
`,
	}
	bicepIdentity = tokenSignIn{
		variables: []string{"AZURE_CLIENT_ID", "AZURE_TENANT_ID", "AZURE_SUBSCRIPTION_ID"},
		identity:  "an Azure identity",
		script:    "# Signs this step alone in, with the job's ID token.\n" + jobToken("api://AzureADTokenExchange"),
	}
)

// tokenSignIns are those of the clouds whose sign-in planSignIns holds. Every
// other recipe signs in to AWS.
var tokenSignIns = map[string]tokenSignIn{"azurerm": azureIdentity, "google": googleIdentity}

var (
	// planPermission is the plan job's, whose steps follow it at once.
	planPermission = regexp.MustCompile(`(?m)^(    permissions:\n      contents: read\n)    steps:$`)
	// receiverHost is a host of GitHub's that each job reaches. The one that
	// answers with the ID token is another, under the same domain.
	receiverHost = regexp.MustCompile(`(?m)^( +)results-receiver\.actions\.githubusercontent\.com:443$`)
	// The first line of each recipe's step that holds the credential, after its
	// umask where it has one.
	planScript   = regexp.MustCompile(`(?m)^( +)(terraform init -input=false|terragrunt run --all |if ! pulumi preview |plans=\$RUNNER_TEMP/change-set )`)
	bicepSecrets = regexp.MustCompile(`(?m)^( +)AZURE_CLIENT_ID: .*\n +AZURE_CLIENT_SECRET: .*\n +AZURE_TENANT_ID: .*\n +AZURE_SUBSCRIPTION_ID: .*$`)
	bicepSignIn  = regexp.MustCompile(`(?m)^( +)az login --service-principal --username "\$AZURE_CLIENT_ID" --password="\$AZURE_CLIENT_SECRET" `)
	// ownSettings is what init says of the settings of a recipe that plans, up to
	// where it speaks of the credential.
	ownSettings    = regexp.MustCompile(`^.*? (?:to|with) your own(?: directory)?\.`)
	signInVariable = regexp.MustCompile(`(?m)^ +([A-Za-z0-9_]+): \$\{\{\s*vars\.([A-Z0-9_]+)\s*\}\}$`)
	// tokenHeader words a recipe's header for a sign-in that stores no key.
	tokenHeader = strings.NewReplacer(
		"the secrets of the plan step to a credential", "the variables of the plan step to an identity",
		"the two secrets of the change set step to a key", "the variable of the change set step to a role",
		"the four secrets of the what-if step", "the three variables of the what-if step",
		"the three secrets of the preview step", "the variable and the secret of the preview step",
		"Give it a cloud key", "Give it a role",
		"gets no secret", "gets no ID token",
	)
)

// envLines are the lines of the step's env block.
func (s tokenSignIn) envLines() []string {
	var lines []string
	for _, name := range s.variables {
		lines = append(lines, name+": ${{ vars."+name+" }}")
	}
	return append(lines, s.env...)
}

// at puts the script before a line of the recipe that then reads next, and
// writes both as setLines takes them.
func (s tokenSignIn) at(line *regexp.Regexp, indent, next string) recipeLine {
	text := strings.TrimSuffix(s.script, "\n")
	return recipeLine{line, strings.ReplaceAll(strings.ReplaceAll(text, "$", "$$"), "\n", "\n"+indent) + "\n" + indent + next}
}

// tokenLines turn the credential of a recipe that plans into the job's ID
// token. The lines of a Terraform recipe's settings have written the variables
// of its clouds already.
func tokenLines(name string, clouds []string) []recipeLine {
	const inScript = "          "
	lines := []recipeLine{
		{planPermission, "      id-token: write\n    steps:"},
		{receiverHost, "results-receiver.actions.githubusercontent.com:443\n            *.actions.githubusercontent.com:443"},
	}
	if name == bicepRecipe {
		return append(lines,
			recipeLine{bicepSecrets, strings.Join(bicepIdentity.envLines(), "\n"+inScript)},
			bicepIdentity.at(bicepSignIn, inScript, `az login --service-principal --username "$$AZURE_CLIENT_ID" --federated-token "$$token" `),
		)
	}
	if name != initRecipes[githubHost][noAgent] {
		clouds = []string{"aws"}
		lines = append(lines, recipeLine{planCredential, strings.ReplaceAll(strings.Join(awsRole.envLines(), "\n"+inScript), "$", "$$")})
	} else if len(clouds) == 0 {
		clouds = []string{"aws"}
	}
	for _, cloud := range clouds {
		signIn, ok := tokenSignIns[cloud]
		if !ok {
			signIn = awsRole
		}
		if signIn.script != "" {
			lines = append(lines, signIn.at(planScript, inScript, "${2}"))
		}
	}
	return lines
}

// oidcMay is what the identity may do for each recipe, and what else its
// step reads. The recipes that plan Terraform have no line here.
var oidcMay = map[string]string{
	bicepRecipe:  "can only read and ask for a what-if",
	stackRecipe:  "can make a change set and cannot execute one",
	pulumiRecipe: "can only read",
}

// googlePriceKey is what init says of the key to Google's prices, where the
// plan needs no key of the project.
const googlePriceKey = " COSTROID_GCP_API_KEY opens Google's public price list and nothing in your project: " + cli.Documentation + "/infrastructure#make-a-google-api-key shows how to make one."

// oidcNeeds is what init leaves to the person where the plan signs in with the
// job's ID token. shipped is what it says of a stored key, of which the part
// that names the settings stays. recipe is the one of GitHub that plans with
// the same tool, on both hosts.
func oidcNeeds(shipped, host, recipe, cloud string, clouds []string) string {
	if recipe == "" && len(clouds) > 1 {
		return oidcNeedsOfSeveral(shipped, host, clouds)
	}
	signIn := awsRole
	if recipe == bicepRecipe {
		signIn = bicepIdentity
	} else if of, ok := tokenSignIns[cloud]; ok {
		signIn = of
	}
	may := cmp.Or(oidcMay[recipe], "can only read")
	names, verb := joinNames(signIn.variables), "names"
	if len(signIn.variables) > 1 {
		verb = "name"
	}
	var said string
	if host == gitlabHost {
		if slices.Contains(signIn.variables, "ARM_CLIENT_ID") {
			names = "ARM_USE_OIDC to true, and " + names
		}
		said = " The job signs in with its ID token, so GitLab stores no key of your cloud. Set " + names + " as CI/CD variables, to " + signIn.identity + " that trusts this project and " + may + ". " + cli.Documentation + "/gitlab-infrastructure#trust-the-jobs-id-token has the commands."
	} else {
		said = " The plan signs in with the job's ID token, so the repository stores no key of your cloud, and Costroid's step gets no credential. " + names + " below " + verb + " " + signIn.identity + " that trusts this repository's pull requests and " + may + ". " + cli.Documentation + "/infrastructure#sign-in-with-no-stored-key has the commands that make it and set " + them(signIn.variables) + "."
	}
	switch {
	case recipe == pulumiRecipe:
		said += " PULUMI_ACCESS_TOKEN is still a secret. A preview runs the program of the branch beside it, so use a token that can only preview the stack."
	case cloud == "google":
		said += googlePriceKey
	}
	return ownSettings.FindString(shipped) + said
}

// oidcNeedsOfSeveral is oidcNeeds for a plan that signs in to several clouds.
func oidcNeedsOfSeveral(shipped, host string, clouds []string) string {
	var variables []string
	for _, cloud := range clouds {
		signIn, ok := tokenSignIns[cloud]
		if !ok {
			signIn = awsRole
		}
		variables = append(variables, signIn.variables...)
	}
	said := " The Terraform names " + cloudNames(clouds) + "."
	if host == gitlabHost {
		if slices.Contains(clouds, "azurerm") {
			variables = append(variables, "ARM_USE_OIDC")
		}
		said += " The job signs in to each with its ID token, so GitLab stores no key of your clouds. Set " + joinNames(variables) + " as CI/CD variables. " + cli.Documentation + "/gitlab-infrastructure#trust-the-jobs-id-token says what each names, and has the commands."
	} else {
		said += " The plan signs in to each with the job's ID token, so the repository stores no key of your clouds, and Costroid's step gets no credential. " + joinNames(variables) + " below name identities that trust this repository's pull requests and can only read. " + cli.Documentation + "/infrastructure#sign-in-with-no-stored-key has the commands that make them and set the variables."
	}
	if slices.Contains(clouds, "google") {
		said += googlePriceKey
	}
	return ownSettings.FindString(shipped) + said
}

// cloudNames names clouds as a sentence does.
func cloudNames(clouds []string) string {
	names := map[string]string{"aws": "AWS", "azurerm": "Azure", "google": "Google Cloud"}
	var said []string
	for _, cloud := range clouds {
		said = append(said, names[cloud])
	}
	return joinNames(said)
}

// plannedWith is the recipe of GitHub that prices what a template prices as
// plan, or empty for Terraform.
func plannedWith(plan string) string {
	for recipe, of := range templatePlans {
		if of == plan {
			return recipe
		}
	}
	return ""
}

// them names what a command sets, one variable or several.
func them(names []string) string {
	if len(names) == 1 {
		return "the variable"
	}
	return "the variables"
}

// signInVariables lists the repository variables that a step reads under their
// own names: the identity a workflow signs in to a cloud with, and the values
// its plan asks for.
func signInVariables(workflow []byte) []string {
	var names []string
	for _, match := range signInVariable.FindAllSubmatch(workflow, -1) {
		if name := string(match[2]); strings.EqualFold(string(match[1]), name) && !strings.HasPrefix(name, "COSTROID_") && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// checkOIDC refuses --auth oidc where init writes no plan of its own that could
// sign in with it.
func (f initFlags) checkOIDC() error {
	switch {
	case f.auth != oidcAuth:
		return nil
	case f.host == azureHost:
		return errors.New("--auth oidc is for GitHub and GitLab: on Azure DevOps a service connection signs the plan in and stores no key there, and " + cli.Documentation + "/azure-devops#sign-in-to-your-cloud shows how to make one")
	case f.agent != noAgent:
		return errors.New("--auth oidc signs a plan in to your cloud, and only --agent none writes a workflow that plans: pass --agent none")
	}
	return nil
}
