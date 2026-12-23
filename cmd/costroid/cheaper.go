package main

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/opportunity"
)

// cheaperNote is what the note says of the offers, nil when the rules had
// nothing to say. The resources of one block that take the same settings are
// one offer.
func cheaperNote(offers estimate.CheaperOffers) *opportunity.CheaperNote {
	if len(offers.Offers)+offers.Unknown == 0 {
		return nil
	}
	type group struct {
		offer opportunity.CheaperOffer
		less  decimal.Decimal
	}
	var groups []*group
	placed := map[string]*group{}
	for _, one := range offers.Offers {
		noted := opportunity.CheaperOffer{Address: estimate.RowAddress(one.Address), Instances: 1, Rule: one.Rule, Runs: one.Runs, Quality: one.Quality.String()}
		if !one.Until.IsZero() {
			noted.Until = opportunity.Instant(one.Until)
		}
		block := plan.BlockAddress(one.Address)
		key := []string{block, noted.Rule, noted.Until, fmt.Sprint(noted.Runs)}
		for _, setting := range one.Settings {
			written := opportunity.CheaperSetting{Path: setting.Path, From: opportunity.SettingValue(setting.From), To: opportunity.SettingValue(setting.To)}
			noted.Settings = append(noted.Settings, written)
			key = append(key, written.Path, string(written.From), string(written.To))
		}
		if same := placed[strings.Join(key, "\n")]; same != nil {
			same.offer.Address, same.offer.Instances = estimate.RowAddress(block), same.offer.Instances+1
			same.offer.Quality, same.less = opportunity.Worse(same.offer.Quality, noted.Quality), same.less.Add(one.Less)
			continue
		}
		added := &group{offer: noted, less: one.Less}
		placed[strings.Join(key, "\n")] = added
		groups = append(groups, added)
	}
	slices.SortStableFunc(groups, func(a, b *group) int {
		return cmp.Or(b.less.Cmp(a.less), cmp.Compare(a.offer.Address, b.offer.Address), cmp.Compare(a.offer.Rule, b.offer.Rule))
	})
	note := &opportunity.CheaperNote{Unknown: offers.Unknown}
	for _, one := range groups {
		less := statedLess(one.less)
		switch {
		case less.Sign() <= 0:
			// It is less than the smallest amount the result can hold.
		case len(note.Offers) == opportunity.MaxCheaper:
			note.Omitted++
		default:
			one.offer.Less = less.String()
			note.Offers = append(note.Offers, one.offer)
		}
	}
	return note
}

// readCheaperSettings is what the report states of the notes' offers, in the
// words of the rules this program carries. A costroid.yml that cannot be read
// turns them off.
func readCheaperSettings(notes opportunity.Notes, settings *comment.Config, stderr io.Writer) *opportunity.CheaperFound {
	if !slices.ContainsFunc(notes, func(note opportunity.Note) bool { return note.Cheaper != nil }) {
		return nil
	}
	carried, err := mapping.ReadCheaper(mappings.Files)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: no cheaper setting is stated: %v\n", err)
		return nil
	}
	rules := make([]opportunity.CheaperRule, 0, len(carried))
	for _, rule := range carried {
		rules = append(rules, opportunity.CheaperRule{
			Name: rule.Name, Page: rule.Page, Read: rule.Read,
			Keeps: rule.Keeps, Down: rule.Down, Now: rule.Now, Product: rule.Product, Support: rule.Support, MadeFrom: rule.MadeFrom, Check: rule.Check,
		})
	}
	return notes.CheaperSettings(rules, func(address string) bool {
		return settings == nil || settings.CheaperLeftOut(address) || settings.CheaperLeftOut(plan.BlockAddress(address))
	})
}
