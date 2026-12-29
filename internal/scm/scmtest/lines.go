package scmtest

import (
	"cmp"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// LineComment is a comment on lines of a pull request's change. Line is zero
// where it is outdated.
type LineComment struct {
	ID              int64
	Login           string
	Path, Body      string
	StartLine, Line int
}

// Review is a review of a pull request.
type Review struct {
	Login, Body, State, Commit string
}

// ChangedFile is a file a pull request changes, with its patch as GitHub states
// it.
type ChangedFile struct {
	Name, Patch string
}

// listOfPull answers with a page of the pull request's comments on lines, of its
// reviews or of its files.
func (s *Stub) listOfPull(w http.ResponseWriter, r *http.Request, path string) {
	size, page, ok := paging(r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	all := []any{}
	switch {
	case strings.HasSuffix(path, "/comments"):
		for _, stored := range s.LineComments {
			line := func(n int) any {
				if n == 0 {
					return nil
				}
				return n
			}
			all = append(all, map[string]any{
				"id": stored.ID, "path": stored.Path, "body": stored.Body, "user": accountOf(stored.Login),
				"side": "RIGHT", "line": line(stored.Line), "start_line": line(stored.StartLine),
			})
		}
	case strings.HasSuffix(path, "/reviews"):
		for n, stored := range s.Reviews {
			all = append(all, map[string]any{"id": n + 1, "user": accountOf(stored.Login), "body": stored.Body, "state": stored.State, "commit_id": stored.Commit})
		}
	default:
		for _, file := range s.Changed {
			all = append(all, map[string]any{"filename": file.Name, "patch": file.Patch})
		}
	}
	start := min(max((page-1)*size, 0), len(all))
	s.answer(w, all[start:min(start+size, len(all))])
}

var shownPart = regexp.MustCompile(`(?m)^@@ -\S+ \+([0-9]+),([0-9]+) @@`)

// shows says that one part of the change of a file holds the lines, which GitHub
// takes a comment on alone.
func (s *Stub) shows(name string, from, to int) bool {
	for _, file := range s.Changed {
		if file.Name != name {
			continue
		}
		for _, part := range shownPart.FindAllStringSubmatch(file.Patch, -1) {
			first, _ := strconv.Atoi(part[1])
			length, _ := strconv.Atoi(part[2])
			if first <= from && from <= to && to < first+length {
				return true
			}
		}
	}
	return false
}

// postReview takes a review with its comments, or refuses it whole.
func (s *Stub) postReview(w http.ResponseWriter, body []byte) {
	var request struct {
		CommitID string `json:"commit_id"`
		Event    string `json:"event"`
		Body     string `json:"body"`
		Comments []struct {
			Path      string `json:"path"`
			Body      string `json:"body"`
			Side      string `json:"side"`
			StartSide string `json:"start_side"`
			Line      int    `json:"line"`
			StartLine int    `json:"start_line"`
		} `json:"comments"`
	}
	if json.Unmarshal(body, &request) != nil || request.CommitID != s.Head || request.Event != "COMMENT" || request.Body == "" {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	for _, one := range request.Comments {
		from := one.StartLine
		if from == 0 {
			from = one.Line
		}
		if one.Side != "RIGHT" || one.StartLine != 0 && (one.StartSide != "RIGHT" || one.StartLine >= one.Line) || !s.shows(one.Path, from, one.Line) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
	}
	login := cmp.Or(s.Person, s.App+"[bot]")
	s.Reviews = append(s.Reviews, Review{Login: login, Body: request.Body, State: "COMMENTED", Commit: request.CommitID})
	for _, one := range request.Comments {
		s.LineComments = append(s.LineComments, LineComment{ID: s.next(), Login: login, Path: one.Path, Body: one.Body, StartLine: one.StartLine, Line: one.Line})
	}
	s.answer(w, map[string]any{"id": s.next()})
}

func (s *Stub) patchLineComment(w http.ResponseWriter, path string, body []byte) {
	id, err := strconv.ParseInt(path[strings.LastIndex(path, "/")+1:], 10, 64)
	for n := range s.LineComments {
		if err == nil && s.LineComments[n].ID == id {
			s.LineComments[n].Body = commentBody(body)
			s.answer(w, map[string]string{})
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}
