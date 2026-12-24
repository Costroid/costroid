package bill

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// readTheTeamsSample reads the November of a made company of eleven people.
// Another program wrote the answers and the files they give, from the same
// rules and before this one was written.
func readTheTeamsSample(t *testing.T, teams *Teams, answer string) (Bill, *answers) {
	t.Helper()
	client := &answers{bodies: map[string][]string{
		anthropicUsagePath:      {sample(t, "anthropic/teams/usage-1.json")},
		anthropicCostPath:       {sample(t, "anthropic/teams/cost-1.json"), sample(t, "anthropic/teams/"+answer+"-1.json"), sample(t, "anthropic/teams/"+answer+"-2.json")},
		anthropicWorkspacesPath: {sample(t, "anthropic/teams/workspaces-1.json")},
	}}
	from := reader(anthropic, client)
	from.Account = Account{"11111111-2222-4333-8444-555555555555", "Costroid Fixture AI Org"}
	from.Teams = teams
	bill, err := from.Read(t.Context(), MonthOf(at(t, "2026-11-01T00:00:00Z")), at(t, "2026-12-24T06:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	return bill, client
}

func sampleTeams(t *testing.T) *Teams {
	t.Helper()
	teams, err := ReadTeams([]byte(sample(t, "anthropic/teams/teams.csv")), DefaultTeamTag)
	if err != nil {
		t.Fatal(err)
	}
	return teams
}

func TestTheTeamAndTheProductStandOnTheBillsOwnRows(t *testing.T) {
	bill, client := readTheTeamsSample(t, sampleTeams(t), "people")
	if want := sample(t, "anthropic/teams/2026-11.csv"); string(bill.File) != want {
		t.Errorf("the file differs:\n%s\nwant:\n%s", bill.File, want)
	}
	if bill.Rows != 157 || bill.WithoutTeam != 0 || bill.Apart != 1 {
		t.Errorf("%d rows, %d people with no team and %d rows apart, want 157, 0 and 1", bill.Rows, bill.WithoutTeam, bill.Apart)
	}
	if asked := client.asked[len(client.asked)-1].URL.Query()["group_by[]"]; !slices.Equal(asked, []string{"workspace_id", "api_key_id", "model", "product", "actor", "cost_type", "token_type"}) {
		t.Errorf("the second question groups by %v", asked)
	}

	bill, client = readTheTeamsSample(t, nil, "products")
	if want := sample(t, "anthropic/teams/2026-11-products.csv"); string(bill.File) != want {
		t.Errorf("without teams the file differs:\n%s\nwant:\n%s", bill.File, want)
	}
	for _, request := range client.asked {
		if slices.Contains(request.URL.Query()["group_by[]"], personDimension) {
			t.Errorf("people were asked for and nobody wants teams: %s", request.URL)
		}
	}
}

func TestNoPersonStandsInTheFile(t *testing.T) {
	var people struct {
		Data []struct {
			Group struct {
				Actor struct {
					ID      string `json:"user_id"`
					Name    string `json:"name"`
					Address string `json:"email_address"`
				} `json:"actor"`
			} `json:"group"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(sample(t, "anthropic/teams/people-1.json")), &people); err != nil {
		t.Fatal(err)
	}
	bill, _ := readTheTeamsSample(t, sampleTeams(t), "people")
	names := 0
	for _, row := range people.Data {
		who := row.Group.Actor
		for _, name := range []string{who.ID, who.Name, who.Address} {
			if name == "" {
				continue
			}
			names++
			if strings.Contains(string(bill.File), name) {
				t.Fatalf("the file holds %q", name)
			}
		}
	}
	if names == 0 {
		t.Fatal("the sample names nobody")
	}
}

// shareRow is one row of the second answer, for a group of costRow.
func shareRow(day, product, actor, cents string) string {
	return fmt.Sprintf(`{"starting_at":"%[1]sT00:00:00Z","ending_at":"2027-01-12T00:00:00Z","group":{"workspace_id":"ws-1","api_key_id":"key-1","model":"model-1","product":%[2]q,"actor":%[3]s,"cost_type":"tokens","token_type":"output_tokens"},"cost":{"amount":"%[4]s","list_amount":"%[4]s","currency":"USD"}}`, day, product, actor, cents)
}

func actor(id, name, address string) string {
	return fmt.Sprintf(`{"type":"user_actor","user_id":%q,"name":%q,"email_address":%q}`, id, name, address)
}

func readShares(t *testing.T, file, tag string, costs []string, shares ...string) (Bill, error) {
	t.Helper()
	const stamp = "2027-01-13T04:00:00Z"
	client := &answers{bodies: map[string][]string{
		anthropicUsagePath:      {analyticsBody(stamp)},
		anthropicCostPath:       {analyticsBody(stamp, costs...), analyticsBody(stamp, shares...)},
		anthropicWorkspacesPath: {workspacesBody},
	}}
	from := reader(anthropic, client)
	if file != "" {
		teams, err := ReadTeams([]byte(file), tag)
		if err != nil {
			t.Fatal(err)
		}
		from.Teams = teams
	}
	return from.Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-13T06:00:00Z"))
}

// costsAndTags are the billed cost and the tags of each row, a line a row.
func costsAndTags(bill Bill) string {
	var said []string
	for _, line := range strings.Split(strings.TrimSpace(string(bill.File)), "\n")[1:] {
		cost, _, _ := strings.Cut(line, ",")
		_, tags, _ := strings.Cut(line, ",ws-1,One,")
		tags = strings.TrimSuffix(tags, ",tokens")
		said = append(said, cost+" "+strings.ReplaceAll(strings.Trim(tags, `"`), `""`, `"`))
	}
	return strings.Join(said, "\n")
}

func TestABatchIsDividedAmongThoseWhoRanBatchesAndNothingIsLost(t *testing.T) {
	const day = "2027-01-11"
	ada, bo := actor("u1", "Ada", "ada@example.com"), actor("u2", "Bo", "bo@example.com")
	standard := costOn(t, day, "1000")
	batch := strings.Replace(costOn(t, day, "200"), `"standard"`, `"batch"`, 1)
	const teams = "address,team\nADA@example.com,Web\nbo@example.com,Data\n"
	for _, test := range []struct {
		name          string
		file, tag     string
		costs, shares []string
		want          string
		apart         int
		withoutTeam   int
	}{
		{
			name: "the batch is one team's", file: teams, tag: "team", costs: []string{standard, batch},
			shares: []string{shareRow(day, "message_batches_api", bo, "200"), shareRow(day, "claude_code", ada, "300"), shareRow(day, "claude_code", bo, "700")},
			want:   "3 {\"team\":\"Web\",\"anthropic/product\":\"claude_code\"}\n7 {\"team\":\"Data\",\"anthropic/product\":\"claude_code\"}\n2.00 {\"team\":\"Data\",\"anthropic/product\":\"message_batches_api\"}",
		},
		{
			name: "a third takes what rounding leaves", file: teams, tag: "cost centre", costs: []string{costOn(t, day, "100")},
			shares: []string{shareRow(day, "a", ada, "33.4"), shareRow(day, "a", bo, "33.3"), shareRow(day, "a", "null", "33.3")},
			want:   "0.333 {\"anthropic/product\":\"a\"}\n0.333 {\"cost centre\":\"Data\",\"anthropic/product\":\"a\"}\n0.334 {\"cost centre\":\"Web\",\"anthropic/product\":\"a\"}",
		},
		{
			name: "the two answers differ", file: teams, tag: "team", costs: []string{standard},
			shares: []string{shareRow(day, "claude_code", ada, "999.99")},
			want:   "10.00 ", apart: 1,
		},
		{
			name: "somebody the file does not name", file: "team;address\nWeb;ada@example.com\n", tag: "team", costs: []string{standard},
			shares: []string{shareRow(day, "claude_code", bo, "1000")},
			want:   "10.00 {\"anthropic/product\":\"claude_code\"}", withoutTeam: 1,
		},
		{
			name: "people of one team are one row", file: "address,team\nada@example.com,Web\nu3,Web\n", tag: "team", costs: []string{standard},
			shares: []string{shareRow(day, "claude_code", ada, "400"), shareRow(day, "claude_code", actor("u3", "Cem", ""), "600")},
			want:   "10.00 {\"team\":\"Web\",\"anthropic/product\":\"claude_code\"}",
		},
	} {
		bill, err := readShares(t, test.file, test.tag, test.costs, test.shares...)
		if err != nil {
			t.Errorf("%s: %v", test.name, err)
			continue
		}
		if got := costsAndTags(bill); got != test.want || bill.Apart != test.apart || bill.WithoutTeam != test.withoutTeam {
			t.Errorf("%s: %d apart, %d with no team and\n%s\nwant %d, %d and\n%s", test.name, bill.Apart, bill.WithoutTeam, got, test.apart, test.withoutTeam, test.want)
		}
	}
}

func TestATeamCalledAsAPersonIsRefused(t *testing.T) {
	const day = "2027-01-11"
	costs := []string{costOn(t, day, "1000")}
	shares := []string{shareRow(day, "claude_code", actor("u1", "Ada Byron", "ada@example.com"), "400"), shareRow(day, "claude_code", actor("u2", "Bo", "bo@example.com"), "600")}
	for _, team := range []string{"ada byron", "U2", "Bo"} {
		_, err := readShares(t, "address,team\nada@example.com,Web\nbo@example.com,"+team+"\n", "team", costs, shares...)
		if reasonOf(err) != Refused || !strings.Contains(err.Error(), "line 3 of the file of teams") || strings.Contains(err.Error(), team) {
			t.Errorf("%s: error %v, want line 3 refused and nobody named", team, err)
		}
	}
}

func TestAFileOfTeamsIsReadWholeOrRefusedWithoutACellOfIt(t *testing.T) {
	for name, file := range map[string]string{
		"a comma":              "address,team\nada@example.com,Web\nbo@example.com,\n",
		"a spreadsheet's file": "\ufeffteam;address\r\nWeb; ada@example.com \r\n;bo@example.com\r\n;\r\n",
	} {
		teams, err := ReadTeams([]byte(file), " team ")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if teams.Tag != "team" || teams.of(person{address: "Ada@Example.com"}).team != "Web" || teams.of(person{address: "bo@example.com"}).team != "" || teams.OfOne() != 1 {
			t.Errorf("%s was read as %+v", name, teams)
		}
	}
	const cell = "ada@example.com"
	for file, says := range map[string]string{
		"":                                       "it is empty",
		"address,team\n":                         "it names nobody",
		cell + ",Web\n":                          "its first line must be address,team",
		"address,team,cost\n":                    "its first line must be address,team",
		"address;team\n" + cell + ",Web\n":       "line 2 has more or fewer columns than the first line",
		"address,team\n\n" + cell + ",a\"b\n":    "line 3 has a quotation mark where none can stand",
		"address,team\n,Web\n":                   "line 2 has a team and no address",
		"address,team\n" + cell + ",\"We\nb\"\n": "line 2 holds a control character or a line break",
		"address,team\nWeb," + cell + "\n":       "line 2 has an address where the team stands",
		"address,team\n" + cell + ",A\nADA@example.com,B\n": "line 3 names a person whom line 2 names already",
		"address,team\n" + cell + ",\xff\n":                 "it is no UTF-8 text",
	} {
		_, err := ReadTeams([]byte(file), "team")
		if err == nil || !strings.Contains(err.Error(), says) || strings.Contains(strings.ToLower(err.Error()), cell) {
			t.Errorf("%q: error %v, want %q and no address", file, err, says)
		}
	}
	for tag, taken := range map[string]bool{"team": true, "cost centre": true, "": false, " ": false, "a\nb": false, "anthropic/product": false} {
		if got := CheckTeamTag(tag) == nil; got != taken {
			t.Errorf("the tag %q is taken: %t, want %t", tag, got, taken)
		}
	}
}

func TestWhoeverTheListLacksIsAddedAndNoLineOfItChanges(t *testing.T) {
	people := People{
		"u1": {"u1", "Ada", "Ada@example.com"}, "u2": {"u2", "Bo", "bo@example.com"},
		// One person under two ids has one address, and one has none.
		"u3": {"u3", "Bo", "BO@example.com"}, "u4": {"u4", "Cem", ""},
	}
	for name, test := range map[string]struct {
		held, want   string
		all, without int
	}{
		"a new file":           {"", "address,team\nAda@example.com,\nbo@example.com,\nu4,\n", 3, 3},
		"headings alone":       {"address,team\n", "Ada@example.com,\nbo@example.com,\nu4,\n", 3, 3},
		"a team stands":        {"address,team\nada@example.com, Web\nleft@example.com,Data\n", "bo@example.com,\nu4,\n", 4, 2},
		"a spreadsheet's file": {"\ufeffteam;address\r\nWeb;ada@example.com\r\n;bo@example.com", "\r\n;u4\r\n", 3, 2},
		"everyone stands":      {"address,team\nada@example.com,Web\nbo@example.com,Web\nU4,", "", 3, 1},
	} {
		list, err := NewList(), error(nil)
		if test.held != "" {
			list, err = ReadList([]byte(test.held))
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		before, _ := list.Count()
		lines, added, err := list.Missing(people)
		// Two ids can stand for one line, which either of them may write.
		if err != nil || !strings.EqualFold(string(lines), test.want) {
			t.Errorf("%s: error %v and the lines %q, want %q", name, err, lines, test.want)
		}
		if all, without := list.Count(); all != test.all || without != test.without || added != all-before {
			t.Errorf("%s: %d added, %d in all, %d with no team, want %d in all and %d", name, added, all, without, test.all, test.without)
		}
		again, err := ReadList([]byte(test.held + string(lines)))
		if err != nil {
			t.Errorf("%s: the longer file cannot be read: %v", name, err)
			continue
		}
		if lines, added, err := again.Missing(people); err != nil || added != 0 || len(lines) != 0 {
			t.Errorf("%s: a second run adds %d and %q, error %v", name, added, lines, err)
		}
	}
	if _, _, err := NewList().Missing(People{"a\nb": {id: "a\nb"}}); reasonOf(err) != AnswerNotRead {
		t.Errorf("a name of two lines is taken: %v", err)
	}
}

func TestPeopleAreAskedForByTheMonthAndReadToTheLastPage(t *testing.T) {
	row := func(actor string) string {
		return `{"starting_at":"2027-01-01T00:00:00Z","ending_at":"2027-01-13T00:00:00Z","group":{"actor":` + actor + `},"cost":{"amount":"1","list_amount":"1","currency":"USD"}}`
	}
	const stamp = "2027-01-13T04:00:00Z"
	first := strings.Replace(analyticsBody(stamp, row(actor("u1", "Ada", "ada@example.com")), row("null")), `"has_more":false,"next_page":null`, `"has_more":true,"next_page":"p2"`, 1)
	client := &answers{bodies: map[string][]string{anthropicCostPath: {
		first,
		analyticsBody(stamp, row(`{"type":"service_account_actor","service_account_id":"svac_1","name":"Robot"}`), row(actor("", "", "bo@example.com"))),
	}}}
	people := People{}
	now := at(t, "2027-01-13T06:00:00Z")
	if err := reader(anthropic, client).AddPeople(t.Context(), people, MonthOf(now), now); err != nil {
		t.Fatal(err)
	}
	if len(people) != 2 || people["u1"].address != "ada@example.com" || people["bo@example.com"].id == "" {
		t.Errorf("the people are %v", people)
	}
	if len(client.asked) != 2 {
		t.Fatalf("%d questions, want 2", len(client.asked))
	}
	asked := client.asked[0].URL.Query()
	if got := asked["group_by[]"]; !slices.Equal(got, []string{"actor"}) || asked.Has("time_bucket_width") || asked.Get("ending_at") != "2027-01-13T00:00:00Z" {
		t.Errorf("the question is %v", asked)
	}

	client = &answers{bodies: map[string][]string{anthropicCostPath: {analyticsBody(stamp, `{"group":{}}`)}}}
	if err := reader(anthropic, client).AddPeople(t.Context(), people, MonthOf(now), now); reasonOf(err) != AnswerNotRead {
		t.Errorf("an answer that names no actor is taken: %v", err)
	}
	client = &answers{}
	first1 := at(t, "2027-01-01T06:00:00Z")
	if err := reader(anthropic, client).AddPeople(t.Context(), people, MonthOf(first1), first1); err != nil || len(client.asked) != 0 {
		t.Errorf("a month with no whole day is asked for %d times: %v", len(client.asked), err)
	}
}
