package bill

import (
	"context"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adminapi"
)

// Anthropic states a cost by five dimensions at most. The first question takes
// all five for what splits a price or a payer, so a second one asks of which
// product the same cost is, and of whom where teams are wanted. The two meet on
// what both state: a group's charges are divided in the parts that the second
// answer states, and the largest part takes what rounding leaves, so the parts
// add up to each charge exactly.
//
// Where the two do not state the same cost for a group, because Anthropic's
// figures changed between the questions, its charges carry no tag.

// whoseDimensions are what the second question groups by, and personDimension
// joins them where teams are wanted.
var whoseDimensions = []string{"workspace_id", "api_key_id", "model", "product"}

const (
	personDimension = "actor"
	personActor     = "user_actor"
	tierBatch       = "batch"
	productBatches  = "message_batches_api"
	// costScale is how many decimals a part of a cost has at least. A cost
	// that states more keeps them all.
	costScale = 12
)

// sharedKey is what both cost answers state of a cost.
type sharedKey struct {
	day                                                     time.Time
	workspace, apiKey, model, costType, tokenType, currency string
}

// keyedCharge is a charge of the first answer with what joins it to the second.
type keyedCharge struct {
	charge
	key   sharedKey
	batch bool
}

// share is a row of the second answer: what one product, and where it was
// asked one person, had of a group. A person's id is empty for a service
// account, for an API key of nobody's and where nobody asked.
type share struct {
	billed, list string
	product      string
	person       string
}

// shares are the second answer: its rows by group, and the people it names.
type shares struct {
	rows   map[sharedKey][]share
	people map[string]person
}

type analyticsShare struct {
	StartingAt time.Time `json:"starting_at"`
	EndingAt   time.Time `json:"ending_at"`
	Group      struct {
		Workspace stated[string] `json:"workspace_id"`
		APIKey    stated[string] `json:"api_key_id"`
		Model     stated[string] `json:"model"`
		Product   stated[string] `json:"product"`
		CostType  stated[string] `json:"cost_type"`
		TokenType stated[string] `json:"token_type"`
		Actor     stated[struct {
			Type    stated[string] `json:"type"`
			ID      stated[string] `json:"user_id"`
			Name    stated[string] `json:"name"`
			Address stated[string] `json:"email_address"`
		}] `json:"actor"`
	} `json:"group"`
	Cost analyticsAmount `json:"cost"`
}

// person is who ran up a share, or nobody.
func (s analyticsShare) person() person {
	actor := s.Group.Actor.value
	if actor == nil || actor.Type.or("") != personActor {
		return person{}
	}
	who := person{trimmed(actor.ID.or("")), trimmed(actor.Name.or("")), trimmed(actor.Address.or(""))}
	if who.id == "" {
		who.id = who.address
	}
	if who.id == "" {
		who.id = who.name
	}
	return who
}

// shares asks the second question. Its stamp is not held against the first
// answer's: a day it lacks agrees with nothing, and carries no tag.
func (r *Reader) shares(ctx context.Context, span analyticsSpan) (shares, error) {
	dimensions := whoseDimensions
	if r.Teams != nil {
		dimensions = append(slices.Clip(dimensions), personDimension)
	}
	of := shares{map[sharedKey][]share{}, map[string]person{}}
	_, err := analytics(ctx, r, adminapi.AnthropicCost, span.query(dimensions, "cost_type", "token_type"), func(row analyticsShare) error {
		group := row.Group
		billed, list, stated := row.Cost.units()
		if !stated || !span.holds(row.StartingAt, row.EndingAt) || !group.Product.present || r.Teams != nil && !group.Actor.present {
			return notRead("Anthropic's cost answer by product holds a row this release does not read")
		}
		key := sharedKey{row.StartingAt.UTC(), group.Workspace.or(""), group.APIKey.or(""), group.Model.or(""), group.CostType.or(""), group.TokenType.or(""), row.Cost.Currency.or("")}
		who := row.person()
		if who.id != "" {
			of.people[who.id] = who
		}
		of.rows[key] = append(of.rows[key], share{billed, list, group.Product.or(""), who.id})
		return nil
	})
	return of, err
}

// tagged divides the charges among products and teams, and counts those that
// the two answers do not state alike.
func (r *Reader) tagged(charges []keyedCharge, of shares) (tagged []charge, apart int) {
	groups := map[sharedKey][]keyedCharge{}
	for _, each := range charges {
		groups[each.key] = append(groups[each.key], each)
	}
	for key, own := range groups {
		theirs := of.rows[key]
		if len(theirs) == 0 || !alike(own, theirs) {
			apart += len(own)
			for _, each := range own {
				tagged = append(tagged, each.charge)
			}
			continue
		}
		// The first answer names a batch by its tier and the second by its
		// product. Where the two agree on it, a batch is divided among those
		// who ran batches, and nothing else is.
		batches, others := parted(own, func(c keyedCharge) bool { return c.batch })
		batched, rest := parted(theirs, func(s share) bool { return s.product == productBatches })
		if len(batches) > 0 && len(others) > 0 && alike(batches, batched) {
			tagged = append(tagged, r.divided(batches, batched, of.people)...)
			own, theirs = others, rest
		}
		tagged = append(tagged, r.divided(own, theirs, of.people)...)
	}
	return tagged, apart
}

func parted[T any](all []T, in func(T) bool) (yes, no []T) {
	for _, each := range all {
		if in(each) {
			yes = append(yes, each)
		} else {
			no = append(no, each)
		}
	}
	return yes, no
}

// alike reports whether both state the same cost, as billed and at the list
// price.
func alike(charges []keyedCharge, of []share) bool {
	places := placesOf(charges, of)
	billed, list := new(big.Int), new(big.Int)
	for _, c := range charges {
		billed.Add(billed, scaled(c.billed, places))
		list.Add(list, scaled(c.list, places))
	}
	for _, s := range of {
		billed.Sub(billed, scaled(s.billed, places))
		list.Sub(list, scaled(s.list, places))
	}
	return billed.Sign() == 0 && list.Sign() == 0
}

// part is what one team had of a group through one product.
type part struct {
	// tags are the two as the row writes them, or "" for neither.
	tags string
	// order is what the parts are sorted by, so that the same answers give
	// the same bytes.
	order        string
	billed, list *big.Int
}

// divided gives each charge of a group the parts of the shares.
func (r *Reader) divided(group []keyedCharge, of []share, people map[string]person) []charge {
	places := placesOf(group, of)
	parts := r.parts(of, people, places)
	billed, list := make([]*big.Int, len(parts)), make([]*big.Int, len(parts))
	for i, part := range parts {
		billed[i], list[i] = part.billed, part.list
	}
	// Tokens are divided by the list price, which is one price for one kind of
	// token at one tier.
	if total(billed).Sign() == 0 {
		billed = list
	} else if total(list).Sign() == 0 {
		list = billed
	}
	var charges []charge
	for _, each := range group {
		whole := each.charge
		switch {
		case len(parts) == 1:
			whole.tags = parts[0].tags
			fallthrough
		case total(list).Sign() == 0:
			// Where nothing was charged to anybody, nothing says whose it was.
			charges = append(charges, whole)
			continue
		}
		costs, lists := inParts(scaled(whole.billed, places), billed), inParts(scaled(whole.list, places), list)
		counts := inParts(scaled(whole.counted(), 0), list)
		for i, part := range parts {
			if costs[i].Sign() == 0 && lists[i].Sign() == 0 && counts[i].Sign() == 0 {
				continue
			}
			of := whole
			of.billed, of.list, of.tags = unscaled(costs[i], places), unscaled(lists[i], places), part.tags
			if whole.consumed != "" {
				of.count(counts[i].String())
			}
			charges = append(charges, of)
		}
	}
	return charges
}

// parts are the shares of one team and one product added up, in one order.
func (r *Reader) parts(of []share, people map[string]person, places int) []part {
	held := map[string]*part{}
	for _, share := range of {
		team := ""
		if r.Teams != nil && share.person != "" {
			team = r.Teams.of(people[share.person]).team
		}
		order := "[" + textOrNull(team) + "," + textOrNull(share.product) + "]"
		if held[order] == nil {
			held[order] = &part{r.tags(team, share.product), order, new(big.Int), new(big.Int)}
		}
		held[order].billed.Add(held[order].billed, scaled(share.billed, places))
		held[order].list.Add(held[order].list, scaled(share.list, places))
	}
	parts := make([]part, 0, len(held))
	for _, each := range held {
		parts = append(parts, *each)
	}
	slices.SortFunc(parts, func(one, other part) int { return compareText(one.order, other.order) })
	return parts
}

// tags are the team and the product as FOCUS writes tags, one JSON object, or
// "" for neither.
func (r *Reader) tags(team, product string) string {
	var named [][2]string
	if team != "" {
		named = append(named, [2]string{r.Teams.Tag, team})
	}
	if product != "" {
		named = append(named, [2]string{productTag, product})
	}
	if named == nil {
		return ""
	}
	return objectOf(named)
}

func textOrNull(text string) string {
	if text == "" {
		return "null"
	}
	return quoted(text)
}

// inParts is the whole in parts by these weights: each rounded down, and the
// first of the largest takes what is left.
func inParts(whole *big.Int, weights []*big.Int) []*big.Int {
	all, left, largest := total(weights), new(big.Int).Set(whole), 0
	parts := make([]*big.Int, len(weights))
	for i, weight := range weights {
		parts[i] = new(big.Int).Mul(whole, weight)
		parts[i].Quo(parts[i], all)
		left.Sub(left, parts[i])
		if weight.Cmp(weights[largest]) > 0 {
			largest = i
		}
	}
	parts[largest].Add(parts[largest], left)
	return parts
}

func total(numbers []*big.Int) *big.Int {
	sum := new(big.Int)
	for _, number := range numbers {
		sum.Add(sum, number)
	}
	return sum
}

// placesOf is the most decimals any of the amounts states, and costScale at
// least.
func placesOf(charges []keyedCharge, of []share) int {
	places := costScale
	longest := func(amounts ...string) {
		for _, amount := range amounts {
			_, fraction, _ := strings.Cut(amount, ".")
			places = max(places, len(fraction))
		}
	}
	for _, c := range charges {
		longest(c.billed, c.list)
	}
	for _, s := range of {
		longest(s.billed, s.list)
	}
	return places
}

// scaled is a plain decimal as a whole number of its places-th decimals.
func scaled(amount string, places int) *big.Int {
	whole, fraction, _ := strings.Cut(amount, ".")
	// The amounts were read as plain decimals, so this one is digits.
	number, _ := new(big.Int).SetString(whole+fraction+strings.Repeat("0", places-len(fraction)), 10)
	return number
}

func unscaled(number *big.Int, places int) string {
	digits := number.String()
	if short := places + 1 - len(digits); short > 0 {
		digits = strings.Repeat("0", short) + digits
	}
	whole, fraction := digits[:len(digits)-places], strings.TrimRight(digits[len(digits)-places:], "0")
	if fraction == "" {
		return whole
	}
	return whole + "." + fraction
}
