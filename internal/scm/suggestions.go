package scm

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	filesPerPage = 100
	// maxFilePages bounds the changed files read of one pull request, the most
	// GitHub lists being 3,000.
	maxFilePages = 10
	// maxLineCommentPages bounds the comments on lines read of one pull request.
	maxLineCommentPages = 10
)

// LineRange is lines of a file, counted from 1, both ends in it.
type LineRange struct{ From, To int }

// LineComment is a comment on lines of a file at a pull request's head.
type LineComment struct {
	ID   int64
	Path string
	// Lines are the ones it stands on now, zero where a later change took them
	// out of the pull request.
	Lines LineRange
	Body  string
}

// LineCommenter is a host whose comments stand on lines of the change, where a
// suggestion in one can be accepted with a press.
type LineCommenter interface {
	PullReader
	// LineComments lists the comments on lines that the token's own account
	// wrote and that open with marker, and OwnReviews the texts of its reviews
	// that do. A review outlives its comments, once a person deletes them.
	LineComments(ctx context.Context, pullRequest int, marker string) ([]LineComment, error)
	OwnReviews(ctx context.Context, pullRequest int, marker string) ([]string, error)
	// ShownLines are the lines of each named file that the pull request shows at
	// its head, a range for each part of the change. A file it does not change,
	// or whose change is too large to show, has none.
	ShownLines(ctx context.Context, pullRequest int, paths []string) (map[string][]LineRange, error)
	// PostReview posts body, with the comments, as one review of the commit that
	// neither approves nor asks for changes.
	PostReview(ctx context.Context, pullRequest int, commit, body string, comments []LineComment) error
	// EditLineComment replaces the body of a comment.
	EditLineComment(ctx context.Context, id int64, body string) error
}

// ownAccount is the account the token posts as, asked for where it is not known.
func (g *GitHub) ownAccount(ctx context.Context) (string, error) {
	if login := g.ownLogin(); login != "" {
		return login, nil
	}
	return g.askLogin(ctx)
}

// LineComments pages through the pull request's comments on lines.
func (g *GitHub) LineComments(ctx context.Context, pullRequest int, marker string) ([]LineComment, error) {
	login, err := g.ownAccount(ctx)
	if err != nil {
		return nil, err
	}
	var found []LineComment
	for page := 1; page <= maxLineCommentPages; page++ {
		var answer []struct {
			ID   int64  `json:"id"`
			Path string `json:"path"`
			Body string `json:"body"`
			// Side is RIGHT for the head's lines, and Line and StartLine are null
			// where the comment is outdated, and StartLine on a single line.
			Side      string `json:"side"`
			Line      int    `json:"line"`
			StartLine int    `json:"start_line"`
			User      struct {
				Login string `json:"login"`
			} `json:"user"`
		}
		path := g.repo(fmt.Sprintf("/pulls/%d/comments?per_page=%d&page=%d", pullRequest, commentsPerPage, page))
		if err := g.do(ctx, http.MethodGet, path, nil, &answer); err != nil {
			return nil, err
		}
		for _, listed := range answer {
			if !strings.EqualFold(listed.User.Login, login) || !strings.HasPrefix(listed.Body, marker) {
				continue
			}
			comment := LineComment{ID: listed.ID, Path: listed.Path, Body: listed.Body}
			if listed.Side == "RIGHT" && listed.Line > 0 {
				comment.Lines = LineRange{From: listed.Line, To: listed.Line}
				if listed.StartLine > 0 {
					comment.Lines.From = listed.StartLine
				}
			}
			found = append(found, comment)
		}
		if len(answer) < commentsPerPage {
			return found, nil
		}
	}
	return nil, fmt.Errorf("scm: pull request %d has more than %d comments on its lines", pullRequest, maxLineCommentPages*commentsPerPage)
}

// OwnReviews pages through the pull request's reviews.
func (g *GitHub) OwnReviews(ctx context.Context, pullRequest int, marker string) ([]string, error) {
	login, err := g.ownAccount(ctx)
	if err != nil {
		return nil, err
	}
	var bodies []string
	err = g.eachReview(ctx, pullRequest, func(listed listedReview) {
		if listed.User != nil && strings.EqualFold(listed.User.Login, login) && strings.HasPrefix(listed.Body, marker) {
			bodies = append(bodies, listed.Body)
		}
	})
	return bodies, err
}

// hunk matches the line that opens a part of a change, with the lines of the
// head it shows.
var hunk = regexp.MustCompile(`(?m)^@@ -[0-9]+(?:,[0-9]+)? \+([0-9]+)(?:,([0-9]+))? @@`)

// ShownLines reads the changed files until it has met each of paths.
func (g *GitHub) ShownLines(ctx context.Context, pullRequest int, paths []string) (map[string][]LineRange, error) {
	shown, left := map[string][]LineRange{}, len(paths)
	for page := 1; page <= maxFilePages && left > 0; page++ {
		var answer []struct {
			Filename string `json:"filename"`
			Patch    string `json:"patch"`
		}
		query := url.Values{"per_page": {strconv.Itoa(filesPerPage)}, "page": {strconv.Itoa(page)}}
		if err := g.do(ctx, http.MethodGet, g.repo(fmt.Sprintf("/pulls/%d/files?%s", pullRequest, query.Encode())), nil, &answer); err != nil {
			return nil, err
		}
		for _, file := range answer {
			if !slices.Contains(paths, file.Filename) {
				continue
			}
			left--
			for _, opened := range hunk.FindAllStringSubmatch(file.Patch, -1) {
				from, err := strconv.Atoi(opened[1])
				length := 1
				if opened[2] != "" && err == nil {
					length, err = strconv.Atoi(opened[2])
				}
				if err == nil && length > 0 {
					shown[file.Filename] = append(shown[file.Filename], LineRange{From: from, To: from + length - 1})
				}
			}
		}
		if len(answer) < filesPerPage {
			break
		}
	}
	return shown, nil
}

// PostReview posts the review and its comments in one request, so that a person
// gets one mail and none of the comments stands without the review's text.
func (g *GitHub) PostReview(ctx context.Context, pullRequest int, commit, body string, comments []LineComment) error {
	type comment struct {
		Path      string `json:"path"`
		Body      string `json:"body"`
		Line      int    `json:"line"`
		Side      string `json:"side"`
		StartLine int    `json:"start_line,omitempty"`
		StartSide string `json:"start_side,omitempty"`
	}
	request := struct {
		CommitID string    `json:"commit_id"`
		Event    string    `json:"event"`
		Body     string    `json:"body"`
		Comments []comment `json:"comments"`
	}{CommitID: commit, Event: "COMMENT", Body: body}
	for _, one := range comments {
		posted := comment{Path: one.Path, Body: one.Body, Line: one.Lines.To, Side: "RIGHT"}
		if one.Lines.From < one.Lines.To {
			posted.StartLine, posted.StartSide = one.Lines.From, "RIGHT"
		}
		request.Comments = append(request.Comments, posted)
	}
	return g.do(ctx, http.MethodPost, g.repo(fmt.Sprintf("/pulls/%d/reviews", pullRequest)), request, nil)
}

// EditLineComment edits a comment on a line. GitHub sends no mail for it.
func (g *GitHub) EditLineComment(ctx context.Context, id int64, body string) error {
	content := struct {
		Body string `json:"body"`
	}{Body: body}
	return g.do(ctx, http.MethodPatch, g.repo(fmt.Sprintf("/pulls/comments/%d", id)), content, nil)
}
