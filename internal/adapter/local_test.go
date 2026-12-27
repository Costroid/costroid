package adapter

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// TestReadNewestStopsWhereNoFileCanBeNewer holds four files. The one last
// written began first, and a file last written before the newest session began
// is never opened.
func TestReadNewestStopsWhereNoFileCanBeNewer(t *testing.T) {
	hour := func(h int) time.Time { return time.Date(2026, 11, 7, h, 0, 0, 0, time.UTC) }
	files := []LocalFile{{"old", hour(3)}, {"newest", hour(12)}, {"resumed", hour(14)}, {"broken", hour(13)}}
	began := map[string]time.Time{"old": hour(2), "newest": hour(10), "resumed": hour(1)}
	var opened []string
	sessions, unread := ReadNewest(files, func(file LocalFile) (LocalSession, bool, error) {
		opened = append(opened, file.Path)
		if began[file.Path].IsZero() {
			return LocalSession{}, false, errors.New("a line cannot be read")
		}
		return LocalSession{Agent: file.Path, Began: began[file.Path]}, true, nil
	})
	if want := []string{"resumed", "broken", "newest"}; !slices.Equal(opened, want) {
		t.Errorf("opened %q, want %q", opened, want)
	}
	if len(sessions) != 2 || sessions[1].Agent != "newest" || unread != 1 {
		t.Errorf("sessions %+v, %d unread", sessions, unread)
	}
}

func TestInsideTellsADirectoryFromItsNeighbour(t *testing.T) {
	for dir, want := range map[string]bool{"/work/app": true, "/work/app/service": true, "/work/app-two": false, "/work": false, "": false, "app": false} {
		if got := Inside(dir, []string{"/work/app"}); got != want {
			t.Errorf("Inside(%q) = %t", dir, got)
		}
	}
}
