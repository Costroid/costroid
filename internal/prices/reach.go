package prices

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"syscall"
)

// Transport is the default transport, which also tells a proxy's refusal to
// connect from a server that is busy.
func Transport() http.RoundTripper {
	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return http.DefaultTransport
	}
	transport = transport.Clone()
	transport.OnProxyConnectResponse = func(_ context.Context, proxy *url.URL, _ *http.Request, answer *http.Response) error {
		if answer.StatusCode < 400 || answer.StatusCode >= 500 || answer.StatusCode == http.StatusRequestTimeout || answer.StatusCode == http.StatusTooManyRequests {
			return nil
		}
		return &proxyRefused{proxy: proxy.Host, status: answer.Status}
	}
	return transport
}

// proxyRefused is a proxy that answered, and does not connect.
type proxyRefused struct{ proxy, status string }

func (e *proxyRefused) Error() string {
	return fmt.Sprintf("the proxy %s answered %s", e.proxy, e.status)
}

// Unreachable is a host this machine is not let through to. Asking again
// does not help.
type Unreachable struct {
	Host string
	Err  error
}

func (e *Unreachable) Error() string {
	return fmt.Sprintf("%v: let this machine reach %s", e.Err, e.Host)
}

func (e *Unreachable) Unwrap() error { return e.Err }

// Refused answers err as an Unreachable when it is an answer and no failure
// that passes: a proxy that refuses to connect, a connection refused or a
// host name nobody knows. It is nil for any other error.
func Refused(err error, address string) error {
	at, parsed := url.Parse(address)
	if parsed != nil {
		return nil
	}
	var proxy *proxyRefused
	var name *net.DNSError
	switch {
	case errors.As(err, &proxy):
		return &Unreachable{Host: at.Hostname(), Err: proxy}
	case errors.As(err, &name) && name.IsNotFound, errors.Is(err, syscall.ECONNREFUSED):
		var op *net.OpError
		if errors.As(err, &op) {
			return &Unreachable{Host: at.Hostname(), Err: op}
		}
	}
	return nil
}
