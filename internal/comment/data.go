package comment

import (
	"regexp"

	"github.com/Costroid/costroid/internal/focus"
)

// maxDataLength caps any string that came from the pull request.
const maxDataLength = focus.MaxDataLength

// notShown stands in for a string that failed the allowlist. The whole string
// is replaced, because a partly cleaned string can still mean something.
const notShown Data = "not-shown"

var dataPattern = focus.DataPattern

// Data is a string that originated in the pull request. Clean is the only way
// to make one from untrusted text, and the allowlist holds no character that
// can close a code span, open a tag or start a mention.
type Data string

// Clean returns text when it passes the allowlist and the length cap.
func Clean(text string) Data {
	if len(text) > maxDataLength || !dataPattern.MatchString(text) {
		return notShown
	}
	return Data(text)
}

// maxAddressLength caps a resource's address, which its module, its name and
// its instance key make longer than any other name.
const maxAddressLength = 256

// addressPattern is dataPattern with the instance keys Terraform writes, as
// aws_nat_gateway.main[0] and module.edge["eu"].aws_lb.web: a number, or a
// quoted text of the allowlist's characters and spaces. A longer address ends
// in the digest that tells it from another. A bracket, a quote and a number
// sign inside a code span close nothing and open no tag, link or mention. An
// object of Kubernetes has its kind and a space in front, as Deployment shop/web.
var addressPattern = regexp.MustCompile(`^(?:[A-Z][A-Za-z0-9]* )?[A-Za-z0-9][A-Za-z0-9._:/+-]*(?:\[(?:[0-9]+|"[A-Za-z0-9._:/+ -]+")\][A-Za-z0-9._:/+-]*)*(?:\.\.\.#[0-9a-f]{12})?$`)

// cleanAddress is the address of a resource, or the words an estimator names
// one by, when it passes the allowlist.
func cleanAddress(text string) Data {
	if len(text) <= maxAddressLength && addressPattern.MatchString(text) {
		return Data(text)
	}
	return cleanWords(text)
}

// Code renders the string as a Markdown code span, so it never renders as
// Markdown or HTML.
func (d Data) Code() string {
	return "`" + string(d) + "`"
}
