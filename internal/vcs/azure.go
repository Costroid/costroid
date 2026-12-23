package vcs

import (
	"net/url"
	"regexp"
	"strings"
)

// AzureRepository is a Git repository on Azure DevOps.
type AzureRepository struct {
	// Collection is the address of the organization, or of the collection on
	// an Azure DevOps Server, with no slash at its end.
	Collection string
	Project    string
	Name       string
}

// azureHost serves every organization of Azure DevOps Services under its
// name. An organization's older address, on visualstudio.com, still works.
const (
	azureHost    = "dev.azure.com"
	azureOldHost = ".visualstudio.com"
	// defaultCollection may stand in an older address and names nothing.
	defaultCollection = "DefaultCollection"
)

// azureSSH reads an SSH remote, git@ssh.dev.azure.com:v3/org/project/repo or
// org@vs-ssh.visualstudio.com:v3/org/project/repo.
var azureSSH = regexp.MustCompile(`^(?:ssh://)?[^@/\s]+@(?:ssh\.dev\.azure\.com|vs-ssh\.visualstudio\.com)[:/]v3/([^/]+)/([^/]+)/([^/]+?)/?$`)

// ParseAzure reads the address of a repository on Azure DevOps, as a clone or
// a pipeline states it. Both forms of an organization's address give the same
// repository. On another host, an address is one of an Azure DevOps Server
// when it holds /_git/. A name in the address stays percent-encoded.
func ParseAzure(address string) (AzureRepository, bool) {
	if match := azureSSH.FindStringSubmatch(address); match != nil {
		return AzureRepository{Collection: "https://" + azureHost + "/" + match[1], Project: match[2], Name: match[3]}, true
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.Scheme != "https" && parsed.Scheme != "http" {
		return AzureRepository{}, false
	}
	before, name, found := strings.Cut(strings.TrimRight(parsed.EscapedPath(), "/"), "/_git/")
	if !found || name == "" || strings.Contains(name, "/") {
		return AzureRepository{}, false
	}
	path := strings.FieldsFunc(before, func(r rune) bool { return r == '/' })
	host := strings.ToLower(parsed.Host)
	collection := parsed.Scheme + "://" + host
	switch organization, old := strings.CutSuffix(host, azureOldHost); {
	case host == azureHost:
		if len(path) == 0 {
			return AzureRepository{}, false
		}
		collection, path = collection+"/"+path[0], path[1:]
	case old:
		collection = "https://" + azureHost + "/" + organization
		if len(path) > 0 && strings.EqualFold(path[0], defaultCollection) {
			path = path[1:]
		}
	default:
		// A server's address holds the collection, below a folder of its
		// own on some, and always the project: without one it is not known
		// which of the two the last name is.
		if len(path) < 2 {
			return AzureRepository{}, false
		}
		collection, path = collection+"/"+strings.Join(path[:len(path)-1], "/"), path[len(path)-1:]
	}
	switch len(path) {
	case 0:
		// The repository named after its project leaves the project out.
		return AzureRepository{Collection: collection, Project: name, Name: name}, true
	case 1:
		return AzureRepository{Collection: collection, Project: path[0], Name: name}, true
	}
	return AzureRepository{}, false
}

// URL is the repository's address, the same for every form ParseAzure reads.
func (r AzureRepository) URL() string {
	return r.Collection + "/" + r.Project + "/_git/" + r.Name
}
