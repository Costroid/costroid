package gateway

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Costroid/costroid/internal/scm"
)

// maxArchiveBytes bounds the artifact's zip. One request file is far smaller.
const maxArchiveBytes = 1 << 20

// Artifacts reads one artifact of a run, and whether an attempt of it has
// completed, through GitHub's REST API, with a token that holds actions: read.
// The run and its attempt are this job's own, or the run a workflow_run event
// follows.
type Artifacts struct {
	API        string
	Repository string
	Run        string
	Attempt    string
	Token      string
	HTTP       *http.Client
	Every      time.Duration
}

// errNotYet means the artifact has not been uploaded.
var errNotYet = errors.New("gateway: the artifact is not uploaded yet")

// ErrNoRequest means the run ended and left no request: its agent's job was
// skipped or ended before it sealed one, so no key is wanted.
var ErrNoRequest = errors.New("gateway: the run ended with no sealed request")

// runCompleted is the status GitHub gives an attempt all of whose jobs have
// ended.
const runCompleted = "completed"

// Wait polls until the artifact named holds the request, or ctx ends. An
// attempt that has completed without the artifact answers ErrNoRequest. The
// artifact is asked for once more after the attempt is read as completed,
// because it may have arrived between the two reads.
func (a Artifacts) Wait(ctx context.Context, name string) (Request, error) {
	for {
		request, err := a.fetch(ctx, name)
		if !errors.Is(err, errNotYet) {
			return request, err
		}
		ended, err := AttemptCompleted(ctx, a)
		if err != nil {
			return Request{}, err
		}
		if ended {
			request, err := a.fetch(ctx, name)
			if errors.Is(err, errNotYet) {
				return Request{}, ErrNoRequest
			}
			return request, err
		}
		select {
		case <-ctx.Done():
			return Request{}, fmt.Errorf("gateway: no artifact %s arrived: %w", name, ctx.Err())
		case <-time.After(a.Every):
		}
	}
}

func (a Artifacts) fetch(ctx context.Context, name string) (Request, error) {
	route := fmt.Sprintf("%s/repos/%s/actions/runs/%s/artifacts?name=%s", a.API, a.Repository, url.PathEscape(a.Run), url.QueryEscape(name))
	var listing struct {
		Artifacts []struct {
			Download string `json:"archive_download_url"`
			Expired  bool   `json:"expired"`
		} `json:"artifacts"`
	}
	body, err := a.get(ctx, route, "the artifact list")
	if err != nil {
		return Request{}, err
	}
	if err := json.Unmarshal(body, &listing); err != nil {
		return Request{}, fmt.Errorf("gateway: parse the artifact list: %w", err)
	}
	if len(listing.Artifacts) == 0 || listing.Artifacts[0].Expired {
		return Request{}, errNotYet
	}
	download := listing.Artifacts[0].Download
	if !sameOrigin(a.API, download) {
		return Request{}, fmt.Errorf("gateway: the artifact list names a download at another origin than %s, and the token is not sent there", a.API)
	}
	archive, err := a.get(ctx, download, "the artifact")
	if err != nil {
		return Request{}, err
	}
	return requestIn(archive)
}

// sameOrigin says whether two addresses share a scheme and a host. GitHub
// names an artifact's download under its API, and get sends the token to the
// address it is given.
func sameOrigin(api, address string) bool {
	one, err := url.Parse(api)
	if err != nil {
		return false
	}
	other, err := url.Parse(address)
	return err == nil && one.Scheme == other.Scheme && one.Host == other.Host
}

// AttemptCompleted reads whether the artifacts' attempt of their run has
// completed, from the run as GitHub states it: its status and its latest
// attempt. The run's status is its latest attempt's. GitHub re-runs only a run
// that has completed, so an attempt earlier than the latest has completed, and
// the latest has when the run's status says so. The run is read before the
// attempt is compared, and an attempt GitHub does not state yet is an error.
func AttemptCompleted(ctx context.Context, a Artifacts) (bool, error) {
	body, err := a.get(ctx, fmt.Sprintf("%s/repos/%s/actions/runs/%s", a.API, a.Repository, url.PathEscape(a.Run)), "the run's status")
	if err != nil {
		return false, err
	}
	var run struct {
		Status  string      `json:"status"`
		Attempt json.Number `json:"run_attempt"`
	}
	if err := json.Unmarshal(body, &run); err != nil {
		return false, fmt.Errorf("gateway: parse the run's status: %w", err)
	}
	latest, err := strconv.Atoi(run.Attempt.String())
	if err != nil {
		return false, errors.New("gateway: GitHub's answer for the run states no attempt")
	}
	attempt, err := strconv.Atoi(a.Attempt)
	if err != nil || attempt > latest {
		return false, fmt.Errorf("gateway: GitHub states attempt %d of run %s as its latest, and the key is for attempt %q", latest, a.Run, a.Attempt)
	}
	return attempt < latest || run.Status == runCompleted, nil
}

func requestIn(archive []byte) (Request, error) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return Request{}, fmt.Errorf("gateway: read the artifact: %w", err)
	}
	for _, file := range reader.File {
		if file.Name != RequestFile {
			continue
		}
		content, err := file.Open()
		if err != nil {
			return Request{}, fmt.Errorf("gateway: open %s in the artifact: %w", RequestFile, err)
		}
		defer content.Close()
		return ReadRequest(content)
	}
	return Request{}, fmt.Errorf("gateway: the artifact holds no %s", RequestFile)
}

// get reads one answer of GitHub's under the token, which what names in an
// error. The API root is held to the rule every GitHub client of Costroid
// holds its root to, https or http on a loopback address, and fetch has held
// a download to the root's origin, so the token never leaves in the clear.
func (a Artifacts) get(ctx context.Context, address, what string) ([]byte, error) {
	if err := scm.CheckRoot(a.API); err != nil {
		return nil, fmt.Errorf("gateway: the API root %s: %w", a.API, err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("gateway: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+a.Token)
	request.Header.Set("Accept", "application/vnd.github+json")
	response, err := a.HTTP.Do(request)
	if err != nil {
		return nil, fmt.Errorf("gateway: fetch %s: %w", what, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gateway: fetch %s: GitHub answered %d", what, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxArchiveBytes+1))
	if err != nil {
		return nil, fmt.Errorf("gateway: read %s: %w", what, err)
	}
	if len(data) > maxArchiveBytes {
		return nil, fmt.Errorf("gateway: %s is over %d bytes", what, maxArchiveBytes)
	}
	return data, nil
}
