package opportunity

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const (
	volume  = "vol-0a1b2c3d4e5f60718"
	volume2 = "vol-0a1b2c3d4e5f60719"
)

const listedMatch = `{"opportunity_id":"opp-7","name":"aws_ebs_volume.reports: gp3 instead of gp2","pattern":null,"finding_month":null,"named_on":"2026-12-20","resources":1,` +
	`"changes":[{"rule":"ebs_gp2_to_gp3","settings":[{"path":"type","to":"gp3"}]}],"resource_ids":["` + volume + `"]}`

func setTo(path, to string, changed bool) Set {
	return Set{Path: path, To: json.RawMessage(to), Changed: changed}
}

// volumes is a note that changes the volumes given.
func volumes(changed ...Changed) Note {
	note := noted()
	note.Changed, note.Resources.Asked = changed, len(changed)
	return note
}

func gp3(address, id string) Changed {
	return Changed{Address: address, BillID: id, Billed: []string{id}, Set: []Set{setTo("type", `"gp3"`, true)}}
}

// TestAnEntryOfAListIsHeldToItsForm reads the kind integration/v0.18 adds.
func TestAnEntryOfAListIsHeldToItsForm(t *testing.T) {
	query := Notes{volumes(gp3("aws_ebs_volume.reports", volume))}.Query()
	list, err := ParseList(answer(listedMatch), query)
	if err != nil || len(list.Matches) != 1 || !list.Matches[0].ofList() {
		t.Fatalf("%+v, %v", list, err)
	}
	for name, change := range map[string][2]string{
		"an amount":               {`"resources"`, `"list_cost_decrease":"4.10","resources"`},
		"an address":              {`"resources"`, `"address":"aws_ebs_volume.reports","resources"`},
		"what is set now":         {`"to"`, `"from":"gp2","to"`},
		"no day":                  {"2026-12-20", "2026-13-20"},
		"a pattern beside a list": {`"pattern":null`, `"pattern":"AWS RDS Extended Support"`},
		"no change":               {`[{"rule":"ebs_gp2_to_gp3","settings":[{"path":"type","to":"gp3"}]}]`, "[]"},
		"no setting":              {`[{"path":"type","to":"gp3"}]`, "[]"},
		"a rule of another form":  {"ebs_gp2_to_gp3", "ebs gp2"},
		"a path of another form":  {`"path":"type"`, `"path":"::error::"`},
		"a value of another form": {`"to":"gp3"`, `"to":"gp3\n::error::"`},
		"a list as a value":       {`"to":"gp3"`, `"to":["gp3"]`},
		"fewer than it names":     {`"resources":1`, `"resources":0`},
	} {
		if text := strings.Replace(listedMatch, change[0], change[1], 1); text == listedMatch {
			t.Errorf("%s changes nothing", name)
		} else if _, err := ParseList(answer(text), query); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}

// TestAChangeActsOnAnEntryOnlyWhenItMakesAllOfIt: the platform would measure
// the whole entry from the merge.
func TestAChangeActsOnAnEntryOnlyWhenItMakesAllOfIt(t *testing.T) {
	const address = "aws_ebs_volume.reports"
	two := strings.NewReplacer(`"resources":1`, `"resources":2`, `["`+volume+`"]`, `["`+volume+`","`+volume2+`"]`).Replace(listedMatch)
	more := strings.Replace(listedMatch, `"resources":1`, `"resources":2`, 1)
	versions := strings.Replace(listedMatch, `"settings":[{"path":"type","to":"gp3"}]`, `"settings":[{"path":"type","to":"gp3"},{"path":"iops","to":3000}]`, 1)
	rules := strings.Replace(listedMatch, `"changes":[`, `"changes":[{"rule":"other_rule","settings":[{"path":"iops","to":3000}]},`, 1)
	acts := func(address, rule string) Entry {
		return Entry{Address: address, OpportunityID: "opp-7", Name: "aws_ebs_volume.reports: gp3 instead of gp2", Pattern: rule, State: Acts, NamedOn: "2026-12-20"}
	}
	const rule = "ebs_gp2_to_gp3"
	with := func(set ...Set) Changed {
		return Changed{Address: address, BillID: volume, Billed: []string{volume}, Set: set}
	}
	for _, c := range []struct {
		name, match string
		changed     []Changed
		want        []Entry
	}{
		{"the change", listedMatch, []Changed{gp3(address, volume)}, []Entry{acts(address, rule)}},
		{"another value", listedMatch, []Changed{with(setTo("type", `"io2"`, true))}, []Entry{}},
		{"a value it had", listedMatch, []Changed{with(setTo("type", `"gp3"`, false), setTo("iops", "3000", true))}, []Entry{}},
		{"another setting", listedMatch, []Changed{with(setTo("iops", "3000", true))}, []Entry{}},
		{"nothing a rule sets", listedMatch, []Changed{{Address: address, BillID: volume}}, []Entry{}},
		{"another resource", listedMatch, []Changed{gp3(address, volume2), {Address: "b", BillID: volume}}, []Entry{}},
		{"an id that a part pays", listedMatch, []Changed{{Address: address, BillID: volume2, Billed: []string{volume2, volume}, Set: gp3("", "").Set}}, []Entry{acts(address, rule)}},
		{"one of two resources", two, []Changed{gp3(address, volume), {Address: "b", BillID: volume2}}, []Entry{}},
		{"both", two, []Changed{gp3("b", volume2), gp3(address, volume)}, []Entry{acts(address, rule), acts("b", rule)}},
		{"a resource that was not asked", more, []Changed{gp3(address, volume)}, []Entry{}},
		{"one of two settings", versions, []Changed{gp3(address, volume)}, []Entry{}},
		{"both settings, one given", versions, []Changed{with(setTo("type", `"gp3"`, true), setTo("iops", "3000", false))}, []Entry{acts(address, rule)}},
		{"one of two rules", rules, []Changed{with(setTo("type", `"gp3"`, true), setTo("iops", "3000", false))}, []Entry{}},
		{"both rules", rules, []Changed{with(setTo("type", `"gp3"`, true), setTo("iops", "3000", true))}, []Entry{acts(address, "other_rule"), acts(address, rule)}},
	} {
		notes := Notes{volumes(c.changed...)}
		list, err := ParseList(answer(c.match), withQuery(notes, volume))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := notes.Read(list); !reflect.DeepEqual(got.Entries, c.want) || *got.PlanDisagrees != 0 {
			t.Errorf("%s: %+v, want %+v", c.name, got.Entries, c.want)
		}
	}
}

// withQuery is the notes' query, which also names id.
func withQuery(notes Notes, id string) Query {
	query := notes.Query()
	for _, asked := range query.ResourceIDs {
		if fold(asked) == fold(id) {
			return query
		}
	}
	query.ResourceIDs = append(query.ResourceIDs, id)
	return query
}

// TestAQueryNamesTheIDsOfPartsLast: past the bound the resources' own stand.
func TestAQueryNamesTheIDsOfPartsLast(t *testing.T) {
	first := gp3("a", volume)
	first.Billed = []string{volume2, volume}
	got := Notes{volumes(first, Changed{Address: "b", BillID: arn})}.Query().ResourceIDs
	if want := []string{volume, arn, volume2}; !reflect.DeepEqual(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
	first.Billed = nil
	for n := range MaxAsked + 5 {
		first.Billed = append(first.Billed, "part-"+strings.Repeat("x", n+1))
	}
	if got := (Notes{volumes(first)}).Query().ResourceIDs; len(got) != MaxAsked || got[0] != volume {
		t.Errorf("asked %d ids from %s", len(got), got[0])
	}
}

// TestANoteHoldsOnlySettingsOfTheirForm: the agent's job writes the note.
func TestANoteHoldsOnlySettingsOfTheirForm(t *testing.T) {
	for name, spoil := range map[string]func(*Changed){
		"settings with no id": func(c *Changed) { c.Billed = nil },
		"ids with no setting": func(c *Changed) { c.Set = nil },
		"an empty id":         func(c *Changed) { c.Billed = []string{""} },
		"too many ids":        func(c *Changed) { c.Billed = strings.Split(strings.Repeat("x ", maxBilled)+"x", " ") },
		"a path":              func(c *Changed) { c.Set[0].Path = "a b" },
		"a value":             func(c *Changed) { c.Set[0].To = json.RawMessage(`{"a":1}`) },
		"no value":            func(c *Changed) { c.Set[0].To = json.RawMessage("null") },
		"too many settings":   func(c *Changed) { c.Set = append(c.Set, make([]Set, maxSet)...) },
	} {
		changed := gp3("a", volume)
		if err := volumes(changed).check(); err != nil {
			t.Fatal(err)
		}
		spoil(&changed)
		if err := volumes(changed).check(); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	var named Changed
	named.NameSettings([]Set{setTo("type", `"gp3"`, true), setTo("count", "null", true)}, []string{volume})
	if len(named.Set) != 1 || len(named.Billed) != 1 {
		t.Errorf("named %+v", named)
	}
	if named.NameSettings([]Set{setTo("type", `"gp3"`, true)}, nil); named.Set != nil || named.Billed != nil {
		t.Errorf("with no id it named %+v", named)
	}
}

// TestAReportsLineIsReadForItsHeadAlone writes the line a comment carries and
// reads it as costroid merged does.
func TestAReportsLineIsReadForItsHeadAlone(t *testing.T) {
	const head, later, marker = "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d", "1f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d", "<!-- costroid:comment -->"
	line := Report(head, []string{"opp-1", "opp-2", "opp-1", "opp 3"})
	if want := "<!-- costroid:opportunities " + head + " opp-1 opp-2 -->"; line != want {
		t.Fatalf("wrote %q, want %q", line, want)
	}
	if Report(head, nil) != "" || Report("main", []string{"opp-1"}) != "" {
		t.Error("a line with no id, or on no commit, was written")
	}
	body := marker + "\nThe report.\n\n" + line + "\n"
	for _, text := range []string{body, strings.ReplaceAll(body, "\n", "\r\n"), marker + "\n" + line} {
		if got := Reported(text, marker, head); !reflect.DeepEqual(got, []string{"opp-1", "opp-2"}) {
			t.Errorf("read %q from %q", got, text)
		}
	}
	for name, text := range map[string]string{
		"another head":    strings.Replace(body, head, later, 1),
		"an earlier line": body + "The end.\n",
		"inside a line":   marker + "\nThe report. " + line,
		"no marker":       strings.TrimPrefix(body, marker),
		"no end":          marker + "\n" + strings.TrimSuffix(line, " -->") + "\n",
		"another form":    strings.Replace(body, "opp-2", "opp-2 ::error::", 1),
		"an empty id":     strings.Replace(body, "opp-2", " opp-2", 1),
		"too many":        marker + "\n" + reportOpens + head + strings.Repeat(" x", maxEntries+1) + reportCloses,
		"an older report": marker + "\nThe report.\n",
	} {
		if got := Reported(text, marker, head); got != nil {
			t.Errorf("%s: read %q", name, got)
		}
	}
}
