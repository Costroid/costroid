package prices

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzManifest holds each path a manifest names to its bundle's directory.
func FuzzManifest(f *testing.F) {
	const head = `{"schema":"` + Schema + `","pricing_currency":"USD","shards":[`
	f.Add([]byte(head + `{"path":"aws/AmazonEC2/eu-central-1/attributes.parquet","provider":"aws","service":"AmazonEC2","region":"eu-central-1","class":"attributes"}]}`))
	f.Add([]byte(head + `{"path":"../x/y/on-demand.parquet","provider":"..","service":"x","region":"y","class":"on-demand"}]}`))
	f.Fuzz(func(t *testing.T, text []byte) {
		m, err := parseManifest(text)
		if err != nil {
			return
		}
		for _, shard := range m.Shards {
			if !filepath.IsLocal(filepath.FromSlash(shard.Path)) || strings.HasPrefix(path.Clean(shard.Path), "..") {
				t.Errorf("a shard's path leaves the bundle: %q", shard.Path)
			}
		}
	})
}

// FuzzShard reads the bytes of a price shard that its manifest states as they
// are, as in an unsigned bundle that somebody else wrote.
func FuzzShard(f *testing.F) {
	seed := func(name string) []byte {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		return data
	}
	out := f.TempDir()
	builder, err := NewBuilder(out)
	if err != nil {
		f.Fatal(err)
	}
	group := builder.Group("aws", "AmazonEC2", "eu-central-1", "https://pricing.example/index.csv", Classes)
	for _, row := range invented {
		if err := group.Add(row); err != nil {
			f.Fatal(err)
		}
	}
	if err := group.Close(); err != nil {
		f.Fatal(err)
	}
	m, err := builder.Finish(Manifest{Generator: Generator{Name: "costroid", Version: "test"}, BuiltAt: "2026-12-15T12:00:00Z", Request: Request{Provider: "aws"}}, nil)
	if err != nil {
		f.Fatal(err)
	}
	for _, shard := range m.Shards {
		f.Add(seed(filepath.Join(out, m.BundleID, filepath.FromSlash(shard.Path))), shard.Class == AttributesClass)
	}
	f.Fuzz(func(t *testing.T, data []byte, table bool) {
		if table {
			if file, err := openParquet(data, tableSchema); err == nil {
				_ = eachSet(file, func(*AttributeSet) error { return nil })
			}
			return
		}
		if file, err := openParquet(data, rowSchema); err == nil {
			_ = checkOrder(file, 8)
		}
	})
}
