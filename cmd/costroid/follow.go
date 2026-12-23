package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/opportunity"
)

// toFollow is the list of changes that a bill can show later, for a tool that
// reads the bill. It stands for itself, so that such a tool is sent this list
// and nothing else of the object. No state's name is in it, because one can be
// a path.
type toFollow struct {
	// AsOf is the moment the prices and the ends of support are of, which is
	// when the list was made unless --at names another.
	AsOf     string `json:"as_of"`
	Currency string `json:"currency"`
	// Entries are in the order of what they take off, the largest first, and
	// those with no figure last.
	Entries []followed `json:"entries"`
}

// followed is what a bill can show as one: everything that is charged under the
// same ids. The bill cannot tell two changes of one resource apart.
type followed struct {
	// BillIDs are the ids the bill charges it under, none where they are not
	// all known. NoBillID then says why, by a name of the estimate package's.
	BillIDs  []string `json:"bill_ids"`
	NoBillID *string  `json:"no_bill_id"`
	// Decrease is what all of Changes take off a month at list price, and
	// Quality what it rests on, both null for a charge by use.
	Decrease *string          `json:"list_cost_decrease"`
	Quality  *string          `json:"quality"`
	Changes  []followedChange `json:"changes"`

	billed  estimate.OnBill
	less    decimal.Decimal
	quality string
	// same is alike for the resources of one block that take the same changes.
	same string
}

type followedChange struct {
	Address   string `json:"address"`
	Instances int    `json:"instances"`
	Rule      string `json:"rule"`
	// Settings are the ones to write, all together, and Add is a resource to
	// add beside it. A change has one of the two.
	Settings []opportunity.CheaperSetting `json:"settings"`
	Add      *opportunity.AddedFor        `json:"add"`
	Page     string                       `json:"page"`
	PageRead string                       `json:"page_read"`
}

// following makes the list of the offers whose saving the sum holds, and of the
// charges by use.
func following(o estimate.Options, offers []estimate.CheaperOffer, together estimate.Together, charges []estimate.AvoidableCharge) (toFollow, error) {
	list := toFollow{AsOf: opportunity.Instant(o.At), Currency: "USD", Entries: []followed{}}
	cheaper, err := cheaperRules()
	if err != nil {
		return list, err
	}
	avoidable, err := avoidableRules()
	if err != nil {
		return list, err
	}
	addressed := func(address string) string {
		_, inside := o.Plan.StateOf(address)
		return opportunity.CleanAddress(estimate.RowAddress(inside))
	}
	var each []*followed
	of := map[string]*followed{}
	for n, offer := range offers {
		if slices.Contains(together.Beside, n) {
			continue
		}
		rule := cheaper[slices.IndexFunc(cheaper, func(rule opportunity.CheaperRule) bool { return rule.Name == offer.Rule })]
		change := followedChange{Address: addressed(offer.Address), Instances: 1, Rule: offer.Rule, Page: rule.Page, PageRead: rule.Read}
		for _, setting := range slices.Concat(offer.Settings, offer.Also) {
			change.Settings = append(change.Settings, opportunity.CheaperSetting{Path: setting.Path, From: opportunity.SettingValue(setting.From), To: opportunity.SettingValue(setting.To)})
		}
		entry := of[offer.Address]
		if entry == nil {
			entry = &followed{less: together.Of[offer.Address], quality: offer.Quality.String(), billed: offer.Billed, same: plan.BlockAddress(offer.Address)}
			of[offer.Address], each = entry, append(each, entry)
		} else {
			entry.quality, entry.billed = opportunity.Worse(entry.quality, offer.Quality.String()), entry.billed.And(offer.Billed)
		}
		entry.Changes = append(entry.Changes, change)
		entry.same += "\n" + offer.Rule + fmt.Sprint(change.Settings)
	}
	for _, charge := range charges {
		rule := avoidable[slices.IndexFunc(avoidable, func(rule opportunity.AvoidableRule) bool { return rule.Name == charge.Rule })]
		add := &opportunity.AddedFor{Type: charge.Add}
		for _, setting := range charge.Settings {
			add.Settings = append(add.Settings, opportunity.AddedSetting{Path: setting.Path, To: setting.To})
		}
		each = append(each, &followed{
			billed: charge.Billed, same: plan.BlockAddress(charge.Address) + "\n" + charge.Rule + fmt.Sprint(add),
			Changes: []followedChange{{Address: addressed(charge.Address), Instances: 1, Rule: charge.Rule, Settings: []opportunity.CheaperSetting{}, Add: add, Page: rule.Page, PageRead: rule.Read}},
		})
	}
	for _, entry := range asOneOnTheBill(ofOneBlock(each, func(entry *followed) string {
		return addressed(plan.BlockAddress(entry.same[:strings.IndexByte(entry.same, '\n')]))
	})) {
		entry.BillIDs = entry.billed.IDs
		if entry.billed.Unknown != "" {
			entry.BillIDs, entry.NoBillID = []string{}, &entry.billed.Unknown
		}
		if less := statedLess(entry.less); entry.quality != "" {
			if less.Sign() <= 0 {
				continue
			}
			text := less.String()
			entry.Decrease, entry.Quality = &text, &entry.quality
		}
		list.Entries = append(list.Entries, *entry)
	}
	slices.SortStableFunc(list.Entries, func(a, b followed) int {
		return cmp.Or(b.less.Cmp(a.less), cmp.Compare(a.Changes[0].Address, b.Changes[0].Address), cmp.Compare(a.Changes[0].Rule, b.Changes[0].Rule))
	})
	return list, nil
}

// ofOneBlock makes one entry of the resources of a block that take the same
// changes, because one edit makes them all. block is the address they share.
func ofOneBlock(entries []*followed, block func(*followed) string) []*followed {
	var out []*followed
	first := map[string]*followed{}
	for _, entry := range entries {
		same := first[entry.same]
		if same == nil {
			first[entry.same], out = entry, append(out, entry)
			continue
		}
		same.add(entry)
		for n := range same.Changes {
			same.Changes[n].Address, same.Changes[n].Instances = block(same), same.Changes[n].Instances+1
		}
	}
	return out
}

// asOneOnTheBill makes one entry of those that share an id, as the version of an
// Aurora cluster and the class of its instances.
func asOneOnTheBill(entries []*followed) []*followed {
	var out []*followed
	for _, entry := range entries {
		// The entry can share an id with several that so far shared none.
		var apart []*followed
		for _, other := range out {
			if !slices.ContainsFunc(entry.billed.IDs, func(id string) bool { return slices.Contains(other.billed.IDs, id) }) {
				apart = append(apart, other)
				continue
			}
			changes := entry.Changes
			other.add(entry)
			other.Changes = append(other.Changes, changes...)
			entry = other
		}
		out = append(apart, entry)
	}
	return out
}

// add adds the amount and the ids of another entry.
func (f *followed) add(other *followed) {
	f.less, f.billed = f.less.Add(other.less), f.billed.And(other.billed)
	if other.quality != "" {
		f.quality = opportunity.Worse(cmp.Or(f.quality, other.quality), other.quality)
	}
}
