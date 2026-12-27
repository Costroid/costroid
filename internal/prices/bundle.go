package prices

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/parquet-go/parquet-go"
)

// The files of a bundle directory, and the file beside the bundles that names
// the one in use.
const (
	ManifestFile  = "manifest.json"
	SignatureFile = "manifest.sig"
	CurrentFile   = "CURRENT"
	stagingPrefix = ".build-"
)

// Builder writes a bundle into a directory of its own beside the bundles of
// out, and puts it in use only when Finish has written every file. A build
// that stops leaves no file of its own behind once Abort runs.
type Builder struct {
	out     string
	staging string

	mu     sync.Mutex
	shards []Shard
}

// NewBuilder starts a bundle under out, which it creates when it is not there.
func NewBuilder(out string) (*Builder, error) {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	staging, err := os.MkdirTemp(out, stagingPrefix)
	if err != nil {
		return nil, err
	}
	return &Builder{out: out, staging: staging}, nil
}

// Finish writes the manifest, signs it when key is not nil, and puts the
// bundle in use. m gives every field but the shards, the bundle id and the
// signer, which Finish sets. It answers the manifest as written.
func (b *Builder) Finish(m Manifest, key *ecdsa.PrivateKey) (*Manifest, error) {
	m.Schema, m.Focus, m.PricingCurrency = Schema, TheFocus, currencyUSD
	// An empty list is written as [], never as null.
	m.Sources = slices.Clone(m.Sources)
	if m.Sources == nil {
		m.Sources = []Source{}
	}
	for i := range m.Sources {
		if m.Sources[i].UnreadReasons == nil {
			m.Sources[i].UnreadReasons = []string{}
		}
	}
	if m.Absent == nil {
		m.Absent = []Absent{}
	}
	m.Shards = slices.SortedFunc(slices.Values(b.shards), func(a, b Shard) int { return strings.Compare(a.Path, b.Path) })
	m.BundleID = bundleID(m.Shards)
	if key != nil {
		m.Signer = &Signer{Algorithm: SignatureAlgorithm, KeySHA256: KeyID(&key.PublicKey)}
	}
	text, err := m.Marshal()
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(b.staging, ManifestFile), text, 0o644); err != nil {
		return nil, err
	}
	if key != nil {
		signature, err := Sign(key, text)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(b.staging, SignatureFile), append(signature, '\n'), 0o644); err != nil {
			return nil, err
		}
	}
	if err := b.use(m.BundleID); err != nil {
		return nil, err
	}
	return &m, nil
}

// use moves the staged bundle to its id, names it in CURRENT and removes the
// bundles of out a build wrote before, but for the one in use before. It
// removes only the files a bundle's own manifest names, and a directory only
// once it is empty, so a file it did not write is never removed.
func (b *Builder) use(id string) error {
	before, _ := readCurrent(b.out)
	final := filepath.Join(b.out, id)
	var replaced string
	if _, err := os.Stat(final); err == nil {
		// The same prices again: the new manifest says when they were read.
		replaced = b.staging + ".old"
		if err := os.Rename(final, replaced); err != nil {
			return err
		}
	}
	// MkdirTemp made the directory for its owner alone; a bundle is read by
	// whoever reads the prices.
	if err := os.Chmod(b.staging, 0o755); err != nil {
		return err
	}
	if err := os.Rename(b.staging, final); err != nil {
		return err
	}
	b.staging = ""
	current := filepath.Join(b.out, CurrentFile)
	if err := os.WriteFile(current+".new", []byte(id+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.Rename(current+".new", current); err != nil {
		return err
	}
	if replaced != "" {
		if err := removeBundle(replaced, id); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(b.out)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() && name != id && name != before && isBundleID(name) {
			if err := removeBundle(filepath.Join(b.out, name), name); err != nil {
				return err
			}
		}
	}
	return nil
}

// isBundleID says a name has the form of a bundle id: 16 lower-case
// hexadecimal digits.
func isBundleID(name string) bool {
	return len(name) == 16 && strings.Trim(name, "0123456789abcdef") == ""
}

// removeBundle removes a bundle a build wrote: the files its manifest names,
// the manifest and its signature, then each of its directories that is left
// empty. A directory whose manifest is not a bundle's of that id is left as it
// is, and so is any file the manifest does not name.
func removeBundle(dir, id string) error {
	text, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return nil
	}
	m, err := parseManifest(text)
	if err != nil || m.BundleID != id {
		return nil
	}
	files := []string{ManifestFile, SignatureFile}
	for _, shard := range m.Shards {
		files = append(files, filepath.FromSlash(shard.Path))
	}
	parents := map[string]bool{}
	for _, name := range files {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for parent := filepath.Dir(name); parent != "."; parent = filepath.Dir(parent) {
			parents[parent] = true
		}
	}
	// The deepest first, so each is empty when its turn comes. A directory
	// that still holds a file stays.
	for _, parent := range slices.SortedFunc(maps.Keys(parents), func(a, b string) int { return len(b) - len(a) }) {
		os.Remove(filepath.Join(dir, parent))
	}
	os.Remove(dir)
	return nil
}

// Abort removes everything the build wrote. After Finish it does nothing.
func (b *Builder) Abort() {
	if b.staging != "" {
		os.RemoveAll(b.staging)
		b.staging = ""
	}
}

func readCurrent(out string) (string, error) {
	text, err := os.ReadFile(filepath.Join(out, CurrentFile))
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(string(text))
	if id == "" || strings.ContainsAny(id, `/\.`) {
		return "", fmt.Errorf("%s names no bundle", filepath.Join(out, CurrentFile))
	}
	return id, nil
}

// Bundle is a bundle opened for reading. Its manifest is checked, and its
// signature when a trust key was named; each shard is checked against the
// manifest before a row of it is read.
type Bundle struct {
	Dir      string
	Manifest *Manifest
	// Checked says the signature was checked against a trust key. A bundle
	// opened with no trust key is read on its hashes alone.
	Checked bool
	// ManifestSHA256 names the exact manifest the prices came from.
	ManifestSHA256 string

	mu      sync.Mutex
	groups  map[string]*groupIndex
	shards  map[string]*classShard
	answers map[string]memo
}

// Empty is a bundle that holds no price, for a plan that needs none.
func Empty() *Bundle {
	return &Bundle{Manifest: &Manifest{}, groups: map[string]*groupIndex{}, shards: map[string]*classShard{}, answers: map[string]memo{}}
}

// Holds says whether dir holds a bundle, or names one in CURRENT. A build for
// a plan that needs no price writes none, so its directory may not be there.
func Holds(dir string) bool {
	for _, name := range []string{ManifestFile, CurrentFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}

// SignatureMismatch is a bundle the trust key does not vouch for: unsigned,
// signed by another key, or holding a signature that does not match.
type SignatureMismatch struct {
	Reason string
}

func (e *SignatureMismatch) Error() string { return e.Reason }

// Open reads the bundle at dir: a bundle's own directory, or the directory a
// build wrote to, whose CURRENT names the bundle in use. With a trust key it
// checks the signature over the manifest's bytes before it parses them, and
// refuses a bundle that key did not sign with a *SignatureMismatch.
func Open(dir string, trust *ecdsa.PublicKey) (*Bundle, error) {
	if _, err := os.Stat(filepath.Join(dir, ManifestFile)); errors.Is(err, fs.ErrNotExist) {
		id, err := readCurrent(dir)
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(dir, id)
	}
	text, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return nil, err
	}
	if trust != nil {
		if err := checkSignature(dir, text, trust); err != nil {
			return nil, err
		}
	}
	m, err := parseManifest(text)
	if err != nil {
		return nil, err
	}
	if trust != nil && (m.Signer == nil || m.Signer.KeySHA256 != KeyID(trust)) {
		return nil, &SignatureMismatch{Reason: fmt.Sprintf("bundle %s: the trust key signed a manifest that does not name it", m.BundleID)}
	}
	sum := sha256.Sum256(text)
	return &Bundle{Dir: dir, Manifest: m, Checked: trust != nil, ManifestSHA256: hex.EncodeToString(sum[:]), groups: map[string]*groupIndex{}, shards: map[string]*classShard{}, answers: map[string]memo{}}, nil
}

// checkSignature checks the signature beside a manifest's bytes with the trust
// key. When it does not hold, the manifest is read only to say why: unsigned,
// or signed by another key. Nothing it says is trusted.
func checkSignature(dir string, text []byte, trust *ecdsa.PublicKey) error {
	name := filepath.Base(dir)
	signature, err := os.ReadFile(filepath.Join(dir, SignatureFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &SignatureMismatch{Reason: fmt.Sprintf("bundle %s has no %s: it is unsigned, and a trust key was named", name, SignatureFile)}
	case err != nil:
		return err
	case Verify(trust, text, signature):
		return nil
	}
	if m, err := parseManifest(text); err == nil && m.Signer != nil && m.Signer.KeySHA256 != KeyID(trust) {
		return &SignatureMismatch{Reason: fmt.Sprintf("bundle %s was signed by key sha256:%s, not by the trust key sha256:%s", name, short(m.Signer.KeySHA256), short(KeyID(trust)))}
	}
	return &SignatureMismatch{Reason: fmt.Sprintf("bundle %s: %s does not hold the trust key's signature of %s", name, SignatureFile, ManifestFile)}
}

func short(id string) string { return id[:min(len(id), 8)] }

// Signed says the manifest names a signer, whether or not it was checked.
func (b *Bundle) Signed() bool { return b.Manifest.Signer != nil }

// ShardMismatch is a shard whose bytes are not the ones the manifest states.
type ShardMismatch struct {
	Path   string
	Reason string
}

func (e *ShardMismatch) Error() string {
	return fmt.Sprintf("shard %s does not match the manifest: %s", e.Path, e.Reason)
}

// openChecked opens a shard after checking its bytes, its SHA-256, its
// columns and its row count against the manifest. The shard's bytes are held,
// compressed, and its rows are read only as a reader asks for them.
func (b *Bundle) openChecked(shard Shard, schema *parquet.Schema) (*parquet.File, error) {
	data, err := os.ReadFile(filepath.Join(b.Dir, filepath.FromSlash(shard.Path)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &ShardMismatch{Path: shard.Path, Reason: "the file is not there"}
	}
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != shard.Bytes {
		return nil, &ShardMismatch{Path: shard.Path, Reason: fmt.Sprintf("%d bytes, and the manifest states %d", len(data), shard.Bytes)}
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != shard.SHA256 {
		return nil, &ShardMismatch{Path: shard.Path, Reason: fmt.Sprintf("sha256 %s, and the manifest states %s", got, shard.SHA256)}
	}
	file, err := openParquet(data, schema)
	if err != nil {
		return nil, &ShardMismatch{Path: shard.Path, Reason: err.Error()}
	}
	if file.NumRows() != shard.Rows {
		return nil, &ShardMismatch{Path: shard.Path, Reason: fmt.Sprintf("%d rows, and the manifest states %d", file.NumRows(), shard.Rows)}
	}
	return file, nil
}

// Verify checks every shard against the manifest, offline, and gives one
// error for each shard that does not match, in the manifest's order. Beyond
// the bytes it reads every row, a row group at a time: an attribute table's
// ids are its places and its sets in order, and a class shard's rows name a
// set the table holds, in order of that id.
func (b *Bundle) Verify() []error {
	var problems []error
	sets := map[string]int64{}
	for _, shard := range b.Manifest.Shards {
		if shard.Class == AttributesClass {
			sets[path.Dir(shard.Path)] = shard.Rows
		}
	}
	for _, shard := range b.Manifest.Shards {
		var err error
		if shard.Class == AttributesClass {
			var table *parquet.File
			if table, err = b.openChecked(shard, tableSchema); err == nil {
				err = eachSet(table, func(*AttributeSet) error { return nil })
			}
		} else {
			var file *parquet.File
			if file, err = b.openChecked(shard, rowSchema); err == nil {
				err = checkOrder(file, sets[path.Dir(shard.Path)])
			}
		}
		var mismatch *ShardMismatch
		if err != nil && !errors.As(err, &mismatch) {
			err = &ShardMismatch{Path: shard.Path, Reason: err.Error()}
		}
		if err != nil {
			problems = append(problems, err)
		}
	}
	return problems
}

// checkOrder reads a class shard's rows a batch at a time and refuses a row
// whose set the table does not hold or that comes before the row above it.
func checkOrder(file *parquet.File, sets int64) (err error) {
	defer refusePanic(&err)
	reader := parquet.NewGenericReader[Row](file)
	defer reader.Close()
	batch := make([]Row, 512)
	last := int64(-1)
	for {
		n, err := reader.Read(batch)
		for i := range batch[:n] {
			row := &batch[i]
			if row.AttrSetId < 0 || row.AttrSetId >= sets {
				return fmt.Errorf("price %s names attribute set %d, and the table holds %d", row.SkuPriceId, row.AttrSetId, sets)
			}
			if row.AttrSetId < last {
				return fmt.Errorf("price %s is out of order", row.SkuPriceId)
			}
			last = row.AttrSetId
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
