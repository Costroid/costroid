package estimate

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
)

// pricedMonth prices resources in eu-central-1 with the usage text, and gives the
// month after the change and the names of the parts that are left out, each
// once, notes among them.
func pricedMonth(t *testing.T, f fixture, uses string, resources ...planning) (string, map[string]string) {
	t.Helper()
	file := &usage.File{}
	if uses != "" {
		var err error
		if file, err = usage.Parse([]byte("version: 1\nresources:\n" + uses)); err != nil {
			t.Fatal(err)
		}
	}
	result := estimateOf(t, f, planText(resources...), file)
	_, after := result.Totals()
	named := map[string]string{}
	for _, left := range leftOut(result) {
		named[left.Component] = left.Reason
	}
	return after.String(), named
}

// TestTheLicencesOfAnSQLServerClassAreNamed prices one instance of a class
// whose hour holds the licences and one of a class that AWS bills them apart
// for.
func TestTheLicencesOfAnSQLServerClassAreNamed(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		engine, class string
		want          bool
	}{
		{"sqlserver-se", "db.m6i.xlarge", false},
		{"sqlserver-se", "db.m7i.xlarge", true},
		{"sqlserver-ee", "db.x2m.xlarge", true},
		{"mysql", "db.m7i.xlarge", false},
	} {
		_, named := pricedMonth(t, f, "", planning{"aws_db_instance.main", "create", "",
			`{"engine": "` + c.engine + `", "instance_class": "` + c.class + `", "license_model": "license-included", "allocated_storage": 100, "storage_type": "gp3", "multi_az": false}`, "", ""})
		reason, got := named["sql server and windows licences"]
		if got != c.want || got && !strings.Contains(reason, "for each vCPU") {
			t.Errorf("%s on %s: the licences are named as %q, want them named: %v", c.engine, c.class, reason, c.want)
		}
	}
}

// TestALogGroupKeepsDataAtOnePriceInBothClasses holds AWS's words that the two
// classes differ in the price of ingestion alone.
func TestALogGroupKeepsDataAtOnePriceInBothClasses(t *testing.T) {
	f := newFixture(t)
	kept := func(class string) string {
		month, _ := pricedMonth(t, f, "  aws_cloudwatch_log_group.main: {ingested_gb: 0, stored_gb: 1000}\n",
			planning{"aws_cloudwatch_log_group.main", "create", "", `{"name": "main", "log_group_class": "` + class + `"}`, "", ""})
		return month
	}
	if standard, rare := kept("STANDARD"), kept("INFREQUENT_ACCESS"); standard == "0" || standard != rare {
		t.Errorf("1000 GB kept cost %s in the Standard class and %s in the Infrequent Access class, want one price", standard, rare)
	}
}

// withRows is the fixture with a price list of one service in place of its
// own: the fixture's file for eu-central-1 as edit changes it.
func withRows(t *testing.T, service string, edit func(list string) string) fixture {
	t.Helper()
	list, err := os.ReadFile("estimatetest/prices/" + service + "/eu-central-1.csv")
	if err != nil {
		t.Fatal(err)
	}
	changed := edit(string(list))
	if changed == string(list) {
		t.Fatalf("the edit leaves the price list of %s as it was", service)
	}
	out := t.TempDir()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	classes := []string{prices.ClassOnDemand}
	result, err := aws.Build(context.Background(), aws.Options{PriceList: awstest.Base, Services: []string{service}, Regions: []string{"eu-central-1"}, Classes: classes,
		Client: awstest.Client(awstest.NewPriceList(map[[2]string][]byte{{service, "eu-central-1"}: []byte(changed)})), Now: func() time.Time { return estimatetest.At }}, builder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := builder.Finish(prices.Manifest{Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"}, BuiltAt: "2026-12-15T12:00:00Z",
		Request: prices.Request{Provider: aws.Provider, Services: []string{service}, Regions: []string{"eu-central-1"}, Classes: classes}, Sources: result.Sources, Absent: result.Absent}, nil); err != nil {
		t.Fatal(err)
	}
	bundle, err := prices.Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{bundle, newFixture(t).mappings}
}

// TestAPortIsPricedWhereThePriceListStatesNoOperation prices a port of a
// location whose prices, as those of many, leave the operation empty.
func TestAPortIsPricedWhereThePriceListStatesNoOperation(t *testing.T) {
	port := planning{"aws_dx_connection.main", "create", "", `{"name": "main", "location": "EqFA5", "bandwidth": "10Gbps"}`, "", ""}
	want, _ := pricedMonth(t, newFixture(t), "", port)
	f := withRows(t, "AWSDirectConnect", func(list string) string { return strings.ReplaceAll(list, "CreateDirectConnectPort", "") })
	if got, named := pricedMonth(t, f, "", port); got == "0" || got != want {
		t.Errorf("the port costs %s with no operation and %s with one, and leaves out %v", got, want, named)
	}
}

// TestABrokerPairIsPricedBesideThePriceOfItsReplication gives the hours of a
// pair a second price of the same usage type, as us-east-1 has.
func TestABrokerPairIsPricedBesideThePriceOfItsReplication(t *testing.T) {
	broker := planning{"aws_mq_broker.main", "create", "", `{"engine_type": "ActiveMQ", "host_instance_type": "mq.m5.large", "deployment_mode": "ACTIVE_STANDBY_MULTI_AZ"}`, "", ""}
	want, _ := pricedMonth(t, newFixture(t), "", broker)
	f := withRows(t, "AmazonMQ", func(list string) string {
		for _, line := range strings.Split(list, "\n") {
			if strings.Contains(line, "Multi-AZUsage:mq.m5.large") {
				return strings.TrimRight(list, "\n") + "\n" + strings.NewReplacer("MQSKU", "MQSKU9", "CreateBroker:0001", "ActiveMQ-CRDR").Replace(line) + "\n"
			}
		}
		return list
	})
	if got, named := pricedMonth(t, f, "", broker); got == "0" || got != want {
		t.Errorf("the pair costs %s beside the price of replication and %s without it, and leaves out %v", got, want, named)
	}
}

// TestABrokersDeploymentIsReadInSmallLetters holds that the provider takes a
// deployment in either case.
func TestABrokersDeploymentIsReadInSmallLetters(t *testing.T) {
	f := newFixture(t)
	pair := func(mode string) string {
		month, _ := pricedMonth(t, f, "", planning{"aws_mq_broker.main", "create", "", `{"engine_type": "ActiveMQ", "host_instance_type": "mq.m5.large", "deployment_mode": "` + mode + `"}`, "", ""})
		return month
	}
	if capitals, small := pair("ACTIVE_STANDBY_MULTI_AZ"), pair("active_standby_multi_az"); capitals == "0" || capitals != small {
		t.Errorf("the pair costs %s in capitals and %s in small letters", capitals, small)
	}
}

// TestAClusterThatGrowsPaysForItsNewNodes grows a running cluster of one node,
// whose plan still states the type that the state holds.
func TestAClusterThatGrowsPaysForItsNewNodes(t *testing.T) {
	f := newFixture(t)
	cluster := func(nodes string) planning {
		return planning{"aws_redshift_cluster.main", "update", `{"node_type": "ra3.xlplus", "cluster_type": "single-node", "number_of_nodes": 1}`,
			`{"node_type": "ra3.xlplus", "cluster_type": "single-node", "number_of_nodes": ` + nodes + `}`, "", `{"node_type": {}, "number_of_nodes": {}}`}
	}
	one, _ := pricedMonth(t, f, "", cluster("1"))
	four, _ := pricedMonth(t, f, "", cluster("4"))
	if want := decimal.MustParse(one).Mul(decimal.MustParse("4")); one == "0" || four != want.String() {
		t.Errorf("four nodes cost %s and one costs %s", four, one)
	}
}
