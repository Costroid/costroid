package tffiles

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// Reads names what a plan of the directory reads beside the directory itself:
// the modules of the repository that it calls, the files and directories that
// their configuration names by a path, and what a link in any of them leads
// to. Each is a path from root, with slashes. whole is false where a file could
// not be read, so the plan may read more than that.
func Reads(root, directory string) (paths []string, whole bool) {
	r := newNeedsReader(root, directory)
	r.named = map[string]bool{}
	r.module(r.plan, 0)
	for module := range r.seen {
		if module != r.plan {
			paths = append(paths, r.within(module)...)
		}
		r.links(module)
	}
	for path := range r.named {
		paths = append(paths, r.within(path)...)
	}
	return paths, !r.needs.Unread
}

// Holds says whether a directory holds a file that Terraform or OpenTofu reads.
func Holds(directory string) bool {
	names, err := planned(directory)
	return err == nil && len(names) > 0
}

// within is a path from the root, or nothing for one that lies outside it.
func (r *needsReader) within(path string) []string {
	from, err := filepath.Rel(r.root, path)
	if err != nil || !filepath.IsLocal(from) {
		return nil
	}
	return []string{filepath.ToSlash(from)}
}

// links names what the links under a directory lead to.
func (r *needsReader) links(directory string) {
	// A directory that cannot be read holds no link to follow.
	_ = filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return fs.SkipDir
		case entry.IsDir() && path != directory && strings.HasPrefix(entry.Name(), "."):
			return fs.SkipDir
		case entry.Type()&fs.ModeSymlink != 0:
			if to, err := filepath.EvalSymlinks(path); err == nil {
				r.named[to] = true
			}
		}
		return nil
	})
}

// paths names the files and directories that the expressions of a module name.
// Terraform takes a path as it stands from the directory it runs in, and one
// that starts with path.module from the module's own.
func (r *needsReader) paths(module string, body *hclsyntax.Body) {
	sources := map[hclsyntax.Expression]bool{}
	for _, block := range body.Blocks {
		if source := block.Body.Attributes["source"]; block.Type == "module" && source != nil {
			sources[source.Expr] = true
		}
	}
	_ = hclsyntax.VisitAll(body, func(node hclsyntax.Node) hcl.Diagnostics {
		text, ok := node.(*hclsyntax.TemplateExpr)
		if !ok || len(text.Parts) == 0 || sources[text] {
			return nil
		}
		from, parts := r.plan, text.Parts
		if of, ok := parts[0].(*hclsyntax.ScopeTraversalExpr); ok && of.Traversal.RootName() == "path" && len(of.Traversal) == 2 {
			if name, ok := of.Traversal[1].(hcl.TraverseAttr); ok && name.Name == "module" {
				from = module
			}
			parts = parts[1:]
		}
		path := ""
		if len(parts) > 0 {
			literal, ok := parts[0].(*hclsyntax.LiteralValueExpr)
			if !ok || literal.Val.Type() != cty.String {
				return nil
			}
			path = literal.Val.AsString()
		}
		if len(parts) == len(text.Parts) && !strings.HasPrefix(path, "../") {
			return nil
		}
		if len(parts) > 1 {
			// The rest is known in the plan alone, so all beside it counts.
			path = path[:strings.LastIndex(path, "/")+1]
		}
		path = filepath.Join(from, filepath.FromSlash(path))
		if _, err := os.Lstat(path); err == nil && path != from {
			r.named[path] = true
		}
		return nil
	})
}
