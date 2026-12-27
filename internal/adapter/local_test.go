package adapter

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// TestReadLastUsedStopsWhereNoFileCanBeLater holds four files. The one last
// written was last used before the next, and a file last written before that
// one was used is never opened.
func TestReadLastUsedStopsWhereNoFileCanBeLater(t *testing.T) {
	hour := func(h int) time.Time { return time.Date(2026, 11, 7, h, 0, 0, 0, time.UTC) }
	files := []LocalFile{{"old", hour(3)}, {"last", hour(12)}, {"touched", hour(14)}, {"broken", hour(13)}}
	used := map[string]time.Time{"old": hour(2), "last": hour(11), "touched": hour(1)}
	var opened []string
	last, found, unread := ReadLastUsed(files, func(file LocalFile) (LocalSession, bool, error) {
		opened = append(opened, file.Path)
		if used[file.Path].IsZero() {
			return LocalSession{}, false, errors.New("a line cannot be read")
		}
		return LocalSession{Agent: file.Path, Last: used[file.Path]}, true, nil
	})
	if want := []string{"touched", "broken", "last"}; !slices.Equal(opened, want) {
		t.Errorf("opened %q, want %q", opened, want)
	}
	if !found || last.Agent != "last" || unread != 1 {
		t.Errorf("last %+v, found %t, %d unread", last, found, unread)
	}
}

func TestInsideTellsADirectoryFromItsNeighbour(t *testing.T) {
	for dir, want := range map[string]bool{"/work/app": true, "/work/app/service": true, "/work/app-two": false, "/work": false, "": false, "app": false} {
		if got := Inside(dir, []string{"/work/app"}); got != want {
			t.Errorf("Inside(%q) = %t", dir, got)
		}
	}
}
