package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/store/storetest"
)

// servesMain makes the test binary run serve as costroid's main runs it,
// under the signal handling every command shares, so a test can signal a
// service the way an init system or a closing terminal does.
const servesMain = "COSTROID_TEST_SERVES_MAIN"

// TestServeStopsOnTheSignalsThatEndACommand starts serve as its own process,
// asks it for its health, and sends it SIGTERM, then in a second process
// SIGHUP, which a terminal or an SSH session sends when it closes. Each ends
// the service as a stop does: it finishes the requests it holds and exits 0,
// the code its help gives a service stopped on a signal.
func TestServeStopsOnTheSignalsThatEndACommand(t *testing.T) {
	db := storetest.Empty(t)
	serveEnv(t, db)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, which := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(which.String(), func(t *testing.T) {
			command := exec.Command(self, "--addr", anyPort, "--bind", "github-owner:"+acmeID)
			command.Env = append(os.Environ(), servesMain+"=1")
			stderr, err := command.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			command.Stdout = io.Discard
			// A signal this process handles is at its default in a process it
			// starts, so serve is not started to ignore a SIGHUP this test was.
			handled := make(chan os.Signal, 1)
			signal.Notify(handled, syscall.SIGHUP)
			err = command.Start()
			signal.Stop(handled)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = command.Process.Kill() })
			lines := make(chan string, 64)
			go func() {
				defer close(lines)
				scanner := bufio.NewScanner(stderr)
				for scanner.Scan() {
					lines <- scanner.Text()
				}
			}()
			var log strings.Builder
			addr := ""
			deadline := time.After(serveStartWait)
			for addr == "" {
				select {
				case line, open := <-lines:
					if !open {
						t.Fatalf("serve exited before it listened:\n%s", log.String())
					}
					log.WriteString(line + "\n")
					var entry struct {
						Msg  string `json:"msg"`
						Addr string `json:"addr"`
					}
					if json.Unmarshal([]byte(line), &entry) == nil && entry.Msg == "listening" {
						addr = entry.Addr
					}
				case <-deadline:
					t.Fatalf("serve did not listen within %s:\n%s", serveStartWait, log.String())
				}
			}
			response, err := http.Get("http://" + addr + "/healthz")
			if err != nil {
				t.Fatalf("serve listens on %s and does not answer: %v", addr, err)
			}
			_ = response.Body.Close()
			if err := command.Process.Signal(which); err != nil {
				t.Fatal(err)
			}
			// Wait closes the pipe, so the rest of the log is read first.
			drained := make(chan string, 1)
			go func() {
				var rest strings.Builder
				for line := range lines {
					rest.WriteString(line + "\n")
				}
				drained <- rest.String()
			}()
			select {
			case rest := <-drained:
				log.WriteString(rest)
			case <-time.After(shutdownTimeout + 5*time.Second):
				t.Fatalf("serve did not stop on %s:\n%s", which, log.String())
			}
			err = command.Wait()
			var exit *exec.ExitError
			switch {
			case errors.As(err, &exit):
				t.Errorf("serve ended by %s: %v, want exit 0:\n%s", which, err, log.String())
			case err != nil:
				t.Fatal(err)
			}
		})
	}
}
