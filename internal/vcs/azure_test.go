package vcs

import "testing"

// TestParseAzureReadsEveryAddressOfARepository reads the forms Microsoft's
// documentation gives, one repository in each: what a clone states, what a
// pipeline's variables state, the older host, SSH and a server.
func TestParseAzureReadsEveryAddressOfARepository(t *testing.T) {
	const widgets = "https://dev.azure.com/fabrikam/shop/_git/widgets"
	for address, want := range map[string]string{
		"https://dev.azure.com/fabrikam/shop/_git/widgets":                        widgets,
		"https://fabrikam@dev.azure.com/fabrikam/shop/_git/widgets":               widgets,
		"https://dev.azure.com/fabrikam/shop/_git/widgets/":                       widgets,
		"https://fabrikam.visualstudio.com/shop/_git/widgets":                     widgets,
		"https://fabrikam.visualstudio.com/DefaultCollection/shop/_git/widgets":   widgets,
		"git@ssh.dev.azure.com:v3/fabrikam/shop/widgets":                          widgets,
		"fabrikam@vs-ssh.visualstudio.com:v3/fabrikam/shop/widgets":               widgets,
		"ssh://git@ssh.dev.azure.com/v3/fabrikam/shop/widgets":                    widgets,
		"https://dev.azure.com/fabrikam/_git/widgets":                             "https://dev.azure.com/fabrikam/widgets/_git/widgets",
		"https://fabrikam.visualstudio.com/_git/widgets":                          "https://dev.azure.com/fabrikam/widgets/_git/widgets",
		"https://dev.azure.com/fabrikam/My%20Shop/_git/My%20Widgets":              "https://dev.azure.com/fabrikam/My%20Shop/_git/My%20Widgets",
		"https://dev.azure.com/fabrikam/my_git/_git/widgets":                      "https://dev.azure.com/fabrikam/my_git/_git/widgets",
		"https://devops.example.com/DefaultCollection/shop/_git/widgets":          "https://devops.example.com/DefaultCollection/shop/_git/widgets",
		"https://devops.example.com:8443/tfs/DefaultCollection/shop/_git/widgets": "https://devops.example.com:8443/tfs/DefaultCollection/shop/_git/widgets",

		"https://github.com/example/widgets":                     "",
		"https://dev.azure.com/_git/widgets":                     "",
		"https://dev.azure.com/fabrikam/a/b/_git/widgets":        "",
		"https://dev.azure.com/fabrikam/shop/_git/widgets/pulls": "",
		"https://dev.azure.com/fabrikam/shop/_git/":              "",
		"https://devops.example.com/shop/_git/widgets":           "",
		"git@ssh.example.com:v3/fabrikam/shop/widgets":           "",
		"file:///srv/shop/_git/widgets":                          "",
		"":                                                       "",
	} {
		got, read := ParseAzure(address)
		if read != (want != "") || read && got.URL() != want {
			t.Errorf("ParseAzure(%q) = %+v, %t, want %q", address, got, read, want)
		}
	}
}
