// Package mappings holds the mapping files the estimate ships with: one
// directory per provider, with its schema.json and one file per resource type.
package mappings

import "embed"

// Files are the mapping files.
//
//go:embed aws azure google
var Files embed.FS
