// Package tffiles reads from the .tf files of a directory what a Terraform
// plan of it needs, and which files it reads.
//
// It parses the files with HashiCorp's own parser and evaluates nothing but
// constants. A pull request writes these files, so each is bounded in size and
// depth, and one that cannot be read ends nothing.
package tffiles

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	ctyjson "github.com/zclconf/go-cty/cty/json"
)

const (
	// maxFile bounds a file, maxFiles the files read of one directory with its
	// modules, and maxDepth how deep modules call each other.
	maxFile  = 1 << 20
	maxFiles = 5000
	maxDepth = 32
	// maxNested bounds the brackets inside each other, and maxChained the
	// operators of the expressions that are open at one place. The parser and
	// what walks its tree call themselves on each.
	maxNested  = 200
	maxChained = 2000
	// maxLoop bounds the expression whose for is worked out, in bytes.
	maxLoop = 4 << 10
	// maxExponent bounds a number, which is written out in full.
	maxExponent = 2000
)

var (
	errNotFile = errors.New("it is a link or no file")
	errTooBig  = fmt.Errorf("it is over %d MiB", maxFile>>20)
	errNotHCL  = errors.New("it is not HCL")
	errJSON    = errors.New("it is JSON, and only HCL is read")
	errNested  = errors.New("it nests too deep")
	errNumber  = errors.New("it holds a number that is too large")
)

// readFile reads a file of at most maxFile bytes. A link or a pipe is not
// opened.
func readFile(path string) ([]byte, error) {
	if held, err := os.Lstat(path); err != nil {
		return nil, reasonOf(err)
	} else if !held.Mode().IsRegular() {
		return nil, errNotFile
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, reasonOf(err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	switch {
	case err != nil:
		return nil, reasonOf(err)
	case len(data) > maxFile:
		return nil, errTooBig
	}
	return data, nil
}

// reasonOf is an error without the path it names.
func reasonOf(err error) error {
	var of *fs.PathError
	if errors.As(err, &of) {
		return of.Err
	}
	return err
}

// parseFile parses one file, once its tokens show that it is not too deep, and
// answers its size.
func parseFile(path string) (*hclsyntax.Body, int, error) {
	if strings.HasSuffix(path, ".json") {
		return nil, 0, errJSON
	}
	data, err := readFile(path)
	if err != nil {
		return nil, 0, err
	}
	start := hcl.Pos{Line: 1, Column: 1}
	tokens, diagnostics := hclsyntax.LexConfig(data, "", start)
	if diagnostics.HasErrors() {
		return nil, 0, errNotHCL
	}
	if err := bounded(tokens); err != nil {
		return nil, 0, err
	}
	file, diagnostics := hclsyntax.ParseConfig(data, "", start)
	if diagnostics.HasErrors() {
		return nil, 0, errNotHCL
	}
	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil, 0, errNotHCL
	}
	return body, len(data), nil
}

// bounded refuses a file on which the parser would go too deep. It counts the
// operators of each open bracket apart, since a comma, and a line's end outside
// of them, ends an expression.
func bounded(tokens hclsyntax.Tokens) error {
	type level struct {
		opened  hclsyntax.TokenType
		chained int
	}
	open, chained := []level{{opened: hclsyntax.TokenOBrace}}, 0
	for _, token := range tokens {
		last := &open[len(open)-1]
		opens, closes, chains := false, false, false
		switch token.Type {
		case hclsyntax.TokenOBrace, hclsyntax.TokenOParen, hclsyntax.TokenTemplateInterp, hclsyntax.TokenOQuote, hclsyntax.TokenOHeredoc:
			opens = true
		case hclsyntax.TokenOBrack, hclsyntax.TokenTemplateControl:
			// An index follows what it is of, and an if of a template holds
			// what follows it.
			opens, chains = true, true
		case hclsyntax.TokenCBrace, hclsyntax.TokenCBrack, hclsyntax.TokenCParen, hclsyntax.TokenTemplateSeqEnd, hclsyntax.TokenCQuote, hclsyntax.TokenCHeredoc:
			closes = true
		case hclsyntax.TokenComma:
			chained, last.chained = chained-last.chained, 0
		case hclsyntax.TokenNewline, hclsyntax.TokenComment:
			// A comment to the end of a line holds that end.
			if last.opened == hclsyntax.TokenOBrace && bytes.HasSuffix(token.Bytes, []byte("\n")) {
				chained, last.chained = chained-last.chained, 0
			}
		case hclsyntax.TokenNumberLit:
			if _, exponent, found := bytes.Cut(bytes.ToLower(token.Bytes), []byte("e")); found && len(bytes.TrimLeft(exponent, "+-0")) > 3 {
				return errNumber
			}
		case hclsyntax.TokenIdent, hclsyntax.TokenStringLit, hclsyntax.TokenQuotedLit, hclsyntax.TokenEqual, hclsyntax.TokenEOF:
		default:
			chains = true
		}
		if chains {
			last.chained++
			chained++
		}
		if opens {
			open = append(open, level{opened: token.Type})
		}
		if closes && len(open) > 1 {
			chained -= last.chained
			open = open[:len(open)-1]
		}
		if len(open) > maxNested || chained > maxChained {
			return errNested
		}
	}
	return nil
}

// providerNamed reads a provider's name and alias, written as aws.east or as
// "aws.east".
func providerNamed(e hclsyntax.Expression) (string, bool) {
	if key, ok := e.(*hclsyntax.ObjectConsKeyExpr); ok {
		e = key.Wrapped
	}
	if value, ok := constant(e); ok {
		var text string
		return text, json.Unmarshal(value, &text) == nil && text != ""
	}
	traversal, ok := e.(*hclsyntax.ScopeTraversalExpr)
	if !ok {
		return "", false
	}
	var names []string
	for _, step := range traversal.Traversal {
		switch step := step.(type) {
		case hcl.TraverseRoot:
			names = append(names, step.Name)
		case hcl.TraverseAttr:
			names = append(names, step.Name)
		default:
			return "", false
		}
	}
	return strings.Join(names, "."), len(names) > 0
}

// constant works out an expression that refers to nothing. One with a for
// inside another, or with a long one, is left as it is: its work grows with
// their product.
func constant(e hclsyntax.Expression) (json.RawMessage, bool) {
	if len(e.Variables()) > 0 {
		return nil, false
	}
	loops := 0
	_ = hclsyntax.VisitAll(e, func(node hclsyntax.Node) hcl.Diagnostics {
		if _, loop := node.(*hclsyntax.ForExpr); loop {
			loops++
		}
		return nil
	})
	if at := e.Range(); loops > 1 || loops == 1 && at.End.Byte-at.Start.Byte > maxLoop {
		return nil, false
	}
	value, diagnostics := e.Value(nil)
	if diagnostics.HasErrors() || !value.IsWhollyKnown() {
		return nil, false
	}
	small := true
	_ = cty.Walk(value, func(_ cty.Path, part cty.Value) (bool, error) {
		if part.Type() == cty.Number && !part.IsNull() {
			exponent := part.AsBigFloat().MantExp(nil)
			small = small && exponent < maxExponent && exponent > -maxExponent
		}
		return true, nil
	})
	if !small {
		return nil, false
	}
	encoded, err := ctyjson.Marshal(value, value.Type())
	return encoded, err == nil
}
