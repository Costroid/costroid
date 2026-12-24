package focusfile

import (
	"strings"
	"testing"
)

const gib = 1 << 30

// onNode is a change of what the pods ask for, in thousandths of a vCPU and in
// bytes.
func onNode(cpu, memory, most, mostMemory int64) Deployment {
	base := Requests{CPU: 100_000, Memory: 400 * gib}
	to := func(cpu, memory int64) RequestChange {
		return RequestChange{Before: base, After: Requests{CPU: base.CPU + cpu, Memory: base.Memory + memory}}
	}
	return Deployment{
		Least: to(cpu, memory), Most: to(most, mostMemory),
		Node: &Node{Type: "m7g.xlarge", Region: "eu-central-1", CPU: 4000, Memory: 16 * gib, Cost: "148.80", Currency: "USD", Month: "2026-12"},
	}
}

// TestTheRoomOfAChangeIsPricedOnANode holds each figure to one worked by hand:
// a node of 4 vCPU and 16 GiB at USD 148.80 is USD 37.20 for a vCPU and USD
// 9.30 for a GiB.
func TestTheRoomOfAChangeIsPricedOnANode(t *testing.T) {
	for name, c := range map[string]struct {
		of   Deployment
		want string
	}{
		"more of both": {onNode(4500, 9.75*gib, 6500, 13.75*gib),
			"the change asks the cluster for 4.5 vCPU and 9.75 GiB more, room worth USD 90.68 to USD 167.40 a month. When it is scaled out, it asks for 6.5 vCPU and 13.75 GiB more, room worth USD 127.88 to USD 241.80 a month."},
		"less of both": {onNode(-1000, -8*gib, -1000, -8*gib),
			"the change asks the cluster for 1 vCPU and 8 GiB less, room worth USD 37.20 to USD 74.40 a month."},
		"in the node's own shape": {onNode(1000, 4*gib, 1000, 4*gib),
			"the change asks the cluster for 1 vCPU and 4 GiB more, room worth USD 37.20 a month."},
		"CPU alone": {onNode(500, 0, 500, 0),
			"the change asks the cluster for 0.5 vCPU more, room worth at most USD 18.60 a month."},
		"memory alone, less": {onNode(0, -2*gib, 0, -2*gib),
			"the change asks the cluster for 2 GiB less, room worth at most USD 18.60 a month."},
		"CPU up and memory down": {onNode(2000, -4*gib, 2000, -4*gib),
			"the change asks the cluster for 2 vCPU more and 4 GiB less, room worth USD 74.40 more a month where nodes run out of CPU first and USD 37.20 less where they run out of memory first."},
		"nothing but the most": {onNode(0, 0, 1000, 0),
			"the change asks the cluster for as much as before. When it is scaled out, it asks for 1 vCPU more, room worth at most USD 37.20 a month."},
		"CPU alone, under a cent": {Deployment{Least: RequestChange{After: Requests{CPU: 1}}, Most: RequestChange{After: Requests{CPU: 1}},
			Node: &Node{Type: "t4g.nano", Region: "eu-central-1", CPU: 2000, Memory: gib / 2, Cost: "3", Currency: "USD", Month: "2026-12"}},
			"the change asks the cluster for 0.001 vCPU more, room worth under USD 0.01 a month."},
		"under a cent": {onNode(1, 1<<10, 1, 1<<10),
			"the change asks the cluster for 0.001 vCPU and 0.001 MiB more, room worth under USD 0.01 to USD 0.04 a month."},
	} {
		if got := c.of.Claim(); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

// TestRoomThatMovesApartIsNoRange changes CPU and memory every way there is and
// finds no range from an amount more to an amount less.
func TestRoomThatMovesApartIsNoRange(t *testing.T) {
	for _, cpu := range []int64{-3000, -1, 1, 3000} {
		for _, memory := range []int64{-9 * gib, -1 << 20, 1 << 20, 9 * gib} {
			d := onNode(cpu, memory, cpu, memory)
			worth := d.Node.said(d.Least)
			if apart := cpu > 0 != (memory > 0); apart == strings.Contains(worth, " to ") || apart != (strings.Contains(worth, " more ") && strings.Contains(worth, " less ")) {
				t.Errorf("%d and %d: %s", cpu, memory, worth)
			}
		}
	}
}

// TestEachRangeSaysWhichEndIsWhich gives a change whose autoscaler alone moves,
// and one that asks for more CPU at its least and for more memory at its most. A
// range that keeps its order is told once.
func TestEachRangeSaysWhichEndIsWhich(t *testing.T) {
	const least, most = " The room is worth USD ", " Scaled out, it is worth USD "
	for name, c := range map[string]struct {
		of          Deployment
		says, never string
	}{
		"the most alone":     {onNode(0, 0, 2500, 5*gib), most + "93.00 where nodes run out of CPU first, and USD 46.50 where they run out of memory first.", least},
		"the other way":      {onNode(1000, 2*gib, 1000, 8*gib), most + "37.20 where nodes run out of CPU first, and USD 74.40 where they run out of memory first.", ""},
		"in the same order":  {onNode(1000, 2*gib, 2000, 4*gib), least + "37.20 where nodes run out of CPU first, and USD 18.60 where", most},
		"no range in either": {onNode(1000, 4*gib, 2000, 0), "", " where nodes run out"},
	} {
		said := c.of.roomLine(func(name string) string { return name })
		if !strings.Contains(said, c.says) || c.never != "" && strings.Contains(said, c.never) {
			t.Errorf("%s: %s", name, said)
		}
	}
}

func TestTheRoomSaysWhatItsPriceStandsOn(t *testing.T) {
	plain := func(name string) string { return name }
	d := onNode(4500, 9.75*gib, 6500, 13.75*gib)
	want := "The room is priced on m7g.xlarge in eu-central-1, on demand at list price: 4 vCPU and 16 GiB for USD 148.80 in December 2026. The room is worth USD 167.40 where nodes run out of CPU first, and USD 90.68 where they run out of memory first. It is no charge of its own, so no total and no limit holds it."
	if got := d.roomLine(plain); got != want {
		t.Errorf("got %q", got)
	}
	d.Node = &Node{CPU: 64_000, Memory: 512 * gib, Cost: "63240", Currency: "TRY", Month: "2026-12", Stated: true}
	d.EachNode.After.CPU, d.Least.After.Devices = 100, map[string]int64{"nvidia.com/gpu": 1}
	said := d.roomLine(plain)
	for _, want := range []string{"The room is priced on the node that costroid.yml describes, at the price costroid.yml states: 64 vCPU and 512 GiB for TRY 63240.00 in", "What it asks for on each node is not in this price.", "Devices such as GPUs are not in this price."} {
		if !strings.Contains(said, want) {
			t.Errorf("no %q in %s", want, said)
		}
	}
	if d.EachNode, d.Least, d.Most = (RequestChange{}), (RequestChange{}), (RequestChange{}); d.roomLine(plain) != "" {
		t.Error("a change that asks the cluster for nothing says what room is worth")
	}
	d = onNode(1000, 0, 1000, 0)
	d.Node = &Node{Type: "Standard_X1", Region: "westeurope", Unpriced: NodeUnknown}
	if got, want := d.Claim(), d.Unpriced().Claim(); got != want {
		t.Errorf("a node without a price says %s, not %s", got, want)
	}
	if got := d.roomLine(plain); !strings.HasPrefix(got, "The room has no price here: Costroid does not know how many vCPUs and how much memory Standard_X1 in westeurope has.") {
		t.Errorf("got %s", got)
	}
}

func TestANodeIsReadInOneForm(t *testing.T) {
	whole := *onNode(1, 1, 1, 1).Node
	for name, change := range map[string]func(*Node){
		"no size":                 func(n *Node) { n.CPU = 0 },
		"no memory":               func(n *Node) { n.Memory = 0 },
		"a memory past all":       func(n *Node) { n.Memory = maxRequest + 1 },
		"no cost":                 func(n *Node) { n.Cost = "" },
		"a cost of nothing":       func(n *Node) { n.Cost = "0" },
		"a cost below":            func(n *Node) { n.Cost = "-1" },
		"no currency":             func(n *Node) { n.Currency = "usd" },
		"no month":                func(n *Node) { n.Month = "2026-13" },
		"no region":               func(n *Node) { n.Region = "" },
		"no type":                 func(n *Node) { n.Type = "" },
		"a type of text":          func(n *Node) { n.Type = "m7g`" },
		"a region of text":        func(n *Node) { n.Region = "eu central" },
		"a refusal unknown":       func(n *Node) { *n = Node{Type: n.Type, Region: n.Region, Unpriced: "other"} },
		"a refusal with a cost":   func(n *Node) { n.Unpriced = NodeUnread },
		"a refusal with no place": func(n *Node) { *n = Node{Type: n.Type, Unpriced: NodeUnread} },
	} {
		n := whole
		if change(&n); n.check() {
			t.Errorf("%s: taken as %+v", name, n)
		}
	}
	refused := Node{Type: whole.Type, Region: whole.Region, Unpriced: NodeUnread}
	if !whole.check() || !refused.check() || !(*Node)(nil).check() {
		t.Error("a node in its one form is refused")
	}
}
