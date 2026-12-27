package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/adapter/claudecode"
	"github.com/Costroid/costroid/internal/adapter/codex"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/run"
)

const (
	// claudeSessionVariable is what Claude Code sets to its session's id for
	// each command it runs.
	claudeSessionVariable = "CLAUDE_CODE_SESSION_ID"
	// stillWriting is how recent a session's last line is for the session to be
	// one that may still run. Neither agent's files say that a session ended.
	stillWriting = 5 * time.Minute
	sessionTime  = "2006-01-02 15:04 UTC"
)

// sessionGround is where receipt --last looks: a repository's working trees, or a
// directory in none.
type sessionGround struct {
	name  string
	roots []string
}

// printLastSession says what the session that began last in the working
// directory's repository, or in the directory itself, cost at list prices.
func printLastSession(getenv func(string) string, now time.Time, find locate, stdout, stderr io.Writer) error {
	config, err := claudeConfig(getenv)
	if err != nil {
		return err
	}
	here, err := groundOf(find)
	if err != nil {
		return err
	}
	sessions, unread, err := claudecode.ReadNewestLocal(config, here.roots)
	if err != nil {
		return fmt.Errorf("read Claude Code's session files under %s: %w", config, err)
	}
	home := codexDirectory(getenv)
	more, unreadToo, err := codex.ReadNewestLocal(home, here.roots)
	if err != nil {
		return fmt.Errorf("read Codex's session files under %s: %w", home, err)
	}
	sessions = append(sessions, more...)
	if left := unread + unreadToo; left > 0 {
		fmt.Fprintf(stderr, "costroid: warning: left out %d %s that may be newer, whose files hold a line this release cannot read\n", left, plural("session", left))
	}
	if len(sessions) == 0 {
		return cli.Stopped("no session of Claude Code or Codex in "+here.name,
			"receipt --last prices the newest session that ran there and asked a model anything.",
			"Run it where you worked with the agent. "+claudeConfigVariable+" and "+codexHomeVariable+" name the agents' own directories, where they are not the usual ones.")
	}
	return printSession(sessions, here, getenv(claudeSessionVariable), now, stdout, stderr)
}

// groundOf is the working trees of the repository find locates, or the
// working directory where there is none, as given and with its links followed.
func groundOf(find locate) (sessionGround, error) {
	repo, err := find()
	if err == nil {
		return sessionGround{"this repository", worktrees(repo.root)}, nil
	}
	if !errors.Is(err, errNoRepository) && !errors.Is(err, errNoGit) {
		return sessionGround{}, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return sessionGround{}, fmt.Errorf("read the current directory: %w", err)
	}
	roots := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		roots = append(roots, real)
	}
	return sessionGround{"this directory", roots}, nil
}

// codexDirectory is the directory Codex writes its session files under, empty
// when nothing names it.
func codexDirectory(getenv func(string) string) string {
	if dir := getenv(codexHomeVariable); dir != "" {
		return dir
	}
	if home := getenv("HOME"); home != "" {
		return filepath.Join(home, ".codex")
	}
	return ""
}

// printSession prints the cost of the session that began last, and that of an
// older one used after it, so a session taken up again is not missed.
func printSession(sessions []adapter.LocalSession, here sessionGround, running string, now time.Time, stdout, stderr io.Writer) error {
	prices, err := loadReceiptPrices(stderr)
	if err != nil {
		return err
	}
	newest := slices.MaxFunc(sessions, func(a, b adapter.LocalSession) int { return a.Began.Compare(b.Began) })
	whole, err := prices.record(newest, newest.Report.Requests)
	if err != nil {
		return err
	}
	texts := []string{
		wrap(fmt.Sprintf("%s at list prices: the last %s session in %s.", listAmount(whole), agentWords(newest.Agent), here.name), terminalWidth),
		fmt.Sprintf("Session %s began %s.\n", newest.Report.SessionID, newest.Began.UTC().Format(sessionTime)),
	}
	if state := sessionState(newest, running, now); state != "" {
		texts[1] += wrap(state, terminalWidth)
	}
	table, err := prices.byModel(newest, whole.Report.Requests)
	if err != nil {
		return err
	}
	texts = append(texts, table)
	used := slices.MaxFunc(sessions, func(a, b adapter.LocalSession) int { return a.Last.Compare(b.Last) })
	if used.Last.After(newest.Last) {
		priced, err := prices.record(used, used.Report.Requests)
		if err != nil {
			return err
		}
		texts = append(texts, wrap(fmt.Sprintf("An older one was used after it: %s session %s began %s and cost %s.",
			agentWords(used.Agent), used.Report.SessionID, used.Began.UTC().Format(sessionTime), listAmount(priced)), terminalWidth))
	}
	texts = append(texts, wrap(fmt.Sprintf("The prices are those of catalog %s. %s bills its own price in place of this amount.", prices.pinned.Version(), plans[newest.Agent]), terminalWidth))
	for _, text := range texts {
		if _, err := fmt.Fprint(stdout, "\n", text); err != nil {
			return err
		}
	}
	for _, warning := range whole.Report.Warnings {
		fmt.Fprintf(stderr, "costroid: warning: %s\n", warning)
	}
	warnSearches(stderr, whole)
	for _, model := range whole.FallbackModels {
		warnFallback(stderr, prices.pinned.Version(), model)
	}
	return nil
}

// sessionState says that a session is still running, or may be. Claude Code
// names its own session to the commands it runs. Otherwise the time of the
// last line is all there is to go by.
func sessionState(session adapter.LocalSession, running string, now time.Time) string {
	ago := now.Sub(session.Written)
	switch {
	case session.Agent == claudecode.Name && session.Report.SessionID == running:
		return "It is still running, so this is what it cost so far."
	case ago < 0 || ago >= stillWriting:
		return ""
	case ago < time.Minute:
		return "It was written to less than a minute ago. If it is still running, this is what it cost so far."
	}
	minutes := int(ago.Minutes())
	return fmt.Sprintf("It was written to %d %s ago. If it is still running, this is what it cost so far.", minutes, plural("minute", minutes))
}

// record prices requests of a session as a run's rows are priced.
func (p receiptPrices) record(session adapter.LocalSession, requests []adapter.Request) (run.Result, error) {
	report := session.Report
	report.Requests = requests
	return run.Record(run.Options{Rows: io.Discard, Catalog: p.pinned, Names: p.names}, session.Agent, report)
}

// byModel is the table of a session's requests and their cost by model.
func (p receiptPrices) byModel(session adapter.LocalSession, requests []adapter.Request) (string, error) {
	models := make([]string, len(requests))
	for index, request := range requests {
		models[index] = request.Model
	}
	slices.Sort(models)
	table := []string{"| Model | Requests | At list prices |"}
	for _, model := range slices.Compact(models) {
		own := slices.DeleteFunc(slices.Clone(requests), func(request adapter.Request) bool { return request.Model != model })
		priced, err := p.record(session, own)
		if err != nil {
			return "", err
		}
		table = append(table, fmt.Sprintf("| %s | %d | %s |", model, len(own), listAmount(priced)))
	}
	return alignedTable(table) + "\n", nil
}

func listAmount(result run.Result) string {
	return comment.Money(runCurrency, result.ListTotal.String())
}

// plans are the subscriptions that bill a session in place of its tokens.
var plans = map[string]string{
	claudecode.Name:      "A Claude subscription",
	codex.Agent{}.Name(): "A ChatGPT plan",
}

func agentWords(agent string) string {
	if agent == claudecode.Name {
		return "Claude Code"
	}
	return "Codex"
}
