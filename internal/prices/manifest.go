package prices

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
)

// Schema names the bundle format a manifest describes.
const Schema = "costroid.price-bundle/v1"

// Manifest says what a bundle holds and where each price came from. Its
// fields keep the order below, so the same bundle gives the same bytes.
type Manifest struct {
	Schema          string    `json:"schema"`
	BundleID        string    `json:"bundle_id"`
	Focus           Focus     `json:"focus"`
	Generator       Generator `json:"generator"`
	BuiltAt         string    `json:"built_at"`
	PricingCurrency string    `json:"pricing_currency"`
	Request         Request   `json:"request"`
	Sources         []Source  `json:"sources"`
	// Absent lists each service and region asked for that the provider
	// publishes no price list for.
	Absent []Absent `json:"absent"`
	Shards []Shard  `json:"shards"`
	// Signer is null when the bundle is unsigned.
	Signer *Signer `json:"signer"`
}

// Focus names the FOCUS dataset the rows follow. SkuPrice is a preview in
// FOCUS 1.5.
type Focus struct {
	Version string `json:"version"`
	Dataset string `json:"dataset"`
	Status  string `json:"status"`
}

// TheFocus is the dataset every shard of this format holds.
var TheFocus = Focus{Version: "1.5", Dataset: "SkuPrice", Status: "preview"}

// Generator is the build of Costroid that wrote the bundle.
type Generator struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

// Request is what the build was asked for.
type Request struct {
	Provider string   `json:"provider"`
	Services []string `json:"services"`
	Regions  []string `json:"regions"`
	Classes  []string `json:"classes"`
}

// Source is one price list file the build read.
type Source struct {
	URL             string `json:"url"`
	Service         string `json:"service"`
	Region          string `json:"region"`
	Version         string `json:"version"`
	PublicationDate string `json:"publication_date"`
	ETag            string `json:"etag"`
	LastModified    string `json:"last_modified"`
	Bytes           int64  `json:"bytes"`
	SHA256          string `json:"sha256"`
	RetrievedAt     string `json:"retrieved_at"`
	// Disclaimer is the provider's text that the file carries.
	Disclaimer string `json:"disclaimer"`
	// DuplicateRows counts the rows that repeat an earlier row of the file
	// byte for byte, which the build kept once.
	DuplicateRows int64 `json:"duplicate_rows"`
}

// Absent is a service and region the provider has no price list for, and the
// index that said so.
type Absent struct {
	Service     string `json:"service"`
	Region      string `json:"region"`
	RegionIndex string `json:"region_index"`
}

// Shard is one Parquet file of the bundle.
type Shard struct {
	Path      string `json:"path"`
	MediaType string `json:"media_type"`
	Bytes     int64  `json:"bytes"`
	Rows      int64  `json:"rows"`
	SHA256    string `json:"sha256"`
	Provider  string `json:"provider"`
	Service   string `json:"service"`
	Region    string `json:"region"`
	Class     string `json:"class"`
	Source    string `json:"source"`
}

// Signer names the key that signed the manifest.
type Signer struct {
	Algorithm string `json:"algorithm"`
	KeySHA256 string `json:"key_sha256"`
}

// ShardPath is where a shard of one provider, service, region and charge
// class sits in its bundle.
func ShardPath(provider, service, region, class string) string {
	return path.Join(provider, service, region, class+".parquet")
}

// bundleID names a bundle by its shards alone: the same prices give the same
// id, whenever they were read.
func bundleID(shards []Shard) string {
	digest := sha256.New()
	for _, shard := range shards {
		fmt.Fprintf(digest, "%s %s\n", shard.Path, shard.SHA256)
	}
	return hex.EncodeToString(digest.Sum(nil))[:16]
}

// Marshal writes the manifest as it is stored: two-space indent and one
// newline at the end.
func (m *Manifest) Marshal() ([]byte, error) {
	text, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(text, '\n'), nil
}

// parseManifest reads a manifest and refuses one this build cannot trust the
// shape of.
func parseManifest(text []byte) (*Manifest, error) {
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	var m Manifest
	if err := decoder.Decode(&m); err != nil {
		return nil, fmt.Errorf("not a price bundle manifest: %w", err)
	}
	if m.Schema != Schema {
		return nil, fmt.Errorf("a manifest of %q, and this build reads %s", m.Schema, Schema)
	}
	if m.PricingCurrency != currencyUSD {
		return nil, fmt.Errorf("a manifest in %q, and bundles hold USD list prices", m.PricingCurrency)
	}
	seen := map[string]bool{}
	for _, shard := range m.Shards {
		clean := path.Clean(shard.Path)
		if clean != shard.Path || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") || seen[clean] {
			return nil, fmt.Errorf("the manifest names the shard %q, which is not a path inside the bundle", shard.Path)
		}
		if shard.Path != ShardPath(shard.Provider, shard.Service, shard.Region, shard.Class) {
			return nil, fmt.Errorf("the manifest names the shard %q under another provider, service, region or class", shard.Path)
		}
		seen[clean] = true
	}
	if !slices.IsSortedFunc(m.Shards, func(a, b Shard) int { return strings.Compare(a.Path, b.Path) }) {
		return nil, fmt.Errorf("the manifest lists its shards out of order")
	}
	if want := bundleID(m.Shards); m.BundleID != want {
		return nil, fmt.Errorf("the manifest's bundle_id is %s, and its shards make it %s", m.BundleID, want)
	}
	return &m, nil
}
