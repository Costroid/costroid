package bill

import (
	"encoding/csv"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"
)

// cellsOf are the cells of each row of a bill under these columns, a line a
// row.
func cellsOf(t *testing.T, bill Bill, columns ...string) string {
	t.Helper()
	if bill.File == nil {
		return ""
	}
	rows, err := csv.NewReader(strings.NewReader(string(bill.File))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, row := range rows[1:] {
		var cells []string
		for _, column := range columns {
			at := slices.Index(rows[0], column)
			if at < 0 {
				t.Fatalf("the file has no column %s", column)
			}
			cells = append(cells, row[at])
		}
		lines = append(lines, strings.Join(cells, " "))
	}
	return strings.Join(lines, "\n")
}

// billedAt gives a row whose two amounts are alike a billed amount of its own, in
// cents.
func billedAt(row, cents string) string {
	head, tail, _ := strings.Cut(row, `"amount":"`)
	_, tail, _ = strings.Cut(tail, `"`)
	return head + `"amount":"` + cents + `"` + tail
}

// usageOn is one usage row of the group of costRow at a service tier.
func usageOn(t *testing.T, day, tier string, output int) string {
	t.Helper()
	from := at(t, day+"T00:00:00Z")
	return fmt.Sprintf(`{"starting_at":"%sT00:00:00Z","ending_at":"%sT00:00:00Z","group":{"workspace_id":"ws-1","api_key_id":"key-1","model":"model-1","service_tier":%q,"speed":null},"usage":{"uncached_input_tokens":0,"cache_creation":{"ephemeral_1h_input_tokens":0,"ephemeral_5m_input_tokens":0},"cache_read_input_tokens":0,"output_tokens":%d,"server_tool_use":{"web_search_requests":0}}}`,
		day, from.AddDate(0, 0, 1).Format(time.DateOnly), tier, output)
}

// readPages reads January 2027 from whole answers: the usage, and the pages of
// the cost answer with those of the answer by product after them.
func readPages(t *testing.T, usage string, costs ...string) (Bill, error) {
	t.Helper()
	client := &answers{bodies: map[string][]string{
		anthropicUsagePath:      {usage},
		anthropicCostPath:       costs,
		anthropicWorkspacesPath: {workspacesBody},
	}}
	return reader(anthropic, client).Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-13T06:00:00Z"))
}

const wholeStamp = "2027-01-13T04:00:00Z"

// A company pays 10 % less, and all of it was taken off what one team used. Of
// USD 1.00 at list price each team used half: USD 0.90 was billed, 0.30 for Web
// and 0.60 for Data. The 1,001 tokens have one list price, so each team used
// half of them, and the odd one goes to the first of the two.
func TestADiscountOfOneTeamStaysWithThatTeam(t *testing.T) {
	const day = "2027-01-11"
	ada, bo := actor("u1", "Ada", "ada@example.com"), actor("u2", "Bo", "bo@example.com")
	teams, err := ReadTeams([]byte("address,team\nada@example.com,Web\nbo@example.com,Data\n"), "team")
	if err != nil {
		t.Fatal(err)
	}
	// Which of the two is read first is left to chance, so it is read often.
	for range 8 {
		client := &answers{bodies: map[string][]string{
			anthropicUsagePath: {analyticsBody(wholeStamp, usageOn(t, day, "standard", 1001))},
			anthropicCostPath: {
				analyticsBody(wholeStamp, billedAt(costOn(t, day, "100"), "90")),
				analyticsBody(wholeStamp, billedAt(shareRow(day, "a", ada, "50"), "30"), billedAt(shareRow(day, "a", bo, "50"), "60"), shareRow(day, "b", ada, "0")),
			},
			anthropicWorkspacesPath: {workspacesBody},
		}}
		from := reader(anthropic, client)
		from.Teams = teams
		bill, err := from.Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-13T06:00:00Z"))
		if err != nil {
			t.Fatal(err)
		}
		const want = `0.3 0.5 500 {"team":"Web","anthropic/product":"a"}` + "\n" + `0.6 0.5 501 {"team":"Data","anthropic/product":"a"}`
		if got := cellsOf(t, bill, "BilledCost", "ListCost", "ConsumedQuantity", "Tags"); got != want {
			t.Fatalf("the rows are\n%s\nwant\n%s", got, want)
		}
	}
}

// What a discount brought to nothing for one product is still that product's
// use at list price, and what has no list price is still money.
func TestAPartWithOneAmountOfTwoKeepsItsRow(t *testing.T) {
	const day = "2027-01-11"
	bill, err := readShares(t, "", "", []string{billedAt(costOn(t, day, "100"), "60")},
		billedAt(shareRow(day, "a", "null", "40"), "0"), billedAt(shareRow(day, "b", "null", "60"), "50"), billedAt(shareRow(day, "c", "null", "0"), "10"))
	if err != nil {
		t.Fatal(err)
	}
	const want = `0 0.4 {"anthropic/product":"a"}` + "\n" + `0.1 0 {"anthropic/product":"c"}` + "\n" + `0.5 0.6 {"anthropic/product":"b"}`
	if got := cellsOf(t, bill, "BilledCost", "ListCost", "Tags"); got != want {
		t.Errorf("the rows are\n%s\nwant\n%s", got, want)
	}
}

func TestAChargeCarriesNoTagWhereOneOfItsTwoAmountsDiffers(t *testing.T) {
	const day = "2027-01-11"
	for name, share := range map[string]string{
		"the billed amount": billedAt(shareRow(day, "a", "null", "100"), "89"),
		"the list price":    billedAt(shareRow(day, "a", "null", "99"), "90"),
	} {
		bill, err := readShares(t, "", "", []string{billedAt(costOn(t, day, "100"), "90")}, share)
		if got := cellsOf(t, bill, "BilledCost", "ListCost", "Tags"); err != nil || got != "0.90 1.00 " || bill.Apart != 1 {
			t.Errorf("%s: %d apart and %q, error %v; want 1 and the charge as it is", name, bill.Apart, got, err)
		}
	}
}

// Of USD 10.00 at the standard tier and 2.00 of batches, the second answer
// gives batches 1.00. The two do not agree on what a batch is, so each charge
// is divided 1 to 11, to twelve decimals, and the larger part takes the rest.
func TestABatchTheTwoAnswersStateDifferentlyIsDividedAsTheWholeIs(t *testing.T) {
	const day = "2027-01-11"
	batch := strings.Replace(costOn(t, day, "200"), `"standard"`, `"batch"`, 1)
	bill, err := readShares(t, "", "", []string{costOn(t, day, "1000"), batch},
		shareRow(day, "claude_code", "null", "1100"), shareRow(day, "message_batches_api", "null", "100"))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(cellsOf(t, bill, "BilledCost", "Tags"), "\n")
	slices.Sort(got)
	want := []string{
		`0.166666666666 {"anthropic/product":"message_batches_api"}`,
		`0.833333333333 {"anthropic/product":"message_batches_api"}`,
		`1.833333333334 {"anthropic/product":"claude_code"}`,
		`9.166666666667 {"anthropic/product":"claude_code"}`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("the rows are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAPartKeepsEveryDecimalThatAnAmountStates(t *testing.T) {
	const day = "2027-01-11"
	bill, err := readShares(t, "", "", []string{costOn(t, day, "33.33333333333333")},
		shareRow(day, "a", "null", "11.11111111111111"), shareRow(day, "b", "null", "22.22222222222222"))
	if got := cellsOf(t, bill, "BilledCost"); err != nil || got != "0.1111111111111111\n0.2222222222222222" {
		t.Errorf("the parts are %q, error %v", got, err)
	}
}

// Anthropic answers for the cost and for the use apart, and a page of an
// answer can be older than the one before. A day is whole where every one of
// them is.
func TestTheBillEndsWhereTheOldestOfTheAnswersIsWhole(t *testing.T) {
	const older = "2027-01-12T20:00:00Z"
	first, last := costOn(t, "2027-01-11", "100"), costOn(t, "2027-01-12", "250")
	paged := strings.Replace(analyticsBody(wholeStamp, first), `"has_more":false,"next_page":null`, `"has_more":true,"next_page":"p2"`, 1)
	for name, test := range map[string]struct {
		usage string
		costs []string
	}{
		"the use is older":        {analyticsBody(older), []string{analyticsBody(wholeStamp, first, last)}},
		"the cost is older":       {analyticsBody(wholeStamp), []string{analyticsBody(older, first, last)}},
		"the last page is older":  {analyticsBody(wholeStamp), []string{paged, analyticsBody(older, last)}},
		"the first page is older": {analyticsBody(wholeStamp), []string{strings.Replace(paged, wholeStamp, older, 1), analyticsBody(wholeStamp, last)}},
	} {
		bill, err := readPages(t, test.usage, append(test.costs, analyticsBody(wholeStamp))...)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if through := bill.Through.Format(time.DateOnly); cellsOf(t, bill, "BilledCost") != "1.00" || through != "2027-01-11" {
			t.Errorf("%s: %q through %s, want 1.00 through 2027-01-11", name, cellsOf(t, bill, "BilledCost"), through)
		}
	}
	// Where nothing says how far the use is whole, the cost does.
	bill, err := readPages(t, analyticsBody("null"), analyticsBody(older, first, last), analyticsBody(wholeStamp))
	if err != nil || bill.Rows != 1 {
		t.Errorf("no word on the use: %d rows, error %v, want 1", bill.Rows, err)
	}
}

func TestOnlyWhatStatesNoMoneyAndNoUseIsLeftOut(t *testing.T) {
	const day = "2027-01-11"
	priority := strings.Replace(costOn(t, day, "0"), `"standard"`, `"priority"`, 1)
	for name, test := range map[string]struct{ cost, usage, want string }{
		"nothing":                       {costOn(t, day, "0"), "", ""},
		"use that costs nothing":        {costOn(t, day, "0"), usageOn(t, day, "standard", 5), "0.00 0.00 5"},
		"use under a commitment":        {priority, usageOn(t, day, "priority", 5), ""},
		"a commitment that is no whole": {billedAt(priority, "1"), usageOn(t, day, "priority", 5), "0.01 0.00 5"},
		"a discount of all of it":       {billedAt(costOn(t, day, "100"), "0"), "", "0.00 1.00 "},
		"a price with no list price":    {billedAt(costOn(t, day, "0"), "100"), "", "1.00 0.00 "},
		// The run of code names no model, and its hours are in no answer.
		"a cost that no use explains": {strings.NewReplacer(`"tokens"`, `"code_execution"`, `"output_tokens"`, `null`, `"model-1"`, `null`).Replace(costOn(t, day, "100")), strings.Replace(usageOn(t, day, "standard", 5), `"model-1"`, `null`, 1), "1.00 1.00 "},
	} {
		usage := analyticsBody(wholeStamp)
		if test.usage != "" {
			usage = analyticsBody(wholeStamp, test.usage)
		}
		bill, err := readPages(t, usage, analyticsBody(wholeStamp, test.cost), analyticsBody(wholeStamp))
		if got := cellsOf(t, bill, "BilledCost", "ListCost", "ConsumedQuantity"); err != nil || got != test.want {
			t.Errorf("%s: %q, error %v, want %q", name, got, err, test.want)
		}
	}
}

func TestAnAnswerThatIsNotTheWholeReportIsRefused(t *testing.T) {
	const day = "2027-01-11"
	cost, use := analyticsBody(wholeStamp, costOn(t, day, "100")), analyticsBody(wholeStamp, usageOn(t, day, "standard", 5))
	broken := map[string]func(string) string{
		"more after its end": func(body string) string { return body + "}" },
		"no rows stated":     func(body string) string { return strings.Replace(body, `"data":`, `"rows":`, 1) },
		"no word on more":    func(body string) string { return strings.Replace(body, `"has_more":false,`, "", 1) },
		"no stamp":           func(body string) string { return strings.Replace(body, `"data_refreshed_at"`, `"at"`, 1) },
	}
	for name, breaks := range broken {
		if _, err := readPages(t, breaks(use), cost, analyticsBody(wholeStamp)); reasonOf(err) != AnswerNotRead {
			t.Errorf("a use with %s: error %v, want the answer refused", name, err)
		}
		if _, err := readPages(t, use, breaks(cost), analyticsBody(wholeStamp)); reasonOf(err) != AnswerNotRead {
			t.Errorf("a cost with %s: error %v, want the answer refused", name, err)
		}
	}
	row := usageOn(t, day, "standard", 5)
	for name, rows := range map[string][]string{
		"a row twice":            {row, row},
		"a day of another month": {usageOn(t, "2026-12-31", "standard", 5)},
		"a day not over yet":     {usageOn(t, "2027-01-13", "standard", 5)},
		"no speed":               {strings.Replace(row, `,"speed":null`, "", 1)},
		"no tier":                {strings.Replace(row, `"service_tier":"standard",`, "", 1)},
		"no model":               {strings.Replace(row, `"model":"model-1",`, "", 1)},
		"no workspace":           {strings.Replace(row, `"workspace_id":"ws-1",`, "", 1)},
		"half a token":           {strings.Replace(row, `"output_tokens":5`, `"output_tokens":5.5`, 1)},
	} {
		if _, err := readPages(t, analyticsBody(wholeStamp, rows...), cost, analyticsBody(wholeStamp)); reasonOf(err) != AnswerNotRead {
			t.Errorf("a use of %s: error %v, want the answer refused", name, err)
		}
	}
	share := shareRow(day, "a", "null", "100")
	for name, row := range map[string]string{
		"another month":  strings.Replace(strings.Replace(share, "2027-01-11", "2026-12-31", 1), "2027-01-12", "2027-01-01", 1),
		"no product":     strings.Replace(share, `"product":"a",`, "", 1),
		"no list price":  strings.Replace(share, `"list_amount":"100",`, "", 1),
		"no amount":      strings.Replace(share, `"amount":"100",`, "", 1),
		"no currency":    strings.Replace(share, `,"currency":"USD"`, "", 1),
		"hours of a day": strings.Replace(share, "2027-01-11T00", "2027-01-11T06", 1),
	} {
		if _, err := readPages(t, use, cost, analyticsBody(wholeStamp, row)); reasonOf(err) != AnswerNotRead {
			t.Errorf("a product's cost with %s: error %v, want the answer refused", name, err)
		}
	}
}

func TestAShareThatNamesNoPersonIsRefusedWhereTeamsAreWanted(t *testing.T) {
	const day = "2027-01-11"
	nobody := strings.Replace(shareRow(day, "a", "null", "100"), `"actor":null,`, "", 1)
	costs := []string{costOn(t, day, "100")}
	if _, err := readShares(t, "address,team\nada@example.com,Web\n", "team", costs, nobody); reasonOf(err) != AnswerNotRead {
		t.Errorf("with teams: error %v, want the answer refused", err)
	}
	if bill, err := readShares(t, "", "", costs, nobody); err != nil || bill.Rows != 1 {
		t.Errorf("without teams: %d rows, error %v, want 1", bill.Rows, err)
	}
}

func TestTheLargestPartTakesWhatRoundingLeaves(t *testing.T) {
	for want, weights := range map[string][]int64{
		"[3 7]":     {1, 2},
		"[7 3]":     {2, 1},
		"[4 3 3]":   {1, 1, 1},
		"[1 5 3 1]": {1, 2, 2, 1},
	} {
		var of []*big.Int
		for _, weight := range weights {
			of = append(of, big.NewInt(weight))
		}
		if got := fmt.Sprint(inParts(big.NewInt(10), of)); got != want {
			t.Errorf("10 by %v is %s, want %s", weights, got, want)
		}
	}
}

func TestAListOfNamesThatIsNotWholeIsRefused(t *testing.T) {
	for name, body := range map[string]string{
		"more after its end": workspacesBody + "}",
		"no names stated":    `{"has_more":false}`,
		"no word on more":    `{"data":[{"id":"ws-1","name":"One"}]}`,
		"an id twice":        `{"data":[{"id":"ws-1","name":"One"},{"id":"ws-1","name":"Two"}],"has_more":false}`,
		"a name of no id":    `{"data":[{"id":"ws-1","name":"One"},{"name":"Two"}],"has_more":false}`,
	} {
		client := &answers{bodies: map[string][]string{
			anthropicUsagePath:      {analyticsBody(wholeStamp)},
			anthropicCostPath:       {analyticsBody(wholeStamp, costOn(t, "2027-01-11", "100")), analyticsBody(wholeStamp)},
			anthropicWorkspacesPath: {body},
		}}
		if _, err := reader(anthropic, client).Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-13T06:00:00Z")); reasonOf(err) != AnswerNotRead {
			t.Errorf("%s: error %v, want the list refused", name, err)
		}
	}
}

// openAIDay is one day of OpenAI's report, whose first instant is given in
// seconds.
func openAIDay(from int64, results string) string {
	return fmt.Sprintf(`{"start_time":%d,"end_time":%d,"results":[%s]}`, from, from+86400, results)
}

func TestOpenAIsDaysCountOnceInWhateverOrderTheyStand(t *testing.T) {
	const (
		tenth, eleventh, twelfth = 1799539200, 1799625600, 1799712000
		dollar                   = `{"amount":{"value":1,"currency":"usd"},"line_item":"a","project_id":null}`
	)
	read := func(days ...string) (Bill, *answers, error) {
		body := fmt.Sprintf(`{"data":[%s],"has_more":false,"next_page":null}`, strings.Join(days, ","))
		client := &answers{bodies: map[string][]string{openAICostsPath: {body}}}
		bill, err := reader(openAI, client).Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-13T06:00:00Z"))
		return bill, client, err
	}
	bill, client, err := read(openAIDay(eleventh, dollar), openAIDay(tenth, dollar), openAIDay(twelfth, ""))
	if asked := client.asked[0].URL.Query(); asked.Get("start_time") != "1798761600" || asked.Get("end_time") != "1799798400" {
		t.Errorf("asked from %s until %s, want from 1 January to today's first instant", asked.Get("start_time"), asked.Get("end_time"))
	}
	if through := bill.Through.Format(time.DateOnly); err != nil || bill.Rows != 2 || through != "2027-01-11" {
		t.Errorf("%d rows through %s, error %v, want 2 through 2027-01-11, the last day with a cost", bill.Rows, through, err)
	}
	for name, days := range map[string][]string{
		"a day twice":           {openAIDay(tenth, dollar), openAIDay(tenth, dollar)},
		"a day of 2026":         {openAIDay(1798675200, dollar)},
		"today":                 {openAIDay(1799798400, dollar)},
		"a day of noon to noon": {openAIDay(tenth+43200, dollar)},
		"two days as one":       {strings.Replace(openAIDay(tenth, dollar), "1799625600", "1799712000", 1)},
		"a day with no end":     {fmt.Sprintf(`{"start_time":%d,"results":[%s]}`, tenth, dollar)},
		"a day of no results":   {fmt.Sprintf(`{"start_time":%d,"end_time":%d,"results":null}`, tenth, eleventh)},
		"no project stated":     {openAIDay(tenth, strings.Replace(dollar, `,"project_id":null`, "", 1))},
		"no amount":             {openAIDay(tenth, `{"line_item":"a","project_id":null}`)},
		"an amount of no money": {openAIDay(tenth, strings.Replace(dollar, "usd", "tokens", 1))},
		"a list price below 0":  {openAIDay(tenth, strings.Replace(dollar, `"line_item"`, `"list_amount":{"value":-2,"currency":"usd"},"line_item"`, 1))},
	} {
		if _, _, err := read(days...); reasonOf(err) != AnswerNotRead {
			t.Errorf("%s: error %v, want the answer refused", name, err)
		}
	}
}

func TestOpenAIsListPriceStandsBesideWhatWasBilled(t *testing.T) {
	bill, err := readCosts(t, `{"amount":{"value":1.5,"currency":"usd"},"list_amount":{"value":2.25,"currency":"USD"},"line_item":"a","project_id":null}`)
	if got := cellsOf(t, bill, "BilledCost", "ListCost", "BillingCurrency"); err != nil || got != "1.5 2.25 USD" {
		t.Errorf("the row is %q, error %v, want 1.5 billed of 2.25", got, err)
	}
}

func TestOpenAIsAnswerThatIsNotTheWholeReportIsRefused(t *testing.T) {
	whole := openAIBody("")
	for name, body := range map[string]string{
		"more after its end": whole + "}",
		"no days stated":     `{"has_more":false}`,
		"no word on more":    strings.Replace(whole, `"has_more":false,`, "", 1),
	} {
		client := &answers{bodies: map[string][]string{openAICostsPath: {body}}}
		if _, err := reader(openAI, client).Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-13T06:00:00Z")); reasonOf(err) != AnswerNotRead {
			t.Errorf("%s: error %v, want the answer refused", name, err)
		}
	}
}

func TestAMonthIsAMonthInUTC(t *testing.T) {
	// In Istanbul the year began three hours before.
	if month := MonthOf(at(t, "2027-01-01T02:59:59+03:00")); month.String() != "2026-12" {
		t.Errorf("the month is %s, want 2026-12", month)
	}
	// On 1 June 2026 the December before is within a year, and Anthropic's
	// answers begin with 2026. OpenAI bounds nothing.
	now, december := at(t, "2026-06-01T00:00:00Z"), MonthOf(at(t, "2025-12-01T00:00:00Z"))
	if anthropic.Reaches(december, now) || !openAI.Reaches(december, now) {
		t.Error("December 2025 is read from Anthropic, or not from OpenAI")
	}
}

func TestLessThanADollarBelowZeroIsNoCharge(t *testing.T) {
	for _, credit := range []figure{"-0.5", "-5e-3"} {
		if got, ok := credit.exact(0); ok {
			t.Errorf("%s was read as a charge of %s", credit, got)
		}
	}
}

func TestAnAccountWithBothNamesIsTaken(t *testing.T) {
	if err := (Account{"org-1", "Account One"}).Check(); err != nil {
		t.Error(err)
	}
}

func TestWhoeverIsAddedStandsInTheOrderOfTheAddresses(t *testing.T) {
	people := People{"u1": {"u1", "Cem", "cem@example.com"}, "u2": {"u2", "Ada", "Ada@example.com"}, "u3": {"u3", "Bo", "bo@example.com"}}
	lines, added, err := NewList().Missing(people)
	if want := "address,team\nAda@example.com,\nbo@example.com,\ncem@example.com,\n"; err != nil || added != 3 || string(lines) != want {
		t.Errorf("%d lines %q, error %v, want 3 lines %q", added, lines, err, want)
	}
	for _, heading := range []string{"address,group\n", "name,team\n"} {
		if _, err := ReadList([]byte(heading)); err == nil {
			t.Errorf("the heading %q is taken", heading)
		}
	}
}

func TestATeamOfOnePersonIsCountedAndNoTeamIsNot(t *testing.T) {
	teams, err := ReadTeams([]byte("address,team\nada@example.com,Web\nbo@example.com,Data\ncem@example.com,Data\ndan@example.com,\n"), "team")
	if err != nil || teams.OfOne() != 1 {
		t.Errorf("%d teams of one person, error %v, want 1", teams.OfOne(), err)
	}
}

func TestTheFirstLineThatNamesAPersonAsATeamIsTheOneSaid(t *testing.T) {
	people := People{"u1": {"u1", "Ada", "ada@example.com"}, "u2": {"u2", "Bo", "bo@example.com"}, "u3": {"u3", "Cem", "cem@example.com"}}
	teams, err := ReadTeams([]byte("address,team\nada@example.com,Web\nbo@example.com,Cem\ncem@example.com,Ada\n"), "team")
	if err != nil {
		t.Fatal(err)
	}
	for range 16 {
		if _, err := teams.hold(people); err == nil || !strings.Contains(err.Error(), "line 3 of") {
			t.Fatalf("error %v, want line 3", err)
		}
	}
}
