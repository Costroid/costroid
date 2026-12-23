package focusfile

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxProject bounds the name of a project in characters. A longer one keeps
// its first keptProject and ends in "...#" and 12 digits of a digest, as a
// long address does.
const (
	maxProject  = 64
	keptProject = 48
)

var (
	projectName    = regexp.MustCompile(`^[A-Za-z0-9 .,:()'=_/+?#\[\]"-]{1,64}$`)
	outsideProject = regexp.MustCompile(`[^A-Za-z0-9 .,:()'=_/+?#\[\]"-]`)
)

// ProjectName is the name of a project as rows and notes write it. No name is
// refused, because a name is no reason for a plan to go without its price: a
// character a comment cannot show becomes a question mark, and a long name is
// cut. A name of spaces alone is none.
func ProjectName(given string) string {
	given = strings.TrimSpace(given)
	name := outsideProject.ReplaceAllLiteralString(given, "?")
	if utf8.RuneCountInString(name) <= maxProject {
		return name
	}
	digest := sha256.Sum256([]byte(given))
	return name[:keptProject] + "...#" + hex.EncodeToString(digest[:])[:12]
}

// IsProjectName says whether a text is one ProjectName writes.
func IsProjectName(text string) bool {
	return projectName.MatchString(text) && strings.TrimSpace(text) == text
}
