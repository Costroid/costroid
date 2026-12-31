package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/tffiles"
	"github.com/Costroid/costroid/internal/opportunity"
)

// planDirectoryVariable names the directory of the .tf files of a plan whose
// JSON is elsewhere, as the action keeps it in the runner's temp directory.
const planDirectoryVariable = "COSTROID_PLAN_DIRECTORY"

// rootBlock is the address of a block of the root module, by its type and name.
var rootBlock = regexp.MustCompile(`^([a-z][a-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_-]*)$`)

// placesOffers says that a report can have a use for the places of the offers:
// costroid.yml in the working directory asks for suggestions, or does not say.
// The report reads the setting again, at the base branch.
func placesOffers() bool {
	data, err := os.ReadFile(configFile)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	config, _, err := comment.ParseConfig(data)
	return err == nil && (config.Suggestions || !config.SuggestionsStated)
}

// placeOffers names in the note the file that writes the settings of each offer
// a report can make a suggestion of. planPath is the plan's own file.
func placeOffers(note *opportunity.Note, p *plan.Plan, planPath string) {
	directory, err := filepath.Abs(cmp.Or(os.Getenv(planDirectoryVariable), filepath.Dir(planPath)))
	terraform := p.FormatVersion != "" && p.WhatIf == nil && p.Stacks == nil && p.Preview == nil && p.Standing == nil
	if err != nil || !terraform || p.Partial {
		return
	}
	root, within := repositoryHolding(directory)
	if within = filepath.ToSlash(within); root == "" || !opportunity.IsPath(within) {
		return
	}
	rules, err := cheaperRules()
	if err != nil {
		return
	}
	note.Directory = within
	if note.Cheaper == nil {
		return
	}
	for n := range note.Cheaper.Offers {
		offer := &note.Cheaper.Offers[n]
		kind, name, ok := blockOf(offer.Address)
		if !ok || !suggests(rules, *offer, kind) || !everyInstance(p, *offer) {
			continue
		}
		settings := settingsToWrite(offer.Settings)
		file, text, err := tffiles.Written(directory, kind, name, settings)
		if err != nil {
			continue
		}
		if _, err := tffiles.Rewritten(text, kind, name, settings); err != nil {
			continue
		}
		if at := path.Join(within, file); opportunity.IsPath(at) {
			offer.Place = &opportunity.Place{File: at, SHA256: textDigest(text)}
		}
	}
}

// repositoryHolding is the directory of the Git repository that holds directory,
// and the way from there. It is empty where none does.
func repositoryHolding(directory string) (root, within string) {
	for at := directory; ; at = filepath.Dir(at) {
		if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil {
			within, err := filepath.Rel(at, directory)
			if err != nil {
				return "", ""
			}
			return at, within
		}
		if at == filepath.Dir(at) {
			return "", ""
		}
	}
}

// blockOf is the type and the name of the block an address is of, false for one
// of a module, whose files other plans can share.
func blockOf(address string) (kind, name string, ok bool) {
	parts := rootBlock.FindStringSubmatch(plan.BlockAddress(address))
	if parts == nil {
		return "", "", false
	}
	return parts[1], parts[2], true
}

func suggests(rules []opportunity.CheaperRule, offer opportunity.CheaperOffer, kind string) bool {
	for _, rule := range rules {
		if rule.Name == offer.Rule {
			return rule.Suggests != nil && rule.Suggests.Type == kind
		}
	}
	return false
}

// everyInstance says that the offer is for all the instances the block has, and
// that the provider of each has every setting of it.
func everyInstance(p *plan.Plan, offer opportunity.CheaperOffer) bool {
	instances, block := 0, plan.BlockAddress(offer.Address)
	for _, resource := range p.Resources {
		if resource.Deletes() || plan.BlockAddress(resource.Address) != block {
			continue
		}
		instances++
		for _, setting := range offer.Settings {
			if !resource.After.Names(setting.Path) {
				return false
			}
		}
	}
	return instances == offer.Instances
}

func settingsToWrite(offered []opportunity.CheaperSetting) []tffiles.Setting {
	settings := make([]tffiles.Setting, 0, len(offered))
	for _, setting := range offered {
		settings = append(settings, tffiles.Setting{Path: setting.Path, From: setting.From, To: setting.To})
	}
	return settings
}

func textDigest(text []byte) string {
	digest := sha256.Sum256(text)
	return hex.EncodeToString(digest[:])
}
