package focusfile

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
)

// Node is the machine that the room a change asks for is priced on: the one the
// team names for a cluster. The room is that machine's price by the share of it
// that the change takes. No charge is made for room, so no total, no limit and
// no row holds its price.
type Node struct {
	// Type is what the provider calls the machine, such as m7g.xlarge, and
	// empty where the team states a machine of its own by its size.
	Type   string `json:"type,omitempty"`
	Region string `json:"region,omitempty"`
	// CPU is in thousandths of a vCPU and Memory in bytes, as in Requests.
	CPU    int64 `json:"cpu_millis,omitempty"`
	Memory int64 `json:"memory_bytes,omitempty"`
	// Cost is what the machine costs in Month, such as 2026-12, in Currency.
	Cost     string `json:"cost,omitempty"`
	Currency string `json:"currency,omitempty"`
	Month    string `json:"month,omitempty"`
	// Stated says that the team states the price, and no price list does.
	Stated bool `json:"price_stated,omitempty"`
	// Unpriced says why the room has no price, and then no size and no cost is
	// stated: a key of nodeRefusals.
	Unpriced string `json:"unpriced,omitempty"`
}

// Why the room on a node has no price.
const (
	NodeUnread  = "price_not_read"
	NodeUnknown = "size_not_known"
	NodeNoPrice = "no_price"
	NodeDevices = "holds_devices"
)

// nodeWithheld is no note's word: a comment that withholds amounts says it.
const nodeWithheld = "withheld"

// nodeRefusals are the sentences of a node without a price, each for its type
// and its region.
var nodeRefusals = map[string]string{
	NodeUnread:  "The room has no price here: the price of %s in %s could not be read, as the job log says.",
	NodeUnknown: "The room has no price here: Costroid does not know how many vCPUs and how much memory %s in %s has. State vcpu and memory_gib beside its type in costroid.yml.",
	NodeNoPrice: "The room has no price here: the price list has none for %s in %s. Name another type under node in costroid.yml, or state price_per_hour, vcpu and memory_gib.",
	NodeDevices: "The room has no price here: %s in %s holds GPUs or other accelerators, and what a pod asks for in CPU and memory says little of such a node.",
}

var (
	nodeType   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]{0,62}$`)
	nodeRegion = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
)

// IsNodeType and IsNodeRegion say that a text can be a node's type or region.
func IsNodeType(text string) bool   { return nodeType.MatchString(text) }
func IsNodeRegion(text string) bool { return nodeRegion.MatchString(text) }

const nodeMonth = "2006-01"

func (n *Node) check() bool {
	if n == nil {
		return true
	}
	if n.Type != "" && !IsNodeType(n.Type) || n.Region != "" && !IsNodeRegion(n.Region) {
		return false
	}
	if n.Unpriced != "" {
		return nodeRefusals[n.Unpriced] != "" && *n == Node{Type: n.Type, Region: n.Region, Unpriced: n.Unpriced} && n.Type != "" && n.Region != ""
	}
	cost, err := decimal.Parse(n.Cost)
	_, month := time.Parse(nodeMonth, n.Month)
	return err == nil && cost.Sign() > 0 && month == nil && currencyCode.MatchString(n.Currency) &&
		n.CPU > 0 && n.CPU <= maxRequest && n.Memory > 0 && n.Memory <= maxRequest && (n.Stated || n.Type != "" && n.Region != "")
}

// priced is the node where it has a price, and nil where it has none.
func (n *Node) priced() *Node {
	if n == nil || n.Unpriced != "" {
		return nil
	}
	return n
}

// share is what so much of the whole machine costs in the month.
func (n *Node) share(part, whole int64) decimal.Decimal {
	return decimal.MustParse(n.Cost).Mul(decimal.FromInt(part)).Quo(decimal.FromInt(whole), 6)
}

// money is an amount without its sign, to the cent.
func (n *Node) money(amount decimal.Decimal) string {
	cents := size(amount).Round(2)
	if cents.Sign() == 0 {
		return "under " + n.Currency + " 0.01"
	}
	return n.Currency + " " + cents.Fixed(2)
}

func size(amount decimal.Decimal) decimal.Decimal {
	if amount.Sign() < 0 {
		return decimal.Decimal{}.Sub(amount)
	}
	return amount
}

// room is what a change of the requests is worth on the node: where its nodes
// run out of CPU first, and where they run out of memory first.
type room struct{ cpu, memory decimal.Decimal }

func (n *Node) room(c RequestChange) room {
	return room{n.share(c.After.CPU-c.Before.CPU, n.CPU), n.share(c.After.Memory-c.Before.Memory, n.Memory)}
}

// apart says that the room goes up by one measure and down by the other. The
// two are then never one range, which would read as one cost or one saving.
func (r room) apart() bool { return r.cpu.Sign()*r.memory.Sign() < 0 }

// ranges says that said states the two as a range, which does not tell which end
// is which.
func (n *Node) ranges(r room) bool {
	return !r.apart() && r.cpu.Sign() != 0 && r.memory.Sign() != 0 && n.money(r.cpu) != n.money(r.memory)
}

// said is the room's worth for a sentence, after what the change asks for. The
// word room is its basis: it tells the amount from a cost.
func (n *Node) said(c RequestChange) string {
	const lead = ", room worth "
	of := n.room(c)
	if of.apart() {
		return fmt.Sprintf("%s%s a month where nodes run out of CPU first and %s where they run out of memory first", lead, n.moved(of.cpu), n.moved(of.memory))
	}
	low, high := size(of.cpu), size(of.memory)
	if low.Cmp(high) > 0 {
		low, high = high, low
	}
	switch {
	case high.Sign() == 0:
		return ""
	case n.money(low) == n.money(high), low.Sign() == 0 && strings.HasPrefix(n.money(high), "under "):
		return lead + n.money(high) + " a month"
	case low.Sign() == 0:
		return lead + "at most " + n.money(high) + " a month"
	}
	return lead + n.money(low) + " to " + n.money(high) + " a month"
}

func (n *Node) moved(amount decimal.Decimal) string {
	if amount.Sign() < 0 {
		return n.money(amount) + " less"
	}
	return n.money(amount) + " more"
}

// name is the machine in words. code writes a name as code.
func (n *Node) name(code func(string) string) string {
	switch {
	case n.Type == "":
		return "the node that " + code("costroid.yml") + " describes"
	case n.Region == "":
		return code(n.Type)
	}
	return code(n.Type) + " in " + n.Region
}

// roomLine says what the price of the room stands on, or why there is none, and
// is empty where no node is named for what the change asks for.
func (d Deployment) roomLine(code func(string) string) string {
	settings := code("costroid.yml")
	switch {
	case d.Node == nil || !d.AsksCluster():
		return ""
	case d.Node.Unpriced == nodeWithheld:
		return "The worth of the room is withheld with the amounts."
	case d.Node.Unpriced != "":
		return strings.ReplaceAll(fmt.Sprintf(nodeRefusals[d.Node.Unpriced], code(d.Node.Type), d.Node.Region), "costroid.yml", settings)
	}
	n := d.Node
	from := "on demand at list price"
	if n.Stated {
		from = "at the price " + settings + " states"
	}
	month, _ := time.Parse(nodeMonth, n.Month)
	whole := Requests{CPU: n.CPU, Memory: n.Memory}.amounts()
	said := fmt.Sprintf("The room is priced on %s, %s: %s and %s for %s in %s.", n.name(code), from, whole[0], whole[1], n.money(decimal.MustParse(n.Cost)), month.Format("January 2006"))
	least, most := n.room(d.Least), n.room(d.Most)
	if n.ranges(least) {
		said += fmt.Sprintf(" The room is worth %s where nodes run out of CPU first, and %s where they run out of memory first.", n.money(least.cpu), n.money(least.memory))
	}
	if n.ranges(most) && (!n.ranges(least) || most.cpu.Cmp(most.memory) != least.cpu.Cmp(least.memory)) {
		said += fmt.Sprintf(" Scaled out, it is worth %s where nodes run out of CPU first, and %s where they run out of memory first.", n.money(most.cpu), n.money(most.memory))
	}
	if d.EachNode.Said() != "" {
		said += " What it asks for on each node is not in this price."
	}
	if d.movesDevices() {
		said += " Devices such as GPUs are not in this price."
	}
	return said + " It is no charge of its own, so no total and no limit holds it."
}

func (d Deployment) movesDevices() bool {
	for _, c := range []RequestChange{d.Least, d.Most} {
		if !(Requests{Devices: c.Before.Devices}).Equal(Requests{Devices: c.After.Devices}) {
			return true
		}
	}
	return false
}
