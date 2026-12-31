package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/scm"
)

const (
	serverPage = cli.Documentation + "/github-enterprise-server"
	// serverTimeout bounds the one request that tries a server's certificate.
	serverTimeout = 15 * time.Second
)

// notServers are the parts of a host's name that say it is no GitHub Enterprise
// Server.
var notServers = []string{gitlabHost, "bitbucket", "dev.azure.com", "visualstudio.com"}

// gitHubServer is the host of a GitHub Enterprise Server that a remote's address
// names, or empty for github.com, for an enterprise on ghe.com and for another
// host's. An SSH configuration can name github.com by an alias, which has no dot
// in it or begins or ends as github.com does.
func gitHubServer(address string) string {
	server := remoteServer(address)
	switch {
	case !strings.Contains(server, "."), strings.ContainsAny(server, `/`), server == "github.com", strings.HasSuffix(server, ".ghe.com"), containsAny(server, notServers):
		return ""
	}
	for _, mark := range []string{".", "-", "_"} {
		if strings.HasSuffix(server, mark+"github.com") || mark != "." && strings.HasPrefix(server, "github.com"+mark) {
			return ""
		}
	}
	return server
}

// serverAPI is the REST API of the server a remote's address names. An address
// of SSH states no port of the web's.
func serverAPI(address string) string {
	if parsed, err := url.Parse(address); err == nil && parsed.Scheme == "https" && parsed.Host != "" {
		return "https://" + strings.ToLower(parsed.Host) + "/api/v3"
	}
	return "https://" + gitHubServer(address) + "/api/v3"
}

// tryServer asks a server for its version with no token. Any answer shows that
// this machine reaches the server and trusts its certificate.
func tryServer(ctx context.Context, client *http.Client, api string) error {
	ctx, cancel := context.WithTimeout(ctx, serverTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(api, "/")+"/meta", nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "costroid")
	response, err := client.Do(request)
	if err != nil {
		var wrapped *url.Error
		if errors.As(err, &wrapped) {
			err = wrapped.Err
		}
		return certificateError(err, request.URL.Host)
	}
	return response.Body.Close()
}

// untrustedError is a certificate this machine does not trust.
type untrustedError struct {
	server string
	cause  error
}

func (e untrustedError) Error() string {
	return fmt.Sprintf("this machine does not trust the certificate of %s: name a file that holds your company's certificate in SSL_CERT_FILE, or add the certificate to the runner's own store, as https://docs.costroid.com/github-enterprise-server#a-certificate-of-your-own shows", e.server)
}

func (e untrustedError) Unwrap() error { return e.cause }

// finding is the same words as doctor prints them.
func (e untrustedError) finding() finding {
	fact, cure, _ := strings.Cut(e.Error(), ": ")
	return fail(fact, cure)
}

// certificateError names the cure where err says that the authority behind a
// server's certificate is not known here. A certificate that ended, or that
// names another host, has another cure, and err says so itself.
func certificateError(err error, server string) error {
	var refused *tls.CertificateVerificationError
	var ended x509.CertificateInvalidError
	var other x509.HostnameError
	if err == nil || !errors.As(err, &refused) || errors.As(err, &ended) || errors.As(err, &other) {
		return err
	}
	return untrustedError{server: server, cause: err}
}

// trustsServer refuses, before a report asks for anything, a server whose
// certificate this job does not trust, so that one line says so and not one for
// each request. Any other failure is left to the requests. github.com is not
// asked.
func trustsServer(ctx context.Context, client *http.Client, api string) error {
	if !strings.HasPrefix(api, "https://") || api == scm.DefaultAPI {
		return nil
	}
	var untrusted untrustedError
	if err := tryServer(ctx, client, api); errors.As(err, &untrusted) {
		return untrusted
	}
	return nil
}

// serverLine tries the server the workflows run on from this machine.
func serverLine(ctx context.Context, host doctorHost, api string) finding {
	server := strings.TrimSuffix(strings.TrimPrefix(api, "https://"), "/api/v3")
	err := tryServer(ctx, host.client, api)
	var untrusted untrustedError
	switch {
	case errors.As(err, &untrusted):
		return untrusted.finding()
	case err != nil:
		return warn(fmt.Sprintf("%s does not answer this machine: %v", server, err), "run doctor --ci as a step of a job, which tries it from the runner")
	}
	return ok("%s answers this machine, which trusts its certificate", server)
}
