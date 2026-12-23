package vcs

import (
	"strings"
	"testing"
)

// TestParsePullReadsThePageOfEachHost reads the address a browser shows for a
// pull request on each product, and refuses every address that carries more
// than the page.
func TestParsePullReadsThePageOfEachHost(t *testing.T) {
	widgets := AzureRepository{Collection: "https://dev.azure.com/fabrikam", Project: "shop", Name: "widgets"}
	for address, want := range map[string]Pull{
		"https://github.com/example/widgets/pull/7":                                      {GitHub, "https://github.com", "example/widgets", AzureRepository{}, 7},
		"https://github.com/example/widgets/pull/7/":                                     {GitHub, "https://github.com", "example/widgets", AzureRepository{}, 7},
		"https://GitHub.example.com:8443/example/widgets/pull/7":                         {GitHub, "https://github.example.com:8443", "example/widgets", AzureRepository{}, 7},
		"https://gitlab.com/example/tools/widgets/-/merge_requests/12":                   {GitLab, "https://gitlab.com", "example/tools/widgets", AzureRepository{}, 12},
		"https://dev.azure.com/fabrikam/shop/_git/widgets/pullrequest/22":                {AzureRepos, "https://dev.azure.com", "", widgets, 22},
		"https://dev.azure.com/fabrikam/shop/_git/widgets/pullrequest/22?_a=files":       {AzureRepos, "https://dev.azure.com", "", widgets, 22},
		"https://fabrikam.visualstudio.com/shop/_git/widgets/pullrequest/22":             {AzureRepos, "https://fabrikam.visualstudio.com", "", widgets, 22},
		"https://devops.example.com/tfs/DefaultCollection/shop/_git/a%20b/pullrequest/3": {AzureRepos, "https://devops.example.com", "", AzureRepository{"https://devops.example.com/tfs/DefaultCollection", "shop", "a%20b"}, 3},
		"http://127.0.0.1:8080/example/widgets/pull/7":                                   {GitHub, "http://127.0.0.1:8080", "example/widgets", AzureRepository{}, 7},
	} {
		if got, err := ParsePull(address); err != nil || got != want {
			t.Errorf("ParsePull(%q) = %+v, %v, want %+v", address, got, err, want)
		}
	}
	for address, want := range map[string]string{
		"":                                      "not the address of a page",
		"example/widgets#7":                     "not the address of a page",
		"git@github.com:example/widgets/pull/7": "not the address of a page",
		"https://someone:hunter2@github.com/example/widgets/pull/7":                    "a name or a password",
		"https://hunter2@github.com/example/widgets/pull/7":                            "a name or a password",
		"http://github.com/example/widgets/pull/7":                                     "not https",
		"http://localhost/example/widgets/pull/7":                                      "not https",
		"ftp://github.com/example/widgets/pull/7":                                      "not https",
		"https://github.com/example/widgets/pull/7#issuecomment-1":                     "a #",
		"https://github.com/example/widgets/pull/7?token=hunter2":                      "a query",
		"https://github.com/example/widgets/pull/7?":                                   "a query",
		"https://gitlab.com/example/widgets/-/merge_requests/7?a=1":                    "a query",
		"https://dev.azure.com/fabrikam/shop/_git/widgets/pullrequest/22?_a=files&x=1": "a query",
		"https://github.com/example/widgets/pull/0":                                    "its path",
		"https://github.com/example/widgets/pull/7/files":                              "its path",
		"https://github.com/example/widgets/issues/7":                                  "its path",
		"https://github.com/example/%2e%2e/pull/7":                                     "its path",
		"https://bitbucket.org/example/widgets/pull-requests/7":                        "its path",
		"https://github.com/../widgets/pull/7":                                         "no repository",
		"https://dev.azure.com/_git/widgets/pullrequest/22":                            "no organization",
	} {
		pull, err := ParsePull(address)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParsePull(%q) = %+v, %v, want an error with %q", address, pull, err, want)
			continue
		}
		if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("the error of %q repeats what it holds: %v", address, err)
		}
	}
}
