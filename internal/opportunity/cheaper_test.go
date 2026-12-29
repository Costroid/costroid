package opportunity

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func offeredDisk(address, less string) CheaperOffer {
	return CheaperOffer{
		Address: address, Instances: 2, Rule: "ebs_gp2_to_gp3", Less: less, Quality: Complete,
		Settings: []CheaperSetting{{Path: "type", From: SettingValue("gp2"), To: SettingValue("gp3")}, {Path: "iops", From: SettingValue(nil), To: SettingValue(int64(3000))}},
	}
}

var diskRule = CheaperRule{Name: "ebs_gp2_to_gp3", Page: "https://example.com/disk", Read: "2026-12-21", Keeps: "It stays.", Check: map[string]string{"image_drivers": "a.", "engine_upgrade": "b."}}

func TestANoteOfCheaperSettingsReadsBackAsWritten(t *testing.T) {
	note := noted()
	note.Withheld, note.Changed = true, nil
	note.Cheaper = &CheaperNote{Offers: []CheaperOffer{offeredDisk("aws_ebs_volume.data", "35.7")}, Omitted: 1, Unknown: 2}
	note.Cheaper.Offers[0].Until, note.Cheaper.Offers[0].Runs, note.Cheaper.Offers[0].Quality = "2028-03-01T00:00:00Z", true, Defaulted
	note.Directory, note.Cheaper.Offers[0].Place = "infra", &Place{File: "infra/disks.tf", SHA256: note.Plan}
	text, err := note.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if read, err := ParseNote([]byte(text)); err != nil || !reflect.DeepEqual(read, note) {
		t.Errorf("read %+v, %v, want %+v", read, err, note)
	}
}

// TestACheaperSettingOffItsFormIsRefused changes one field of a good offer at
// a time.
func TestACheaperSettingOffItsFormIsRefused(t *testing.T) {
	for name, edit := range map[string]func(*CheaperNote){
		"no address":              func(n *CheaperNote) { n.Offers[0].Address = "" },
		"no instance":             func(n *CheaperNote) { n.Offers[0].Instances = 0 },
		"no rule":                 func(n *CheaperNote) { n.Offers[0].Rule = "" },
		"a rule with markup":      func(n *CheaperNote) { n.Offers[0].Rule = "a`b" },
		"no setting":              func(n *CheaperNote) { n.Offers[0].Settings = nil },
		"many settings":           func(n *CheaperNote) { n.Offers[0].Settings = slices.Repeat(n.Offers[0].Settings, 3) },
		"a path with markup":      func(n *CheaperNote) { n.Offers[0].Settings[0].Path = "type`" },
		"a value with markup":     func(n *CheaperNote) { n.Offers[0].Settings[0].To = json.RawMessage("\"gp3` [x](http://127.0.0.1)\"") },
		"a value that is a list":  func(n *CheaperNote) { n.Offers[0].Settings[0].To = json.RawMessage(`["gp3"]`) },
		"a value that is no text": func(n *CheaperNote) { n.Offers[0].Settings[0].To = json.RawMessage(`null`) },
		"a fraction":              func(n *CheaperNote) { n.Offers[0].Settings[0].From = json.RawMessage(`1.5`) },
		"a place outside":         func(n *CheaperNote) { n.Offers[0].Place = &Place{File: "../disks.tf", SHA256: noted().Plan} },
		"a place from the root":   func(n *CheaperNote) { n.Offers[0].Place = &Place{File: "/disks.tf", SHA256: noted().Plan} },
		"a place with a line end": func(n *CheaperNote) { n.Offers[0].Place = &Place{File: "disks.tf\n", SHA256: noted().Plan} },
		"a place with no digest":  func(n *CheaperNote) { n.Offers[0].Place = &Place{File: "disks.tf"} },
		"until no instant":        func(n *CheaperNote) { n.Offers[0].Until = "2028-03-01" },
		"no figure":               func(n *CheaperNote) { n.Offers[0].Less = "" },
		"a figure of zero":        func(n *CheaperNote) { n.Offers[0].Less = "0" },
		"a figure below zero":     func(n *CheaperNote) { n.Offers[0].Less = "-1" },
		"an unknown quality":      func(n *CheaperNote) { n.Offers[0].Quality = "guessed" },
		"a count below zero":      func(n *CheaperNote) { n.Unknown = -1 },
		"omitted below zero":      func(n *CheaperNote) { n.Omitted = -1 },
		"many offers":             func(n *CheaperNote) { n.Offers = slices.Repeat(n.Offers, MaxCheaper+1) },
	} {
		note := noted()
		note.Cheaper = &CheaperNote{Offers: []CheaperOffer{offeredDisk("aws_ebs_volume.data", "35.7")}}
		edit(note.Cheaper)
		if _, err := note.Encode(); err == nil {
			t.Errorf("%s: written", name)
		}
		text, err := json.Marshal(note)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseNote(text); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}

// TestCheaperSettingsAreOrderedBoundedAndCounted: the largest first, at most
// 20, with the rest counted, the ones the file leaves out counted by resource,
// and one whose rule this release does not carry dropped.
func TestCheaperSettingsAreOrderedBoundedAndCounted(t *testing.T) {
	note := noted()
	if found := (Notes{note}).CheaperSettings([]CheaperRule{diskRule}, nil); found != nil {
		t.Errorf("a note with no part on cheaper settings: %+v", found)
	}
	note.Cheaper = &CheaperNote{Omitted: 3, Unknown: 4}
	for n := range 24 {
		note.Cheaper.Offers = append(note.Cheaper.Offers, offeredDisk(fmt.Sprintf("aws_ebs_volume.d%02d", n), fmt.Sprint(n+1)))
	}
	note.Cheaper.Offers[0].Rule = "of_another_release"
	off := func(address string) bool { return strings.HasSuffix(address, "d23") }
	found := Notes{note}.CheaperSettings([]CheaperRule{diskRule}, off)
	if len(found.Entries) != 20 || found.EntriesOmitted != 3+2 || found.NotOffered != (NotOffered{ConditionUnknown: 4, TurnedOff: 2}) {
		t.Fatalf("%d entries, %d omitted, %+v", len(found.Entries), found.EntriesOmitted, found.NotOffered)
	}
	first := found.Entries[0]
	if first.Address != "aws_ebs_volume.d22" || first.Change.ListCostDecrease != "23" || first.Change.Currency != "USD" || first.Change.PriceBundle != bundle ||
		first.Until != nil || !slices.Equal(first.Check, []string{"engine_upgrade", "image_drivers"}) || first.Page != diskRule.Page || first.PageRead != diskRule.Read {
		t.Errorf("the first entry is %+v", first)
	}
	all := func(string) bool { return true }
	note.Cheaper.Offers = note.Cheaper.Offers[1:]
	if found := (Notes{note}).CheaperSettings([]CheaperRule{diskRule}, all); len(found.Entries) != 0 || found.EntriesOmitted != 0 || found.NotOffered.TurnedOff != 46+3 {
		t.Errorf("all turned off: %+v", found)
	}
	note.Cheaper = &CheaperNote{Offers: []CheaperOffer{offeredDisk("a", "1")}}
	if found := (Notes{note}).CheaperSettings(nil, all); found != nil {
		t.Errorf("an offer of another release alone: %+v", found)
	}
}

func TestASettingsValueIsWrittenInItsForm(t *testing.T) {
	for want, value := range map[string]any{
		`"gp3"`: "gp3", `3000`: int64(3000), `0`: int64(0), `true`: true, `"1.33.5-gke.1080000"`: "1.33.5-gke.1080000",
	} {
		if got := string(SettingValue(value)); got != want {
			t.Errorf("%v is written %s, want %s", value, got, want)
		}
	}
	for _, value := range []any{nil, "", "a`b", "two words", strings.Repeat("a", 49), int64(-1), []string{"a"}} {
		if got := string(SettingValue(value)); got != "null" {
			t.Errorf("%v is written %s, want null", value, got)
		}
	}
}
