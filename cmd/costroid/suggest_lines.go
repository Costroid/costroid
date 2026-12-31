package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/tffiles"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/scm"
)

// suggestionsTimeout bounds all that suggestions ask of the host. The check and
// the comment are posted by then.
const suggestionsTimeout = 10 * time.Second

// suggestionHost is a host that takes suggestions on the lines of a change.
type suggestionHost interface {
	scm.LineCommenter
	ReadFile(ctx context.Context, path, ref string) ([]byte, error)
}

// suggestion is a comment that offers the settings of one entry.
type suggestion struct {
	mark comment.SuggestionMark
	scm.LineComment
}

// speaksForSuggestions says that this report can: the comment shows amounts,
// and the run made an estimate of this commit or says why it has none. A run of
// an agent alone knows nothing of them.
func speaksForSuggestions(target reportTarget, pull pullContext, input comment.Input) bool {
	return input.Amounts == comment.AmountsShown &&
		pull.pullRequest > 0 && !pull.fork && !target.started && input.Refused == nil && input.Recorded == nil &&
		(len(input.Ledger.Infrastructure.Figures) > 0 || input.EstimateNote != nil)
}

// couldSuggest counts, beside what else the report asks, the suggestions it
// could make where costroid.yml says nothing of them. A host that does not
// answer costs the comment that one line alone, so it is not reported.
func couldSuggest(ctx context.Context, target reportTarget, pull pullContext, settings *comment.Config, input comment.Input) func() int {
	on, ok := target.host.(suggestionHost)
	if !ok || settings == nil || settings.SuggestionsStated || !speaksForSuggestions(target, pull, input) || planFailed(input) {
		return func() int { return 0 }
	}
	counted := make(chan int, 1)
	go func() {
		ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
		defer cancel()
		files := headFiles{host: on, head: pull.head, read: map[string]headFile{}}
		offered, err := files.suggestions(ctx, input.CheaperSettings)
		if err == nil && len(offered) > 0 {
			offered, err = onShownLines(ctx, on, pull.pullRequest, offered)
		}
		if err != nil {
			offered = nil
		}
		counted <- len(offered)
	}()
	return func() int { return <-counted }
}

// planFailed says that another plan of the same files may be missing, which can
// offer other settings for a block.
func planFailed(input comment.Input) bool {
	return input.EstimateNote != nil && input.EstimateNote.Failed()
}

// suggest puts the cheaper settings the comment names on their lines, as
// suggestions to accept. It edits the ones that stand, and takes back one that
// no longer fits. planned are the directories this report has a plan of. What
// goes wrong is a line on stderr, because the report is posted by now.
func suggest(ctx context.Context, host scm.Reporter, pull pullContext, input comment.Input, planned []string, stderr io.Writer) {
	on, ok := host.(suggestionHost)
	if !ok {
		cli.Say(stderr, "costroid: note: comment.suggestions is read on GitHub alone, so no suggestion is made here\n")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, suggestionsTimeout)
	defer cancel()
	if err := makeSuggestions(ctx, on, pull, input, planned, stderr); err != nil {
		fmt.Fprintf(stderr, "costroid: warning: no suggestion was made or changed: %s\n", cli.Plain(err))
	}
}

func makeSuggestions(ctx context.Context, host suggestionHost, pull pullContext, input comment.Input, planned []string, stderr io.Writer) error {
	standing, err := host.LineComments(ctx, pull.pullRequest, comment.SuggestionMarker)
	if err != nil {
		return err
	}
	files := headFiles{host: host, head: pull.head, read: map[string]headFile{}}
	offered, err := files.suggestions(ctx, input.CheaperSettings)
	if err != nil {
		return err
	}
	edits, known, err := editsOf(ctx, standing, offered, planned, &files)
	if err != nil {
		return err
	}
	fresh := slices.DeleteFunc(offered, func(one suggestion) bool { return slices.Contains(known, one.mark.Setting) })
	if planFailed(input) {
		fresh = nil
	}
	if len(fresh) > 0 {
		if fresh, err = freshOnes(ctx, host, pull.pullRequest, fresh, known); err != nil {
			return err
		}
	}
	if len(edits)+len(fresh) == 0 {
		return nil
	}
	// The files were read at the commit the plan is of. After a newer push the
	// next report reads them again.
	now, err := host.ReadPull(ctx, pull.pullRequest)
	if err != nil {
		return err
	}
	if !now.Open || now.HeadSHA != pull.head {
		cli.Say(stderr, "costroid: the pull request has a newer commit or is closed, so its suggestions stay as they are\n")
		return nil
	}
	for _, edit := range edits {
		if err := host.EditLineComment(ctx, edit.ID, edit.Body); err != nil {
			return err
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	var settings []string
	comments := make([]scm.LineComment, 0, len(fresh))
	for _, one := range fresh {
		settings, comments = append(settings, one.mark.Setting), append(comments, one.LineComment)
	}
	return host.PostReview(ctx, pull.pullRequest, pull.head, comment.Suggested(settings), comments)
}

// editsOf are the standing suggestions to write anew: one whose setting is still
// offered on its lines, with what it says now, and one that is not, taken back.
// known are the settings that stand, which get no second one.
func editsOf(ctx context.Context, standing []scm.LineComment, offered []suggestion, planned []string, files *headFiles) (edits []scm.LineComment, known []string, err error) {
	for _, old := range standing {
		mark, ok := comment.ReadSuggestionMark(old.Body)
		if !ok {
			continue
		}
		known = append(known, mark.Setting)
		body := comment.Withdrawn(mark)
		at := slices.IndexFunc(offered, func(one suggestion) bool {
			return one.mark.Setting == mark.Setting && one.Path == old.Path && one.Lines == old.Lines
		})
		switch {
		case at >= 0:
			body = offered[at].Body
		case slices.ContainsFunc(planned, func(directory string) bool { return shortDigest(directory) == mark.Directory }):
			// The plan of this commit offers the setting no more, or elsewhere.
		default:
			// This report has no plan of the directory, as where another
			// workflow plans it or the plan failed. The suggestion then stands
			// for as long as its file is the one it was made for.
			file, err := files.at(ctx, old.Path)
			if err != nil {
				return nil, nil, err
			}
			if file.there && shortDigest(string(file.text)) == mark.File {
				continue
			}
		}
		if body != old.Body {
			edits = append(edits, scm.LineComment{ID: old.ID, Body: body})
		}
	}
	return edits, known, nil
}

// freshOnes are the suggestions of offered to post: those whose lines the pull
// request shows and whose settings no earlier review suggested, up to the most a
// pull request gets.
func freshOnes(ctx context.Context, host suggestionHost, pullRequest int, offered []suggestion, known []string) ([]suggestion, error) {
	reviews, err := host.OwnReviews(ctx, pullRequest, comment.SuggestedMarker)
	if err != nil {
		return nil, err
	}
	for _, review := range reviews {
		known = append(known, comment.ReadSuggested(review)...)
	}
	slices.Sort(known)
	known = slices.Compact(known)
	offered = slices.DeleteFunc(offered, func(one suggestion) bool { return slices.Contains(known, one.mark.Setting) })
	if len(offered) == 0 || len(known) >= comment.MaxSuggestions {
		return nil, nil
	}
	if offered, err = onShownLines(ctx, host, pullRequest, offered); err != nil {
		return nil, err
	}
	return offered[:min(len(offered), comment.MaxSuggestions-len(known))], nil
}

// onShownLines are the suggestions whose lines the pull request shows.
func onShownLines(ctx context.Context, host suggestionHost, pullRequest int, offered []suggestion) ([]suggestion, error) {
	paths := []string{}
	for _, one := range offered {
		if !slices.Contains(paths, one.Path) {
			paths = append(paths, one.Path)
		}
	}
	shown, err := host.ShownLines(ctx, pullRequest, paths)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(offered, func(one suggestion) bool {
		return !slices.ContainsFunc(shown[one.Path], func(part scm.LineRange) bool { return part.From <= one.Lines.From && one.Lines.To <= part.To })
	}), nil
}

// headFiles reads files at the commit under review, each once.
type headFiles struct {
	host suggestionHost
	head string
	read map[string]headFile
}

type headFile struct {
	text  []byte
	there bool
}

func (f *headFiles) at(ctx context.Context, name string) (headFile, error) {
	if file, ok := f.read[name]; ok {
		return file, nil
	}
	text, err := f.host.ReadFile(ctx, name, f.head)
	if err != nil && !errors.Is(err, scm.ErrNotFound) {
		return headFile{}, err
	}
	f.read[name] = headFile{text: text, there: err == nil}
	return f.read[name], nil
}

// suggestions are those that the settings the comment names ask for.
func (f *headFiles) suggestions(ctx context.Context, found *opportunity.CheaperFound) ([]suggestion, error) {
	var offered []suggestion
	for _, entry := range comment.NamedCheaper(found) {
		one, err := f.suggestion(ctx, entry)
		if err != nil {
			return nil, err
		}
		if one != nil {
			offered = append(offered, *one)
		}
	}
	return offered, nil
}

// suggestion is the one the entry asks for, nil where its file is not the one
// the plan was made from, or its lines cannot be changed.
func (f *headFiles) suggestion(ctx context.Context, entry opportunity.CheaperEntry) (*suggestion, error) {
	kind, name, ok := blockOf(entry.Address)
	if entry.Place == nil || !ok || kind != entry.Words.Suggests.Type {
		return nil, nil
	}
	file, err := f.at(ctx, entry.Place.File)
	if err != nil {
		return nil, err
	}
	if !file.there || textDigest(file.text) != entry.Place.SHA256 {
		return nil, nil
	}
	lines, err := tffiles.Rewritten(file.text, kind, name, settingsToWrite(entry.Settings))
	if err != nil {
		return nil, nil
	}
	directory := path.Dir(entry.Place.File)
	mark := comment.SuggestionMark{
		Directory: shortDigest(directory), Setting: shortDigest(directory + "\n" + plan.BlockAddress(entry.Address) + "\n" + entry.Rule), File: shortDigest(string(file.text)),
	}
	return &suggestion{mark: mark, LineComment: scm.LineComment{
		Path: entry.Place.File, Lines: scm.LineRange{From: lines.From, To: lines.To}, Body: comment.Suggestion(mark, entry, lines.New),
	}}, nil
}

// shortDigest names a text in a hidden mark.
func shortDigest(text string) string { return textDigest([]byte(text))[:16] }

// plannedDirectories are the directories the notes hold a plan of.
func plannedDirectories(notes opportunity.Notes) []string {
	var directories []string
	for _, note := range notes {
		if note.Directory != "" {
			directories = append(directories, note.Directory)
		}
	}
	return directories
}
