package receipt

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"
)

// Posted is a comment the pull request's author posted that opens with
// Marker, as the host states it.
type Posted struct {
	ID        int64
	Body      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Edit is a comment as its last edit left it: the body, when it was edited,
// and whether the host names the comment's own author as the one who did.
type Edit struct {
	Body     string
	At       time.Time
	ByAuthor bool
}

// Refusal is why a report read none of a receipt's sessions. The list is
// closed, and each value is the machine block's.
type Refusal string

// The refusals.
const (
	// Edited is a comment that another account than its author edited last,
	// or whose last editor the host does not name.
	Edited Refusal = "receipt_edited"
	// OtherBranch is a receipt for another branch than the pull request's.
	OtherBranch Refusal = "receipt_other_branch"
	// Invalid is a comment that is not a valid receipt.
	Invalid Refusal = "receipt_invalid"
	// Off is a receipt costroid.yml on the base branch turns off.
	Off Refusal = "receipts_off"
)

// Reading is the receipt that decides: the newest the pull request's author
// posted, read or refused.
type Reading struct {
	Comment Posted
	// Stated is when the comment took the body read: its creation, or its
	// last edit.
	Stated time.Time
	// SHA256 is the digest of the comment's body, byte for byte, as the host
	// returned it.
	SHA256 string
	// Receipt is the receipt read, the zero value when it was refused.
	Receipt Receipt
	// Refused is why none of its sessions was read, empty when they were.
	Refused Refusal
}

// Newest reads the newest of the comments the pull request's author posted
// with the marker, and is false when there is none. Only that comment
// decides: an older one is never read in its place. allowed is false when
// costroid.yml on the base branch turns receipts off, and branch is the pull
// request's head branch. edited asks the host for the last edit of a comment
// that was changed after it was posted. Its body is the one read, so the
// editor the host names is the one who wrote what is read.
func Newest(posted []Posted, branch string, allowed bool, edited func(Posted) Edit) (Reading, bool) {
	if len(posted) == 0 {
		return Reading{}, false
	}
	newest := slices.MaxFunc(posted, func(a, b Posted) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	reading := Reading{Comment: newest, Stated: newest.CreatedAt}
	if !allowed {
		reading.SHA256, reading.Refused = digest(newest.Body), Off
		return reading, true
	}
	if !newest.UpdatedAt.Equal(newest.CreatedAt) {
		last := edited(newest)
		if !last.ByAuthor {
			reading.SHA256, reading.Refused = digest(newest.Body), Edited
			return reading, true
		}
		reading.Comment.Body, reading.Stated = last.Body, last.At
	}
	reading.SHA256 = digest(reading.Comment.Body)
	parsed, err := Parse(reading.Comment.Body)
	switch {
	case err != nil:
		reading.Refused = Invalid
	case parsed.Branch != branch:
		reading.Refused = OtherBranch
	default:
		reading.Receipt = parsed
	}
	return reading, true
}

func digest(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}
