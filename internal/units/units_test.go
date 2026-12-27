package units

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func date(t *testing.T, text string) time.Time {
	t.Helper()
	day, err := time.Parse(time.DateOnly, text)
	if err != nil {
		t.Fatal(err)
	}
	return day
}

// written writes the days as one line: each day, then its names and counts.
func written(file File) string {
	var days []string
	for _, day := range file.Days {
		text := day.String()
		for _, count := range day.Counts {
			text += " " + count.Name + "=" + count.Count
		}
		days = append(days, text)
	}
	return strings.Join(days, "; ")
}

func TestReadTakesWhatDatabaseClientsWrite(t *testing.T) {
	for name, test := range map[string]struct{ file, want string }{
		"psql --csv":                   {"product,orders\nshop,1840\ndata,12\n", "2027-01-04 shop=1840 data=12"},
		"psql with no headings":        {"shop|1840\ndata|12\n", "2027-01-04 shop=1840 data=12"},
		"mysql --batch":                {"product\torders\nshop\t1840\n", "2027-01-04 shop=1840"},
		"a sheet with semicolons":      {"\ufeffproduct;orders\r\nshop, blue;1840\r\n", "2027-01-04 shop, blue=1840"},
		"a name with a comma":          {"\"shop, blue\",1840\n", "2027-01-04 shop, blue=1840"},
		"a name of digits":             {"4711,1840\n", "2027-01-04 4711=1840"},
		"spaces after commas":          {"shop, 1840\n", "2027-01-04 shop=1840"},
		"a day in each line":           {"day,product,orders\n2027-01-03,shop,2\n2027-01-02,shop,1\n", "2027-01-02 shop=1; 2027-01-03 shop=2"},
		"a day cut to midnight":        {"2027-01-03 00:00:00+00,shop,2\n2027-01-02T00:00:00.000Z,shop,1\n", "2027-01-02 shop=1; 2027-01-03 shop=2"},
		"a sum with its zeros":         {"shop,12.5000000000000000\ndata,0.123456789012\n", "2027-01-04 shop=12.500000000000 data=0.123456789012"},
		"a zero":                       {"shop,0\n", "2027-01-04 shop=0"},
		"upper case is a name's own":   {"Shop,1\nshop,2\n", "2027-01-04 Shop=1 shop=2"},
		"headings the reader can name": {"region,count\nshop,1\n", "2027-01-04 shop=1"},
		"a mark inside a quoted name":  {"\"shop|blue\",1840\n", "2027-01-04 shop|blue=1840"},
		"the longest name":             {strings.Repeat("é", maxName) + ",1\n", "2027-01-04 " + strings.Repeat("é", maxName) + "=1"},
	} {
		file, err := Read([]byte(test.file), date(t, "2027-01-04"), nil)
		if got := written(file); err != nil || got != test.want {
			t.Errorf("%s: %q, error %v, want %q", name, got, err, test.want)
		}
	}
}

func TestReadRefusesWhatIsNoCountAndNamesItsLine(t *testing.T) {
	many := strings.Repeat("a", maxName+1)
	var names strings.Builder
	for i := range MaxNames + 1 {
		fmt.Fprintf(&names, "name-%d,1\n", i)
	}
	for name, test := range map[string]struct{ file, want string }{
		"a JSON list":                   {`[["shop",1]]`, "it holds JSON: write lines of a name and a count, such as checkout,1840"},
		"headings twice":                {"product,orders\nproduct,orders\n", `line 2: "orders" is no count: write digits alone, with a point before at most 12 decimals, such as 1840`},
		"nothing":                       {"\n \n", "it is empty, so the query that wrote it may have failed"},
		"JSON":                          {`{"counts":[]}`, "it holds JSON: write lines of a name and a count, such as checkout,1840"},
		"no UTF-8":                      {"caf\xe9,1\n", "it is no UTF-8 text"},
		"one column":                    {"1840\n", "line 1: it needs two columns, a name and a count, or three, a day, a name and a count"},
		"columns that change":           {"shop,1\ndata,2,3\n", "line 2: it holds more or fewer columns than the first line"},
		"a separator of thousands":      {"product;orders\nshop;1.840,5\n", `line 2: "1.840,5" is no count: write digits alone, with a point before at most 12 decimals, such as 1840`},
		"money in the first line":       {"shop;€ 24\n", `line 1: "€ 24" is no count: write digits alone, with a point before at most 12 decimals, such as 1840`},
		"no number in the first line":   {"shop,NULL\ndata,1\n", `line 1: "NULL" is no count: write digits alone, with a point before at most 12 decimals, such as 1840`},
		"nothing counted":               {"shop,\ndata,1\n", `line 1: "" is no count: write digits alone, with a point before at most 12 decimals, such as 1840`},
		"less than none":                {"shop,-1\n", `line 1: "-1" is no count: write digits alone, with a point before at most 12 decimals, such as 1840`},
		"thirteen decimals":             {"shop,0.1234567890123\n", `line 1: "0.1234567890123" is no count: write digits alone, with a point before at most 12 decimals, such as 1840`},
		"a unit beside the count":       {"shop,12k\ndata,1\n", `line 1: "12k" is no count: write digits alone, with a point before at most 12 decimals, such as 1840`},
		"a day in another style":        {"4/1/27,shop,1\n", `line 1: "4/1/27" is no day: write it as 2027-01-04`},
		"no name":                       {"shop,1\n,2\n", "line 2: the name is empty: leave such units out in the query, or give them the name that the bill has for them"},
		"a long name":                   {many + ",1\n", "line 1: the name is longer than 512 characters"},
		"a name of two lines":           {"\"a\nb\",1\n", "line 1: the name holds a control character"},
		"a name twice":                  {"shop,1\ndata,1\nshop,2\n", `line 3: "shop" stands on line 1 already: add the two up in the query`},
		"a day that is none":            {"2027-02-30,shop,1\n", `line 1: "2027-02-30" is no day: write it as 2027-01-04`},
		"a time inside a day":           {"2027-01-03 07:00:00,shop,1\n", `line 1: "2027-01-03 07:00:00" is no day: write it as 2027-01-04`},
		"midnight somewhere else":       {"2027-01-03 00:00:00+03,shop,1\n", `line 1: "2027-01-03 00:00:00+03" is no day: write it as 2027-01-04`},
		"headings alone":                {"product,orders\n", "it holds headings and no count: say with --names which names had none"},
		"headings of days alone":        {"day,product,orders\n", "it holds headings and no day"},
		"a day far off":                 {"2027-01-01,shop,1\n2028-02-05,shop,1\n", "it reaches from 2027-01-01 to 2028-02-05: send at most 400 days at once"},
		"more names than a day takes":   {names.String(), "2027-01-04 holds 201 names, and a day takes 200"},
		"a quotation mark in its place": {"5\" disk,1\n", `line 1: a quotation mark stands where none can: write "" for one in a name, and put the name in quotation marks`},
	} {
		if _, err := Read([]byte(test.file), date(t, "2027-01-04"), nil); err == nil || err.Error() != test.want {
			t.Errorf("%s: %v, want %q", name, err, test.want)
		}
	}
}

func TestANameThatADayLeavesOutCountsNoneOnIt(t *testing.T) {
	names := []string{"shop", "mail"}
	for name, test := range map[string]struct{ file, want string }{
		"one day":                {"shop,5\n", "2027-01-04 shop=5 mail=0"},
		"a day with no unit":     {"product,orders\n", "2027-01-04 shop=0 mail=0"},
		"a day between two":      {"2027-01-01,shop,5\n2027-01-03,mail,1\n", "2027-01-01 shop=5 mail=0; 2027-01-02 shop=0 mail=0; 2027-01-03 mail=1 shop=0"},
		"a name nobody expected": {"soap,5\n", "2027-01-04 soap=5 shop=0 mail=0"},
	} {
		file, err := Read([]byte(test.file), date(t, "2027-01-04"), names)
		if got := written(file); err != nil || got != test.want {
			t.Errorf("%s: %q, error %v, want %q", name, got, err, test.want)
		}
	}
	// A query that failed often leaves an empty file, which counts nothing.
	if _, err := Read(nil, date(t, "2027-01-04"), names); err == nil {
		t.Error("an empty file counts 0 of every name")
	}
}

// The days of a file are read in no order, so the first of them is looked for
// more than once.
func TestEveryDayFromTheFirstToTheLastIsFilled(t *testing.T) {
	const want = "2027-01-01 shop=1 mail=0; 2027-01-02 shop=2 mail=0; 2027-01-03 shop=3 mail=0; 2027-01-04 shop=4 mail=0"
	for range 16 {
		file, err := Read([]byte("2027-01-03,shop,3\n2027-01-01,shop,1\n2027-01-04,shop,4\n2027-01-02,shop,2\n"), time.Time{}, []string{"shop", "mail"})
		if got := written(file); err != nil || got != want || !file.Dated || file.Headings != nil {
			t.Fatalf("%q, dated %t, headings %q, error %v, want %q", got, file.Dated, file.Headings, err, want)
		}
	}
}

func TestADayTakesAsManyNamesAsTheContractAllows(t *testing.T) {
	lines := []string{"product,orders"}
	for i := range MaxNames {
		lines = append(lines, fmt.Sprintf("name-%d,1", i))
	}
	file, err := Read([]byte(strings.Join(lines, "\n")), date(t, "2027-01-04"), nil)
	if err != nil || len(file.Days) != 1 || len(file.Days[0].Counts) != MaxNames || !slices.Equal(file.Headings, []string{"product", "orders"}) {
		t.Errorf("%d days under %q, error %v, want one day of %d names", len(file.Days), file.Headings, err, MaxNames)
	}
}

func TestGapsAreTheDaysANameOfTheFileLacks(t *testing.T) {
	file, err := Read([]byte("2027-01-01,shop,5\n2027-01-01,mail,5\n2027-01-03,shop,1\n2027-01-04,shop,1\n"), time.Time{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []Gap{{"mail", []string{"2027-01-02", "2027-01-03", "2027-01-04"}}, {"shop", []string{"2027-01-02"}}}
	if got := file.Gaps(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the gaps are %v, want %v", got, want)
	}
}

func TestNamesReadsAListWithCommas(t *testing.T) {
	for text, want := range map[string][]string{
		"":                        nil,
		"shop":                    {"shop"},
		"shop, mail,shop":         {"shop", "mail"},
		`"shop, blue",mail`:       {"shop, blue", "mail"},
		"Kiosk İstanbul,kahvaltı": {"Kiosk İstanbul", "kahvaltı"},
	} {
		if got, err := Names(text); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q reads %q, error %v, want %q", text, got, err, want)
		}
	}
	for _, text := range []string{"shop,,mail", `shop,"mail`} {
		if got, err := Names(text); err == nil {
			t.Errorf("%q reads %q, want an error", text, got)
		}
	}
}
