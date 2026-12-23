package vcs

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Product is the product that serves a pull request's page.
type Product int

// The products whose pull requests a report can write on.
const (
	GitHub Product = iota + 1
	GitLab
	AzureRepos
)

// Pull is a pull request as the address of its page names it.
type Pull struct {
	Product Product
	// Server is the scheme and the host of the page, such as
	// https://github.com.
	Server string
	// Repository is owner/name on GitHub and the project's whole path on
	// GitLab. It is empty on Azure Repos, where Azure holds the repository.
	Repository string
	Azure      AzureRepository
	Number     int
}

var (
	gitHubPull = regexp.MustCompile(`^/([A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100})/pull/([1-9][0-9]{0,8})$`)
	gitLabPull = regexp.MustCompile(`^/([A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+)/-/merge_requests/([1-9][0-9]{0,8})$`)
	azurePull  = regexp.MustCompile(`^((?:/.+)?/_git/[^/]+)/pullrequest/([1-9][0-9]{0,8})$`)
	// azureTab is the one query a page of a pull request has of its own: the
	// tab that is open.
	azureTab = regexp.MustCompile(`^_a=[a-z]+$`)
)

// ParsePull reads the address of a pull request's page. The path says which
// product serves it, so the host can have any name. A token goes to the host
// in this address, so one that carries anything but the page is refused, and
// so is one that is not https, except on a loopback address. No error repeats
// the address, which can hold a password.
func ParsePull(address string) (Pull, error) {
	parsed, err := url.Parse(address)
	switch {
	case err != nil || parsed.Host == "" || parsed.Opaque != "":
		return Pull{}, errors.New("it is not the address of a page")
	case parsed.User != nil:
		return Pull{}, errors.New("it holds a name or a password")
	case parsed.Scheme != "https" && !(parsed.Scheme == "http" && loopback(parsed.Hostname())):
		return Pull{}, errors.New("it is not https")
	case parsed.Fragment != "" || strings.HasSuffix(address, "#"):
		return Pull{}, errors.New("it holds a #, so it names a place on the page and not the pull request")
	}
	pull := Pull{Server: parsed.Scheme + "://" + strings.ToLower(parsed.Host)}
	path, number := strings.TrimSuffix(parsed.EscapedPath(), "/"), ""
	query := parsed.RawQuery != "" || parsed.ForceQuery
	if match := gitHubPull.FindStringSubmatch(path); match != nil {
		pull.Product, pull.Repository, number = GitHub, match[1], match[2]
	} else if match := gitLabPull.FindStringSubmatch(path); match != nil {
		pull.Product, pull.Repository, number = GitLab, match[1], match[2]
	} else if match := azurePull.FindStringSubmatch(path); match != nil {
		repository, read := ParseAzure(pull.Server + match[1])
		if !read {
			return Pull{}, errors.New("it names no organization, project and repository of Azure DevOps")
		}
		pull.Product, pull.Azure, number = AzureRepos, repository, match[2]
		query = query && !azureTab.MatchString(parsed.RawQuery)
	} else {
		return Pull{}, errors.New("its path is none of /OWNER/REPOSITORY/pull/7, /GROUP/PROJECT/-/merge_requests/7 and /ORGANIZATION/PROJECT/_git/REPOSITORY/pullrequest/7")
	}
	for name := range strings.SplitSeq(pull.Repository, "/") {
		if name == "." || name == ".." {
			return Pull{}, errors.New("it names no repository")
		}
	}
	if query {
		return Pull{}, errors.New("it holds a query, which the page of a pull request does not need")
	}
	if pull.Number, err = strconv.Atoi(number); err != nil {
		return Pull{}, fmt.Errorf("its number: %w", err)
	}
	return pull, nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
