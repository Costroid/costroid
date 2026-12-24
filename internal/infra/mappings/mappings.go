// Package mappings holds the mapping files the estimate ships with: one
// directory per provider, with its schema.json and one file per resource type,
// the list of the providers that make nothing in a cloud, the settings that give
// the same for less, the charges a free resource ends, and those that outlast a
// resource.
package mappings

import "embed"

// Files are the mapping files.
//
//go:embed aws azure google logical.yaml cheaper.yaml avoidable.yaml left.yaml
var Files embed.FS
