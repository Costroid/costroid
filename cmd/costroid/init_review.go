package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

const (
	// reviewQuestion says what a yes shows, and to whom, before it is given.
	reviewQuestion = "The agent reviews each push, and Costroid's comment says what the review cost. Should Costroid post the review too, as a second comment? On a public repository anyone can read it, and it can quote any file the agent read."
	reviewLeftOff  = "The comment says what the agent's review cost and does not show the review. https://docs.costroid.com/review says how to post it as a second comment."
	// gitlabReview is the same on GitLab, where Costroid posts no review.
	gitlabReview = "The note says what the agent's review cost and does not show the review: that is in the log of the agent's job."
	// reviewKeptOn is said where a later --pr does not ask again.
	reviewKeptOn = "costroid: it posts the agent's review too: to leave the review off, run the same command with --force --post-review=false\n"
)

// errReviewUnanswered stops init where the question was put and no line came
// back. Whoever left it agreed to nothing, so init does nothing.
var errReviewUnanswered = cli.Stopped("the question about the agent's review got no answer, so init wrote nothing",
	"Run the same command again and answer it, or pass --post-review or --post-review=false.")

// mayPostReview reports whether posting the agent's review is open: the
// workflow runs an agent whose answer Costroid reads, on the host where it
// posts one, and no --post-review states it either way.
func (f initFlags) mayPostReview() bool {
	return f.host == githubHost && f.agent != noAgent && sdkPrograms[f.agent] == "" && !f.reviewStated
}

// withReview is the recipe as --post-review writes it.
func withReview(name string, source []byte, release pin, flags initFlags) ([]byte, error) {
	flags.postReview = true
	return buildRecipe(name, source, release, flags)
}

// askReview asks on the terminal whether to post the agent's review, and only
// y or yes says so. Where nobody is there to read the question or to answer
// it, it asks nothing and the review stays off.
func askReview(settings prSettings, stderr io.Writer) (bool, error) {
	if !settings.attended() || !settings.watched(stderr) {
		return false, nil
	}
	tty, err := os.Open(settings.terminal)
	if err != nil {
		return false, nil
	}
	defer tty.Close()
	// The question is no note: --quiet never drops what a person agrees to.
	fmt.Fprint(stderr, strings.TrimSuffix(wrap(reviewQuestion+" [y/N]", usageWidth), "\n")+" ")
	line := make(chan string, 1)
	go func() {
		// A line the terminal ended early is no answer, even one that reads y.
		answer, err := bufio.NewReader(tty).ReadString('\n')
		if err != nil {
			answer = ""
		}
		line <- answer
	}()
	answer := ""
	select {
	case answer = <-line:
	case <-settings.ended:
	}
	if answer == "" || hasEnded(settings.ended) {
		fmt.Fprintln(stderr)
		return false, errReviewUnanswered
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes", nil
}

func hasEnded(ended <-chan struct{}) bool {
	select {
	case <-ended:
		return true
	default:
		return false
	}
}

// isWritten reports whether the file at path is content, byte for byte.
func isWritten(path string, content []byte) bool {
	there, err := os.ReadFile(path)
	return err == nil && bytes.Equal(there, content)
}

// absent reports whether nothing is at path, so init is to write it.
func absent(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}
