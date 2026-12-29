package adapter

import (
	"os"
	"runtime"
	"sync"
	"time"
)

// PastRequest is a request of a session on a developer's machine, with where
// it was made: the working directory and the git branch, each empty where the
// agent's files state none.
type PastRequest struct {
	Request
	// Session is the id of the session a person started. A subagent's requests
	// are its session's.
	Session string
	Dir     string
	Branch  string
}

// Past is what an agent's files on a developer's machine hold from a time on,
// each request once.
type Past struct {
	Requests []PastRequest
	// Unread are the files that hold a line their reader cannot read. The
	// session of each is left out whole.
	Unread []string
	// ReviewsUnseen counts the sessions in which an approval reviewer worked
	// and may have made requests that no file records.
	ReviewsUnseen int
	// Unnamed counts the answers that name no request, which no reader counts.
	Unnamed int
}

// Written is a file an agent wrote, with when it last did.
type Written struct {
	Path string
	At   time.Time
}

// Parallel runs do for each number below count, on as many goroutines as
// there are processors. Each takes the next number as it comes free: files
// differ in size too much to share them out beforehand.
func Parallel(count int, do func(index int)) {
	next := make(chan int)
	var group sync.WaitGroup
	for range min(count, runtime.GOMAXPROCS(0)) {
		group.Go(func() {
			for index := range next {
				do(index)
			}
		})
	}
	for index := range count {
		next <- index
	}
	close(next)
	group.Wait()
}

// WrittenSince are the files last written at since or later. A file that went
// away since it was listed holds nothing to read.
func WrittenSince(paths []string, since time.Time) []Written {
	var written []Written
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && !info.ModTime().Before(since) {
			written = append(written, Written{Path: path, At: info.ModTime()})
		}
	}
	return written
}
