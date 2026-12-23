package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// contractV15 is 0.14 with three changes. It takes rows, merge facts and
// closures from a GitLab server a tenant runs, under the installation an
// administrator states. A closure and a sweep take the ID token of a
// GitLab.com job. And a merge or a close later than the run token that goes
// with it is refused.
var contractV15 = contract{Version: "0.15", TagSet: "tags/v0.8", FocusRow: "focus-row/v0.13"}

const (
	// gitlabInstanceKind is the kind of an installation that is a whole GitLab
	// server a tenant runs. An administrator states it on Costroid Platform,
	// and no proof binds it.
	gitlabInstanceKind = "gitlab-instance:"
	// instanceVerified is the grade of a merge fact whose run token a tenant's
	// own GitLab signed, with a key the tenant stated.
	instanceVerified = "instance_verified"
	// runTokenKeyUnknown is the refusal of such a token when the tenant stated
	// no key that signed it.
	runTokenKeyUnknown = "RUN_TOKEN_KEY_UNKNOWN"
	// runTokenSkew is how much later than its run token a merge or a close may
	// be, by integration/v0.15.
	runTokenSkew = 60 * time.Second
)

// gitlabHostPattern is a host as integration/v0.15 takes it after
// gitlab-instance:, and gitLabHost the form CI_SERVER_HOST has there.
var gitlabHostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)

func gitLabHost(getenv func(string) string) string {
	return strings.ToLower(getenv("CI_SERVER_HOST"))
}

// ownGitLab is the host of a gitlab-instance: installation, and empty for an
// installation of any other kind.
func ownGitLab(installation string) string {
	host, _ := strings.CutPrefix(installation, gitlabInstanceKind)
	if host == installation {
		return ""
	}
	return host
}

// senderInstallation reads --installation-id as export and merged take it: a
// number of GitHub or GitLab.com, or a GitLab server of the tenant's own.
func senderInstallation(value string) (string, error) {
	host := ownGitLab(value)
	if host == "" {
		return exportInstallation(value)
	}
	if host = strings.ToLower(host); !gitlabHostPattern.MatchString(host) || host == gitLabDotCom {
		return "", errors.New("--installation-id gitlab-instance:<host> takes the host of a GitLab you run, as CI_SERVER_HOST names it, with no port and no path")
	}
	return gitlabInstanceKind + host, nil
}

// hostDigits stand for a GitLab server in a merge id, because each server
// numbers its own projects: the first 12 digits of its host's SHA-256.
func hostDigits(host string) string {
	sum := sha256.Sum256([]byte(host))
	return hex.EncodeToString(sum[:])[:12]
}

// errOwnGitLabNotServed is a platform with no version that knows a GitLab the
// tenant runs.
var errOwnGitLabNotServed = errors.New("this Costroid Platform does not serve integration/v0.15, the first version that takes a GitLab you run")

// ownGitLabNotServed says a 404 of GET /identity by integration/v0.15 in
// those words, and any other error as it is.
func ownGitLabNotServed(err error) error {
	var refused *refusal
	if errors.As(err, &refused) && refused.status == http.StatusNotFound {
		return errOwnGitLabNotServed
	}
	return err
}

// bindingCure says how an installation the tenant does not hold comes to be
// held: a job's proof binds a number, and an administrator states a server.
func bindingCure(installation string) string {
	if ownGitLab(installation) != "" {
		return fmt.Sprintf("The tenant does not hold %s: an administrator adds it on Costroid Platform's CI integration page", installation)
	}
	return fmt.Sprintf("The tenant holds no binding of %s: run costroid connect", installation)
}

// issuedAt is the iat of a compact JWS, unread by any key, and the zero time
// when it names none. merged reads it of its own job's token, to hold its
// statements to it before the platform does.
func issuedAt(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct {
		IssuedAt int64 `json:"iat"`
	}
	if err != nil || json.Unmarshal(payload, &claims) != nil || claims.IssuedAt <= 0 {
		return time.Time{}
	}
	return time.Unix(claims.IssuedAt, 0).UTC()
}
