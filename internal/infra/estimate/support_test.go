package estimate

import (
	"path/filepath"
	"testing"
	"time"
)

// TestADatabaseOrClusterPaysForSupportFromTheDayItsFeeStarts follows versions
// past their standard support on Cloud SQL, GKE and Azure's flexible servers
// from the month before the fee starts to the month after it ends. A month in
// which it starts or ends is billed only the hours it holds. The prices of the
// fixture take effect in November 2026, so a fee that started before then is
// left out by name in the month it started.
func TestADatabaseOrClusterPaysForSupportFromTheDayItsFeeStarts(t *testing.T) {
	f := newFixture(t)
	const (
		sql, gke, azure = "sql-old-versions", "gke-extended-support", "az-databases-old-versions"
		fee, third      = "extended support", "extended support year 3"
		over            = "support after extended support"
		period, ended   = "extended period fee", "after the extended period"
	)
	for _, c := range []struct {
		golden, address string
		year            int
		month           time.Month
		component, want string
		// named are the parts left out, and unnamed the ones that must not be.
		named, unnamed string
	}{
		{golden: sql, address: "google_sql_database_instance.orders", year: 2025, month: time.April, component: fee, unnamed: fee},
		{golden: sql, address: "google_sql_database_instance.orders", year: 2025, month: time.May, component: fee, named: fee},
		{golden: sql, address: "google_sql_database_instance.orders", year: 2027, month: time.January, component: fee, want: "2976 Hours", unnamed: third},
		{golden: sql, address: "google_sql_database_instance.orders", year: 2027, month: time.February, component: fee, want: "2688 Hours", named: third},
		{golden: sql, address: "google_sql_database_instance.orders", year: 2028, month: time.January, component: fee, want: "2976 Hours", named: third, unnamed: over},
		{golden: sql, address: "google_sql_database_instance.orders", year: 2028, month: time.February, component: fee, named: over, unnamed: third},
		{golden: sql, address: "google_sql_database_instance.stock", year: 2026, month: time.January, component: fee, unnamed: fee},
		{golden: sql, address: "google_sql_database_instance.stock", year: 2026, month: time.February, component: fee, named: fee},
		{golden: gke, address: "google_container_cluster.orders", year: 2027, month: time.January, component: period, want: "168 Hours", unnamed: ended},
		{golden: gke, address: "google_container_cluster.shop", year: 2027, month: time.February, component: period, want: "240 Hours", named: ended},
		{golden: gke, address: "google_container_cluster.shop", year: 2027, month: time.March, component: period, named: ended},
		{golden: gke, address: "google_container_cluster.shop", year: 2026, month: time.March, component: period, unnamed: ended},
		{golden: azure, address: "azurerm_postgresql_flexible_server.orders", year: 2026, month: time.August, component: fee, unnamed: fee},
		{golden: azure, address: "azurerm_postgresql_flexible_server.orders", year: 2026, month: time.September, component: fee, named: fee},
		{golden: azure, address: "azurerm_postgresql_flexible_server.orders", year: 2027, month: time.November, component: fee, want: "1248 Hours", named: over, unnamed: third},
		{golden: azure, address: "azurerm_postgresql_flexible_server.stock", year: 2028, month: time.July, component: fee, want: "1488 Hours", unnamed: third},
		{golden: azure, address: "azurerm_postgresql_flexible_server.stock", year: 2028, month: time.August, component: fee, want: "1488 Hours", named: third},
		{golden: azure, address: "azurerm_postgresql_flexible_server.mail", year: 2027, month: time.January, component: fee},
		{golden: azure, address: "azurerm_postgresql_flexible_server.mail", year: 2027, month: time.February, component: fee, want: "1344 Hours"},
		{golden: azure, address: "azurerm_mysql_flexible_server.shop", year: 2026, month: time.September, component: fee, unnamed: fee},
		{golden: azure, address: "azurerm_mysql_flexible_server.shop", year: 2026, month: time.October, component: fee, named: fee},
		{golden: azure, address: "azurerm_mysql_flexible_server.shop", year: 2028, month: time.October, component: fee, want: "23808 Hours", named: third},
		{golden: azure, address: "azurerm_mysql_flexible_server.shop", year: 2029, month: time.April, component: fee, named: over},
		{golden: azure, address: "azurerm_mysql_flexible_server.billing", year: 2027, month: time.January, component: fee},
		{golden: azure, address: "azurerm_mysql_flexible_server.billing", year: 2027, month: time.February, component: fee, want: "672 Hours"},
	} {
		p, file := readGolden(t, filepath.Join("testdata", "plans", c.golden))
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: time.Date(c.year, c.month, 15, 12, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		if got := partsOf(result)[c.address+" "+c.component]; got != c.want {
			t.Errorf("%s pays %q of %s in %s %d, want %q", c.address, got, c.component, c.month, c.year, c.want)
		}
		left := leftOutOf(resourceOf(t, result, c.address))
		if _, ok := left[c.named]; c.named != "" && !ok {
			t.Errorf("%s does not name %s in %s %d: %v", c.address, c.named, c.month, c.year, left)
		}
		if _, ok := left[c.unnamed]; ok {
			t.Errorf("%s names %s in %s %d", c.address, c.unnamed, c.month, c.year)
		}
	}
}

// TestAVersionTheListHasNoPriceForIsNamed: MySQL 8.0 pays for extended support
// from January 2027, and a price list that names no price for it yet leaves
// the part out by name, never at zero.
func TestAVersionTheListHasNoPriceForIsNamed(t *testing.T) {
	f := newFixture(t)
	p, file := readGolden(t, filepath.Join("testdata", "plans", "sql-old-versions"))
	const address = "google_sql_database_instance.billing"
	for month, named := range map[time.Month]bool{time.December: false, time.January: true} {
		year := 2026
		if month == time.January {
			year = 2027
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: time.Date(year, month, 15, 12, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		if reason, ok := leftOutOf(resourceOf(t, result, address))["extended support"]; ok != named {
			t.Errorf("%s %d: extended support is left out as %q: %t, want %t", month, year, reason, ok, named)
		}
	}
}

// TestAClusterIsPricedAtTheVersionItRuns: a cluster is upgraded past the
// version its configuration asks for, so the later of the two decides the fee.
func TestAClusterIsPricedAtTheVersionItRuns(t *testing.T) {
	for _, c := range []struct {
		asked, runs any
		pays        bool
	}{
		{asked: "1.32", runs: nil, pays: true},
		{asked: "1.32", runs: "1.32.4-gke.1415000", pays: true},
		{asked: "1.32", runs: "1.35.1-gke.100", pays: false},
		{asked: "1.35", runs: "1.32.4-gke.1415000", pays: false},
		{asked: nil, runs: "1.33.5-gke.1080000", pays: true},
		{asked: nil, runs: "1.36.0-gke.1", pays: false},
	} {
		priced, left := azurePriced(t, "gke-extended-support", func(change map[string]any) {
			if change["address"] != "google_container_cluster.shop" {
				return
			}
			body := change["change"].(map[string]any)
			after, unknown := body["after"].(map[string]any), body["after_unknown"].(map[string]any)
			delete(unknown, "master_version")
			after["min_master_version"], after["master_version"] = c.asked, c.runs
		})
		if _, pays := priced["google_container_cluster.shop extended period fee"]; pays != c.pays {
			t.Errorf("a cluster that asks for %v and runs %v pays the fee: %t, want %t", c.asked, c.runs, pays, c.pays)
		}
		if reason, ok := left["google_container_cluster.shop extended period of an unstated version"]; ok {
			t.Errorf("a cluster that asks for %v and runs %v has its version called unstated: %s", c.asked, c.runs, reason)
		}
	}
}
