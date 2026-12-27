package aws

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/prices"
)

// A price list file states a price's term in the columns before Product
// Family, and the product in that column and every one after it. A file none
// of whose products states a family has no such column, as S3's of the prices
// under aws-other, and its product starts at serviceCode, which every other
// file states next.
const (
	productFamily = "Product Family"
	serviceCode   = "serviceCode"
)

// termColumns are the term columns this build knows. The first eleven are
// in every file; the rest only in files that sell reservations.
var termColumns = []string{
	"SKU", "OfferTermCode", "RateCode", "TermType", "PriceDescription", "EffectiveDate",
	"StartingRange", "EndingRange", "Unit", "PricePerUnit", "Currency",
	"RelatedTo", "LeaseContractLength", "PurchaseOption", "OfferingClass",
}

const requiredTermColumns = 11

// columns finds each column of a file by its name in the header.
type columns struct {
	at map[string]int
	// product are the product columns, in the order of their names, which is
	// the order x_CostroidSkuAttributes writes them in.
	product []int
	header  []string
	object  prices.Object
}

// termNames are the term columns x_CostroidTermAttributes holds, in the
// order of their names.
var termNames = slices.Sorted(slices.Values([]string{"TermType", "OfferTermCode", "RelatedTo", "LeaseContractLength", "PurchaseOption", "OfferingClass"}))

// newColumns applies the rule for a file's columns. A term column the build
// reads and does not find refuses the file, and so does a column among the
// term columns that the build does not know, because a new term column can
// change what a price means. Every column from the product's first on is a
// product attribute, carried into the row under its own name, so a column AWS
// adds there reaches the shard the day it appears.
func newColumns(header []string) (*columns, error) {
	boundary := slices.Index(header, productFamily)
	if boundary < 0 {
		boundary = slices.Index(header, serviceCode)
	}
	if boundary < 0 {
		return nil, fmt.Errorf("the header has neither a %q nor a %q column, which divide a price's term from its product", productFamily, serviceCode)
	}
	c := &columns{at: map[string]int{}, header: slices.Clone(header)}
	for i, name := range header[:boundary] {
		if !slices.Contains(termColumns, name) {
			return nil, fmt.Errorf("the header has a term column %q this build does not read, so it cannot say what the file's prices mean; a newer release of Costroid may", name)
		}
		if _, twice := c.at[name]; twice {
			return nil, fmt.Errorf("the header names the column %q twice", name)
		}
		c.at[name] = i
	}
	for _, name := range termColumns[:requiredTermColumns] {
		if _, ok := c.at[name]; !ok {
			return nil, fmt.Errorf("the header has no %q column", name)
		}
	}
	for i := boundary; i < len(header); i++ {
		if slices.Contains(header[boundary:i], header[i]) {
			return nil, fmt.Errorf("the header names the column %q twice", header[i])
		}
		c.product = append(c.product, i)
	}
	slices.SortFunc(c.product, func(a, b int) int { return strings.Compare(header[a], header[b]) })
	return c, nil
}

func (c *columns) get(record []string, name string) string {
	if i, ok := c.at[name]; ok {
		return record[i]
	}
	return ""
}

// terms maps AWS's term types to the shard class and FOCUS charge category.
var terms = map[string]struct{ class, category string }{
	"OnDemand": {prices.ClassOnDemand, prices.ChargeUsage},
	"Reserved": {prices.ClassCommitment, prices.ChargePurchase},
}

// durations and payments name AWS's reservation terms as FOCUS does. AWS
// writes some with a space, as in "3 yr" and "Partial Upfront", and some
// without; both read the same.
var (
	durations = map[string]string{"1yr": "1 Year", "3yr": "3 Years"}
	payments  = map[string]string{"AllUpfront": "All Upfront", "PartialUpfront": "Partial Upfront", "NoUpfront": "No Upfront"}
)

// units maps the units AWS writes to FOCUS's unit format, each spelling AWS
// uses for one unit to the same FOCUS name. A unit not here is carried as AWS
// wrote it and the row says it is not understood. AWS prices EBS gp3
// throughput in GiBps-mo, and the price is one GiBps a month: 1,024 times the
// price per MiBps its description states. RDS prices it in MBPS-Mo, and the
// description says the price is per MiBps-month.
var units = map[string]string{
	"Hrs": "Hours", "Accelerator-Hours": "Hours", "Hours": "Hours", "hours": "Hours", "Hour": "Hours", "hour": "Hours", "Hourly": "Hours",
	"minutes": "Minutes", "Month": "Months", "Mo": "Months",
	"Count": "Units", "Quantity": "Units", "Units": "Units",
	"GB": "GB", "GigaBytes": "GB",
	"GB-Mo": "GB-Months", "GB-months": "GB-Months", "GB-month": "GB-Months", "GB-Month": "GB-Months", "GigaBytesMonth": "GB-Months", "Gigabyte Month": "GB-Months",
	"GB-Hours": "GB-Hours", "GB-Seconds": "GB-Seconds", "Lambda-GB-Second": "GB-Seconds",
	"IOPS-Mo": "IOPS-Months", "PIOPS-Mo": "IOPS-Months", "GiBps-mo": "GiBps-Months", "MBPS-Mo": "MiBps-Months", "MiBps-Mo": "MiBps-Months", "IOs": "Requests",
	"vCPU-Hours": "vCPU-Hours", "vCPU-hour": "vCPU-Hours", "vCPU-Hour": "vCPU-Hours", "vCPU-Seconds": "vCPU-Seconds",
	"ACU-Hr": "ACU-Hours", "ACU-Hours": "ACU-Hours", "ACU-hour": "ACU-Hours",
	"DCU-Hr": "DCU-Hours", "DPU": "DPUs", "NCU-hr": "NCU-Hours", "RPU-Hr": "RPU-Hours", "seconds": "Seconds", "Terabytes": "TB",
	"ConsumerShardHour": "ConsumerShard-Hours", "ShardHour": "Shard-Hours", "StreamHr": "Stream-Hours",
	"OCU-hours": "OCU-Hours", "LCU-Hrs": "LCU-Hours", "ReservedLCU-Hr": "LCU-Hours",
	"Requests": "Requests", "Request": "Requests", "API Requests": "Requests", "API Request": "Requests", "API Calls": "Requests", "Operations": "Requests", "PutRequest": "Requests",
	"DPU-Hour": "DPU-Hours", "KPU-Hour": "KPU-Hours", "rule": "Rules", "session": "Sessions", "Invocation": "Invocations", "M-DPU-Hour": "M-DPU-Hours", "Metric Update": "MetricUpdates", "64K-Chunks": "Chunks", "Invocations": "Invocations",
	"ConfigurationItemRecorded": "ConfigurationItems", "ConfigurationItemRecordedDaily": "ConfigurationItems", "ConfigRuleEvaluations": "Evaluations", "ConformancePackEvaluations": "Evaluations",
	"CloudMapResource": "Resources", "CloudMapAPICall": "Requests", "CognitoUserPoolsMAU": "Users", "Dashboards": "Dashboards", "pipelines": "Pipelines", "Certificates": "Certificates", "CertificateAuthorities": "CertificateAuthorities",
	"Event-Poller-Unit-Hours": "EventPollerUnit-Hours", "Resource-assessment": "Assessments", "ReceivedChunk": "Chunks", "Updates": "Updates",
	"NetworkInterface-Assessment": "Assessments", "ReachabilityAnalyses": "Analyses", "Minute": "Minutes", "Model/month": "Model-Months", "Minutes": "Minutes", "Configuration Requests": "Requests", "Configuration Received": "Configurations", "Operation": "Operations", "User-Month": "User-Months", "ACU-Months": "ACU-Months", "vCPU-Months": "vCPU-Months", "Bucket-days": "Bucket-Days", "Object-days": "Object-Days", "Finding Ingestion Events": "Events", "Instance-hrs": "Hours", "Months": "Months", "month": "Months", "Rule Evaluation Event": "Evaluations", "Security Checks": "Checks", "resource assessment": "Assessments",
	"Alarms": "Alarms", "Collector Hours": "Hours", "Metric Datapoints": "Samples", "Mins": "Minutes", "Runs": "Runs", "Users": "Users", "Connections": "Connections", "Events": "Events", "Metrics": "Metrics", "Objects": "Objects",
	"FunctionExecutions": "Executions", "Executions": "Executions", "ElastiCacheProcessingUnit": "ElastiCacheProcessingUnits", "EdgeReads": "Reads", "HostedZone": "HostedZones", "Keys": "Keys", "Messages": "Messages", "Message": "Messages", "Notifications": "Notifications", "Queries": "Queries", "Secrets": "Secrets", "StateTransitions": "StateTransitions", "URL": "URLs",
	"ReadCapacityUnit-Hrs": "ReadCapacityUnit-Hours", "ReadCapacityUnit-Hours": "ReadCapacityUnit-Hours", "WriteCapacityUnit-Hrs": "WriteCapacityUnit-Hours", "WriteCapacityUnit-Hours": "WriteCapacityUnit-Hours", "ReplicatedWriteCapacityUnit-Hrs": "ReplicatedWriteCapacityUnit-Hours",
	"ReadRequestUnits": "ReadRequestUnits", "WriteRequestUnits": "WriteRequestUnits", "ReplicatedWriteRequestUnits": "ReplicatedWriteRequestUnits",
}

// Unit answers the FOCUS unit for one of the price list's. AWS Config states
// some of its units with the Region's prefix, as in
// EUC1-ConfigurationItemRecorded, and EU- in Ireland and Stockholm.
func Unit(provider string) (string, bool) {
	if prefix, item, cut := strings.Cut(provider, "-"); cut && item == "ConfigurationItemRecorded" && (len(prefix) == 2 || len(prefix) == 4) {
		provider = item
	}
	unit, ok := units[provider]
	return unit, ok
}

// billed maps the units AWS's FOCUS export writes in words of its own, in the
// plural and with a rate spelled out, to the unit of the price. They are
// those of the AWS rows in FOCUS's public sample data.
var billed = map[string]string{
	"Lambda-GB-Seconds": "GB-Seconds", "GiB/Second-Months": "GiBps-Months", "MiB/Second-Months": "MiBps-Months", "Counts": "Units",
}

// BilledUnit answers the FOCUS unit of a price by the text a bill writes for
// it: the price list's, or one of the export's own. API Gateway's names the
// Region, as in USW2-AmazonApiGatewayRequests.
func BilledUnit(text string) (string, bool) {
	if unit, ok := Unit(text); ok {
		return unit, true
	}
	if name := strings.TrimSuffix(text, "s"); strings.HasSuffix(name, "ApiGatewayRequest") {
		return "Requests", true
	}
	unit, ok := billed[text]
	return unit, ok
}

// row reads one record into a row. A price of a class the build was not
// asked for gives no row, and its term columns are not read.
func (c *columns) row(record []string, f file, m meta, classes []string) (*prices.Row, error) {
	term, ok := terms[c.get(record, "TermType")]
	if !ok {
		return nil, fmt.Errorf("price %s has the term type %q, which this build does not read", c.get(record, "RateCode"), c.get(record, "TermType"))
	}
	if !slices.Contains(classes, term.class) {
		return nil, nil
	}
	if currency := c.get(record, "Currency"); currency != "USD" {
		return nil, fmt.Errorf("price %s is in %q, and AWS's public price list is in USD", c.get(record, "RateCode"), currency)
	}
	row := prices.NewListRow()
	row.ServiceProviderName = providerName
	row.PricingServiceName = f.service
	row.PricingRegionId = prices.Text(f.region)
	row.SkuId = c.get(record, "SKU")
	row.SkuPriceId = c.get(record, "RateCode")
	row.SkuPriceDescription = c.get(record, "PriceDescription")
	row.ChargeCategory = term.category
	row.ChargeClass = term.class
	row.UnitPrice = c.get(record, "PricePerUnit")
	// A price with no tiers, such as a reservation's upfront fee, states no
	// StartingRange: it holds from the first unit.
	row.QuantityTierMinimum = cmp.Or(c.get(record, "StartingRange"), "0")
	if end := c.get(record, "EndingRange"); end != "" && end != "Inf" {
		row.QuantityTierMaximum = prices.Text(end)
	}
	effective, err := time.Parse(time.DateOnly, c.get(record, "EffectiveDate"))
	if err != nil {
		return nil, fmt.Errorf("price %s has EffectiveDate %q, not a day as 2006-01-02", row.SkuPriceId, c.get(record, "EffectiveDate"))
	}
	row.SkuPriceEffectiveStart = prices.Text(effective.Format(prices.TimeLayout))
	row.SkuPriceCreated, row.SkuPriceLastUpdated = m.published, m.published
	row.ProviderUnit = c.get(record, "Unit")
	if unit, ok := Unit(row.ProviderUnit); ok {
		row.PricingUnit = unit
	} else {
		row.PricingUnit = row.ProviderUnit
		row.UnitRefusal = prices.Text(fmt.Sprintf("AWS states the unit %q, which Costroid does not map to a FOCUS unit", row.ProviderUnit))
	}
	if term.category == prices.ChargePurchase {
		if err := c.purchase(record, &row); err != nil {
			return nil, err
		}
	}
	for _, name := range termNames {
		c.object.Add(name, c.get(record, name))
	}
	if row.TermAttributes, err = c.object.Close(); err != nil {
		return nil, fmt.Errorf("price %s has a term attribute that is not UTF-8", row.SkuPriceId)
	}
	for _, i := range c.product {
		c.object.Add(c.header[i], record[i])
	}
	if row.SkuAttributes, err = c.object.Close(); err != nil {
		return nil, fmt.Errorf("price %s has a product attribute that is not UTF-8", row.SkuPriceId)
	}
	row.SourceUrl, row.SourceVersion = f.canonical, m.version
	return &row, nil
}

// purchase fills the columns of a reservation's price: its duration and how
// it is paid.
func (c *columns) purchase(record []string, row *prices.Row) error {
	row.CommitmentDiscountCategory = prices.Text(prices.CommitmentUsage)
	// A reservation's upfront fee is one amount for the whole term.
	if row.ProviderUnit == "Quantity" {
		row.PriceBasis = prices.BasisTermTotal
	}
	duration, ok := durations[strings.ReplaceAll(c.get(record, "LeaseContractLength"), " ", "")]
	if !ok {
		return fmt.Errorf("price %s has the lease length %q, which this build does not read", row.SkuPriceId, c.get(record, "LeaseContractLength"))
	}
	payment, ok := payments[strings.ReplaceAll(c.get(record, "PurchaseOption"), " ", "")]
	if !ok {
		return fmt.Errorf("price %s has the purchase option %q, which this build does not read", row.SkuPriceId, c.get(record, "PurchaseOption"))
	}
	row.PurchaseDurationType, row.PurchasePaymentModel = prices.Text(duration), prices.Text(payment)
	return nil
}
