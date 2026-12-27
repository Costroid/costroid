package units

import (
	"testing"
	"time"
)

func FuzzRead(f *testing.F) {
	f.Add([]byte("day,name,count\n2026-12-01,checkout,1840\n2026-12-02;x;1\n"))
	f.Add([]byte("checkout,1840\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Read(data, time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC), []string{"checkout"})
	})
}
