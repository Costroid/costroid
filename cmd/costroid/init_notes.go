package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

// planNeeds is what init says of the recipe that plans on GitHub, for the
// clouds the Terraform names.
func (s terraformSettings) planNeeds() string {
	if len(s.clouds) < 2 {
		return cmp.Or(planSignIns[s.cloud].planNeeds, planRecipeNeeds)
	}
	needs := "The plan step runs terraform in infra/. Set TF_DIRECTORY in the workflow to your own directory. The Terraform names " + cloudNames(s.clouds) + ", so the secrets below hold an identity of each that can only read, and only the plan step gets them: Costroid's step does not."
	if slices.Contains(s.clouds, "google") {
		needs += googlePriceKey
	}
	return needs + " With --auth oidc, init writes a sign-in that stores no key of your clouds."
}

// gitlabNeeds is the same for the template of GitLab, or empty for AWS alone.
func (s terraformSettings) gitlabNeeds() string {
	if len(s.clouds) < 2 {
		return planSignIns[s.cloud].gitlabNeeds
	}
	var names []string
	for _, cloud := range s.clouds {
		if cloud == "aws" {
			names = append(names, "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY")
		}
		names = append(names, planSignIns[cloud].secrets...)
	}
	needs := "The job costroid:terraform runs terraform in infra/. Set TF_DIRECTORY in the template to your own directory. The Terraform names " + cloudNames(s.clouds) + ", so set " + joinNames(names) + " as CI/CD variables, to an identity of each that can only read."
	if slices.Contains(s.clouds, "google") {
		needs += " Set COSTROID_GCP_API_KEY too: it opens Google's public price list and nothing in your project."
	}
	return needs + " " + cli.Documentation + "/gitlab-infrastructure#sign-in-to-your-cloud has a sign-in with no stored key."
}

// notes are what init says of the directories it left out and of the state it
// cannot find, each a paragraph.
func (f foundTerraform) notes() []string {
	var notes []string
	if f.unpriced && len(f.directories) > 0 {
		notes = append(notes, "Costroid prices AWS, Azure and Google Cloud, and this Terraform names none of them. The comment will list its resources without a price.")
	} else if len(f.aside) > 0 {
		notes = append(notes, "init left out "+countedDirectories(f.aside)+": "+itOrThey(len(f.aside), "it holds", "they hold")+" no resource of AWS, Azure or Google Cloud that a plan could show, or "+itOrThey(len(f.aside), "is a module", "are modules")+" for others to call.")
	}
	planned, left := f.jobs()
	// Directories that lack the same are named together, each with what any of
	// its environments lacks.
	var all, lacks []string
	missing, of := map[string][]string{}, map[string][]string{}
	for _, job := range slices.Concat(planned, left) {
		if !slices.Contains(all, job.directory) {
			all = append(all, job.directory)
		}
		for _, one := range f.lacks(job) {
			if !slices.Contains(missing[job.directory], one) {
				missing[job.directory] = append(missing[job.directory], one)
			}
		}
	}
	for _, directory := range all {
		lack := strings.Join(missing[directory], ", and ")
		if lack == "" || f.environments == nil {
			continue
		}
		if !slices.Contains(lacks, lack) {
			lacks = append(lacks, lack)
		}
		of[lack] = append(of[lack], directory)
	}
	if len(lacks) > 0 {
		said := "init cannot know all that these plans need, so they fail until you write it: "
		if slices.ContainsFunc(planned, func(j planJob) bool { return len(f.lacks(j)) == 0 }) {
			said = "The workflow leaves out the plans that would fail as they stand: "
		}
		for i, lack := range lacks {
			directories := of[lack]
			named := listedDirectories(directories[:min(len(directories), namedDirectories)])
			if more := len(directories) - namedDirectories; more > 0 {
				named = strings.Replace(named, " and ", ", ", 1) + fmt.Sprintf(" and %d more", more)
			}
			if i > 0 {
				said += " "
			}
			said += named + " " + itOrThey(len(directories), "needs", "need") + " " + lack + "."
		}
		notes = append(notes, said+" "+cli.Documentation+"/infrastructure#what-a-plan-needs-beside-its-files says where to write each.")
	}
	return notes
}

// notes are what init says of the values and the services the plan needs.
func (s terraformSettings) notes(host string) []string {
	var notes []string
	var given, not []string
	if host == azureHost && len(s.asks) > 0 {
		arguments := make([]string, len(s.asks))
		for i, v := range s.asks {
			arguments[i] = "-var " + v.Name + "=VALUE"
		}
		notes = append(notes, "The plan asks for "+values(len(s.asks))+" that no file gives. "+s.argumentsOnAzure("TF_CLI_ARGS_PLAN", strings.Join(arguments, " "), func(e planEnvironment) []string { return e.plan })+", with your own in place of VALUE. The value of a password, an image or a release changes no price, so any will do. Write no secret there.")
	}
	for _, v := range s.asks {
		if host == azureHost {
			continue
		}
		if host == gitlabHost || giveable(v) {
			given = append(given, "TF_VAR_"+v.Name)
		} else {
			not = append(not, v.Name)
		}
	}
	switch {
	case len(given) == 0:
	case host == gitlabHost:
		notes = append(notes, "The plan asks for values that no file gives. Set "+joinNames(given)+" as CI/CD variables too. A list or a map is written as Terraform writes it.")
	default:
		notes = append(notes, "The plan asks for "+values(len(given))+" that no file gives, so the commands below set "+itOrThey(len(given), "it", "them")+". A list or a map is written as Terraform writes it. The value of an image or a release changes no price, so any will do.")
	}
	if len(s.local) > 0 && len(s.asks) > 0 {
		for i, note := range notes {
			notes[i] = strings.Replace(note, "no file gives", "no file in Git gives", 1)
		}
		notes = append(notes, "Git ignores "+firstOf(s.local)+", so the job does not have the values "+itOrThey(len(s.local), "it gives", "they give")+" on this machine.")
	}
	if len(not) > 0 {
		notes = append(notes, "GitHub takes no variable named "+joinNames(not)+". Give "+itOrThey(len(not), "it", "each")+" to the plan with -var.")
	}
	if len(s.reads) > 0 {
		said := "The files of Terragrunt read " + firstOf(s.reads) + " from the environment, "
		if host == gitlabHost {
			said += "so set " + itOrThey(len(s.reads), "it", "them") + " as CI/CD variables too."
		} else if host == azureHost {
			said += "so set " + itOrThey(len(s.reads), "it", "them") + " under variables in the file. Azure Pipelines passes a name on in capitals."
		} else {
			said += "so the commands below set " + itOrThey(len(s.reads), "it", "them") + "."
		}
		notes = append(notes, said)
	}
	if s.terragrunt && len(s.services.unknown) > 0 && host == githubHost {
		notes = append(notes, "The modules also use "+firstOf(s.services.unknown)+". Add the host of "+itOrThey(len(s.services.unknown), "that service", "each service")+" to allowed-endpoints in the workflow, and its credential to the env of the plan step. "+cli.Documentation+"/infrastructure#what-a-plan-needs-beside-its-files shows both.")
	}
	if host == gitlabHost && slices.Contains(s.missing, "address") {
		notes = append(notes, "The Terraform keeps its state over HTTP, and no file gives the address. For a state in GitLab, "+cli.Documentation+"/gitlab-infrastructure#state-that-gitlab-keeps has the variables.")
	} else if len(s.missing) > 0 {
		said := "The Terraform leaves " + joinNames(s.missing) + " of its state to the command, and no file gives " + itOrThey(len(s.missing), "it", "them") + "."
		if host == gitlabHost {
			said += " Set TF_CLI_ARGS_init as a CI/CD variable to " + stateArguments(s.missing) + ", with your own in place of the capitals."
		} else if host == azureHost {
			said += " " + s.argumentsOnAzure("TF_CLI_ARGS_INIT", stateArguments(s.missing), func(e planEnvironment) []string { return e.init }) + ", with your own in place of the capitals."
		} else {
			said += " Write your own in place of the capitals in the last command that sets a variable below."
		}
		notes = append(notes, said)
	}
	if s.role.workflow != "" && s.role.arn == "" {
		notes = append(notes, s.role.note())
	}
	if s.region {
		said := "AWS's provider states no Region, so AWS_REGION names the one to plan in."
		if host == gitlabHost {
			said = "AWS's provider states no Region, so set AWS_REGION as a CI/CD variable to the one to plan in."
		} else if host == azureHost {
			said = "AWS's provider states no Region, so set AWS_REGION in the file to the one to plan in."
		}
		notes = append(notes, said)
	}
	var names []string
	for _, job := range s.jobs {
		if job.name != "" && !slices.Contains(names, job.name) {
			names = append(names, job.name)
		}
	}
	if len(names) > 1 {
		notes = append(notes, "One credential plans every environment. Where they are in accounts it cannot read, take their entries out of the "+map[bool]string{false: "matrix", true: "list"}[s.listed()]+".")
	}
	return notes
}

// argumentsOnAzure says where the file for Azure Pipelines takes arguments of
// Terraform's in the variable name. An entry of the matrix that has its own
// takes none from the variables above it.
func (s terraformSettings) argumentsOnAzure(name, arguments string, own func(planEnvironment) []string) string {
	switch {
	case slices.ContainsFunc(s.jobs, func(j planJob) bool { return len(own(j.planEnvironment)) > 0 }):
		return "In each entry of the matrix, add " + arguments + " to " + name
	case len(own(s.alone)) > 0:
		return "Add " + arguments + " to " + name + " in the file"
	}
	return "Set " + name + " under variables in the file to " + arguments
}

func values(count int) string {
	if count == 1 {
		return "a value"
	}
	return fmt.Sprintf("%d values", count)
}

func itOrThey(count int, one, several string) string {
	if count == 1 {
		return one
	}
	return several
}

// firstOf names the first of a list and counts the rest.
func firstOf(names []string) string {
	if more := len(names) - maxPlanJobs; more > 0 {
		return strings.Join(names[:maxPlanJobs], ", ") + fmt.Sprintf(" and %d more", more)
	}
	return joinNames(names)
}

func countedDirectories(directories []string) string {
	names := make([]string, len(directories))
	for i, directory := range directories {
		names[i] = listedDirectories([]string{directory})
	}
	return firstOf(names)
}

// stateArguments are the arguments of init that give the settings, with a word
// in capitals for each value.
func stateArguments(settings []string) string {
	var arguments []string
	for _, name := range settings {
		arguments = append(arguments, "-backend-config="+name+"="+strings.ToUpper(name))
	}
	return strings.Join(arguments, " ")
}
