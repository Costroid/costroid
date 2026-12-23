// Package mappings holds the mapping files the estimate ships with: one
// directory per provider, with its schema.json and one file per resource type,
// the list of the providers that make nothing in a cloud, and the settings that
// give the same for less.
package mappings

import "embed"

// Files are the mapping files.
//
//go:embed aws azure google logical.yaml cheaper.yaml
var Files embed.FS
