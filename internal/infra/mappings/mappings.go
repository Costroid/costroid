// Package mappings holds the mapping files the estimate ships with: one
// directory per provider, with its schema.json and one file per resource type,
// the lists of the providers and the Kubernetes types that make nothing in a
// cloud, the reasons for types that no plan tells the cost of, the settings that give
// the same for less, the charges a free resource ends, and those that outlast a
// resource.
package mappings

import "embed"

// Files are the mapping files.
//
//go:embed aws azure google logical.yaml cheaper.yaml avoidable.yaml left.yaml kubernetes.yaml named.yaml
var Files embed.FS
