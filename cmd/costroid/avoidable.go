package main

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/opportunity"
)

// avoidableNote is what the note says of the charges a free resource ends, nil
// for none. The resources of one block that pay the same price are one charge.
func avoidableNote(charges []estimate.AvoidableCharge) *opportunity.AvoidableNote {
	var all []opportunity.AvoidableCharge
	placed := map[string]int{}
	for _, one := range charges {
		noted := opportunity.AvoidableCharge{
			Address: estimate.RowAddress(one.Address), Instances: 1, Rule: one.Rule, Runs: one.Runs,
			Unit: one.Unit, UnitPrice: one.UnitPrice.String(), Add: opportunity.AddedFor{Type: one.Add},
		}
		block := plan.BlockAddress(one.Address)
		key := []string{block, noted.Rule, noted.UnitPrice, noted.Unit, noted.Add.Type, fmt.Sprint(noted.Runs)}
		for _, setting := range one.Settings {
			noted.Add.Settings = append(noted.Add.Settings, opportunity.AddedSetting{Path: setting.Path, To: setting.To})
			key = append(key, setting.Path, setting.To)
		}
		if at, same := placed[strings.Join(key, "\n")]; same {
			all[at].Address, all[at].Instances = estimate.RowAddress(block), all[at].Instances+1
			continue
		}
		placed[strings.Join(key, "\n")] = len(all)
		all = append(all, noted)
	}
	if len(all) == 0 {
		return nil
	}
	slices.SortStableFunc(all, func(a, b opportunity.AvoidableCharge) int {
		return cmp.Or(cmp.Compare(a.Address, b.Address), cmp.Compare(a.Rule, b.Rule))
	})
	kept := min(len(all), opportunity.MaxAvoidable)
	return &opportunity.AvoidableNote{Charges: all[:kept], Omitted: len(all) - kept}
}

// readAvoidableCharges is what the report states of the notes' charges, in the
// words of the rules this program carries. comment.cheaper_settings turns them
// off as it does the cheaper settings, and so does a costroid.yml that cannot
// be read.
func readAvoidableCharges(notes opportunity.Notes, settings *comment.Config, stderr io.Writer) *opportunity.AvoidableFound {
	if !slices.ContainsFunc(notes, func(note opportunity.Note) bool { return note.Avoidable != nil }) {
		return nil
	}
	carried, err := mapping.ReadAvoidable(mappings.Files)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: no cheaper setting is stated: %v\n", err)
		return nil
	}
	rules := make([]opportunity.AvoidableRule, 0, len(carried))
	for _, rule := range carried {
		rules = append(rules, opportunity.AvoidableRule{
			Name: rule.Name, Page: rule.Page, Read: rule.Read, Pays: rule.Pays, Lacks: rule.Lacks, Ends: rule.Ends,
			Check: rule.Check, Running: mapping.OpenConnections,
		})
	}
	return notes.AvoidableCharges(rules, cheaperLeftOut(settings))
}

// cheaperLeftOut says whether costroid.yml leaves out what a resource could
// cost less by. A file that cannot be read leaves all of it out.
func cheaperLeftOut(settings *comment.Config) func(address string) bool {
	return func(address string) bool {
		return settings == nil || settings.CheaperLeftOut(address) || settings.CheaperLeftOut(plan.BlockAddress(address))
	}
}
