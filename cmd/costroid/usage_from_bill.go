package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate"
	usagefile "github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/azure"
	"github.com/Costroid/costroid/internal/prices/google"
	"github.com/Costroid/costroid/internal/usagereading"
)

const (
	// maxUsageQueries bounds the requests of one run, each of at most 200
	// resources.
	maxUsageQueries = 20
	// maxUsageAnswer bounds one answer: 200 resources of 64 SKUs each.
	maxUsageAnswer = 8 << 20
	// maxOpenNamed is how many keys that stay empty a run names.
	maxOpenNamed = 10
)

// contractV13 is version 0.12 with POST /usage-readings and the row's
// ResourceId.
var contractV13 = contract{Version: "0.13", TagSet: "tags/v0.8", FocusRow: "focus-row/v0.13"}

// billPlatform is the platform infra usage reads a bill from, nil without
// --platform-url. A pull request's code can read what its job holds, and the
// token reads the whole bill, so such a job is refused.
func billPlatform(address string, getenv func(string) string, stderr io.Writer) (*platform, error) {
	if address == "" {
		return nil, nil
	}
	origin, err := platformOrigin(address)
	if err != nil {
		return nil, cli.Mistaken("infra", err)
	}
	if run, err := cicontext.Read(getenv); err != nil || run.PullRequest != "" {
		return nil, cli.Mistaken("infra", errors.New("infra usage reads no bill in a job that a pull request starts, whose code could read its token: run it on your own machine or in a scheduled run of the default branch"))
	}
	token := getenv(platformTokenVariable)
	if err := checkIntegrationToken(token); err != nil {
		return nil, cli.Mistaken("infra", err)
	}
	client := &http.Client{
		Timeout: platformTimeout,
		// The client follows no redirect, so the token reaches the origin alone.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	p := &platform{client: asking(client, stderr), origin: origin, token: token}
	p.under(contractV13)
	return p, nil
}

// usageReadings asks for the quantities of one query.
func (p platform) usageReadings(ctx context.Context, query usagereading.Query) (usagereading.List, error) {
	body, err := json.Marshal(query)
	if err != nil {
		return usagereading.List{}, err
	}
	request, err := p.request(ctx, http.MethodPost, "/usage-readings", bytes.NewReader(body))
	if err != nil {
		return usagereading.List{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	_, data, err := p.doUpTo(request, "the usage query", maxUsageAnswer)
	var refused *refusal
	switch {
	case errors.As(err, &refused) && refused.status == http.StatusNotFound:
		return usagereading.List{}, fmt.Errorf("the platform does not speak integration/v%s", p.version.Version)
	case errors.As(err, &refused) && refused.code == tokenScope:
		return usagereading.List{}, errors.New("the integration token does not hold usage:read, so an administrator issues one that holds it alone")
	case err != nil:
		return usagereading.List{}, err
	}
	list, err := usagereading.ParseList(data, query)
	if err != nil {
		return usagereading.List{}, fmt.Errorf("the platform's answer cannot be read: %w", err)
	}
	return list, nil
}

// billRead is what a month's bill gives the usage file of a plan.
type billRead struct {
	bill        usagefile.Bill
	provisional bool
	// open says of each key the bill was asked for and gives no value why,
	// and apart names each a person gave another value than the bill's.
	open, apart []string
	// left counts the resources past what a run asks about.
	left int
}

// readBill asks the platform for what the plan's resources used on the last
// whole month of the bill, and reads their usage keys from it.
func (p platform) readBill(ctx context.Context, options estimate.Options) (billRead, error) {
	question, err := estimate.AskBill(options)
	if err != nil {
		return billRead{}, err
	}
	var resources []usagereading.Resource
	for _, r := range question.Resources {
		resources = append(resources, usagereading.Resource{Provider: r.Provider, ResourceIDs: r.IDs, SKUIDs: r.SKUs})
	}
	// Two new resources of one kind ask one question.
	var kinds []usagereading.Kind
	kindOf := func(n estimate.NewQuantity) usagereading.Kind {
		return usagereading.Kind{Provider: n.Provider, SKUID: n.SKU, WithSKUIDs: append([]string{}, n.With...)}
	}
	for _, n := range question.New {
		kind := kindOf(n)
		if !slices.ContainsFunc(kinds, func(asked usagereading.Kind) bool {
			return asked.Provider == kind.Provider && asked.SKUID == kind.SKUID && slices.Equal(asked.WithSKUIDs, kind.WithSKUIDs)
		}) {
			kinds = append(kinds, kind)
		}
	}
	askings, left := usagereading.Split(resources, kinds, maxUsageQueries)
	if len(askings) == 0 {
		return billRead{}, errors.New("no resource of the plan takes a quantity a bill holds")
	}
	read := billRead{left: left}
	billed := map[string]estimate.Billed{}
	put := func(address, provider, sku string, quantity decimal.Decimal, unit string, similar int) {
		if billed[address] == nil {
			billed[address] = estimate.Billed{}
		}
		billed[address][sku] = estimate.BilledQuantity{Quantity: quantity, Unit: billedUnit(provider, unit), Similar: similar}
	}
	var parts []string
	for n, asking := range askings {
		list, err := p.usageReadings(ctx, asking.Query)
		if err != nil {
			return billRead{}, err
		}
		if list.Month == nil {
			return billRead{}, errors.New("the platform holds no whole month of a bill yet")
		}
		if n > 0 && read.bill.Month != *list.Month {
			return billRead{}, fmt.Errorf("the platform answered of two months, %s and %s: run the command again", read.bill.Month, *list.Month)
		}
		read.bill.Month, read.provisional = *list.Month, *list.MonthStatus == usagereading.Provisional
		for at, r := range asking.Resources {
			address := question.Resources[asking.Resource[at]].Address
			billed[address] = estimate.Billed{}
			for _, sku := range r.SKUIDs {
				quantity, unit, part, ok := list.Of(r, sku)
				if part {
					delete(billed, address)
					parts = append(parts, address)
					break
				}
				if ok {
					put(address, r.Provider, sku, quantity, unit, 0)
				}
			}
		}
		for _, kind := range asking.Typical {
			middle, ok := list.OfKind(kind)
			if !ok {
				continue
			}
			for _, asked := range question.New {
				if of := kindOf(asked); of.Provider == kind.Provider && of.SKUID == kind.SKUID && slices.Equal(of.WithSKUIDs, kind.WithSKUIDs) {
					put(asked.Address, kind.Provider, kind.SKUID, decimal.MustParse(middle.Quantity), middle.Unit, middle.Resources)
				}
			}
		}
	}
	month, err := time.Parse("2006-01", read.bill.Month)
	if err != nil {
		return billRead{}, err
	}
	keys, err := estimate.KeysFromBill(options, month, billed)
	if err != nil {
		return billRead{}, err
	}
	for _, address := range parts {
		read.open = append(read.open, address+" has no value from the bill, as it began within "+read.bill.Month)
	}
	read.bill.Billed, read.bill.Typical = map[string]map[string]decimal.Decimal{}, map[string]map[string]usagefile.Middle{}
	for _, r := range keys {
		for _, name := range slices.Sorted(maps.Keys(r.Values)) {
			read.put(options.Usage, r, name)
		}
		for _, name := range slices.Sorted(maps.Keys(r.Open)) {
			if _, stated := options.Usage.Lookup(r.Of, name); !stated && len(r.Similar) == 0 && !question.Creates(r.Address) {
				read.open = append(read.open, fmt.Sprintf("%s: %s has no value from the bill, as %s", r.Address, name, r.Open[name]))
			}
		}
	}
	return read, nil
}

// put keeps a value of the bill, unless a person stated one.
func (b *billRead) put(file *usagefile.File, r estimate.BilledKeys, name string) {
	value, similar := r.Values[name], r.Similar[name]
	if stated, ok := file.Lookup(r.Of, name); ok {
		if similar == 0 && stated.Number != nil && stated.Number.Cmp(value) != 0 {
			b.apart = append(b.apart, fmt.Sprintf("%s: %s is %s in the file and %s on the bill", r.Address, name, stated.Number, value))
		}
		return
	}
	if similar > 0 {
		if b.bill.Typical[r.Address] == nil {
			b.bill.Typical[r.Address] = map[string]usagefile.Middle{}
		}
		b.bill.Typical[r.Address][name] = usagefile.Middle{Value: value, Of: similar}
		return
	}
	if b.bill.Billed[r.Address] == nil {
		b.bill.Billed[r.Address] = map[string]decimal.Decimal{}
	}
	b.bill.Billed[r.Address][name] = value
}

// said is the sentence on how many quantities the bill gave.
func (b billRead) said() string {
	of := focusfile.BillQuantities{Month: b.bill.Month}
	for _, keys := range b.bill.Billed {
		of.Own += len(keys)
	}
	for _, keys := range b.bill.Typical {
		of.Similar += len(keys)
	}
	text := of.Sentence()
	if text == "" {
		return "Your bill of " + b.bill.Month + " gives no quantity the plan asks for."
	}
	if b.provisional {
		text += " That bill can still change."
	}
	return text
}

// tell names on stderr what the bill did not give.
func (b billRead) tell(path string, stderr io.Writer) {
	if b.left > 0 {
		cli.Say(stderr, "costroid: note: the bill was not asked about %s, as a run asks about %d at most\n", count(b.left, "resource", "resources"), maxUsageQueries*200)
	}
	for _, line := range b.apart {
		cli.Say(stderr, "costroid: note: your value stays in %s: %s\n", path, line)
	}
	for n, line := range b.open {
		if n == maxOpenNamed {
			cli.Say(stderr, "costroid: note: and %d more\n", len(b.open)-n)
			return
		}
		cli.Say(stderr, "costroid: note: %s\n", line)
	}
}

// billedUnit is a bill's unit in the words of a price's, as it is when no
// price has a word for it.
func billedUnit(provider, unit string) string {
	of := map[string]func(string) (string, bool){"aws": aws.BilledUnit, "azure": azure.Unit, "google": google.Unit}[provider]
	if known, ok := of(unit); ok {
		return known
	}
	return unit
}
