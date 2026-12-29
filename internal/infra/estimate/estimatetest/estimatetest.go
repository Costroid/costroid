// Package estimatetest builds a price bundle for tests from price list files
// in the shape of AWS's: EC2 in eu-central-1, its Istanbul Local Zone and
// us-east-1, VPC and data transfer in the same three, Elastic Load Balancing
// and RDS in eu-central-1 and Istanbul, and CloudWatch, EKS, Lambda and S3 in
// eu-central-1; from pages in the shape of the Azure Retail Prices API's, for
// West Europe and North Europe; and from SKUs in the shape of the Cloud
// Billing Catalog API's, for europe-west3 and Google's global prices.
// Every price in them is invented.
package estimatetest

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
	"github.com/Costroid/costroid/internal/prices/azure"
	"github.com/Costroid/costroid/internal/prices/azure/azuretest"
	"github.com/Costroid/costroid/internal/prices/google"
	"github.com/Costroid/costroid/internal/prices/google/googletest"
)

// files holds one price list file for each service and region, as
// prices/<service>/<region>.csv.
//
//go:embed prices/*/*.csv prices/azure/*.json prices/google/*.json
var files embed.FS

// Regions and Services are what the bundle is built for. A service has no
// file for some of the regions, as EKS has none for Istanbul, and the
// bundle says so. AWS states the prices that are one for every region, as a
// hosted zone's, under aws-other.
var (
	Regions  = []string{"aws-other", "eu-central-1", "eu-central-1-ist-1", "us-east-1"}
	Services = []string{"AWSAmplify", "AWSAppRunner", "AWSAppSync", "AWSBackup", "AWSCertificateManager", "AWSCloudFormation", "AWSCloudMap", "AWSCloudTrail", "AWSCloudWAN", "AWSCodeArtifact", "AWSCodeCommit", "AWSCodePipeline", "AWSConfig", "AWSDataTransfer", "AWSDatabaseMigrationSvc", "AWSDirectConnect", "AWSDirectoryService", "AWSELB", "AWSEvents", "AWSFMS", "AWSGlobalAccelerator", "AWSGlue", "AWSLambda", "AWSNetworkFirewall", "AWSQueueService", "AWSSecretsManager", "AWSSecurityHub", "AWSShield", "AWSSystemsManager", "AWSTransfer", "AmazonApiGateway", "AmazonAthena", "AmazonBedrock", "AmazonBedrockFoundationModels", "AmazonCloudFront", "AmazonCloudWatch", "AmazonCognito", "AmazonDAX", "AmazonDetective", "AmazonDocDB", "AmazonDynamoDB", "AmazonEC2", "AmazonECR", "AmazonECRPublic", "AmazonECS", "AmazonEFS", "AmazonEKS", "AmazonES", "AmazonElastiCache", "AmazonFSx", "AmazonGrafana", "AmazonGuardDuty", "AmazonInspectorV2", "AmazonKinesis", "AmazonKinesisAnalytics", "AmazonKinesisFirehose", "AmazonMQ", "AmazonMSK", "AmazonMWAA", "AmazonMacie", "AmazonMemoryDB", "AmazonNeptune", "AmazonPrometheus", "AmazonRDS", "AmazonRedshift", "AmazonRoute53", "AmazonS3", "AmazonSES", "AmazonSNS", "AmazonSageMaker", "AmazonSecurityLake", "AmazonStates", "AmazonVPC", "AuroraDSQL", "CodeBuild", "ElasticMapReduce", "auditmanager", "awskms", "awswaf"}
	// AzureRegions and AzureServices are Azure's: its prices are in
	// prices/azure/<region>.json, each an array of the API's items.
	AzureRegions  = []string{"Europe", "Global", "Intercontinental", "italynorth", azure.NoRegion, "northeurope", "westeurope", "Zone 1", "Zone 3"}
	AzureServices = []string{"API Management", "App Configuration", "Application Gateway", "Application Insights", "Automation", "Azure Analysis Services", "Azure App Service", "Azure Bastion", "Azure Bot Service", "Azure Cognitive Search", "Azure Container Apps", "Azure Cosmos DB", "Azure DDOS Protection", "Azure DNS", "Azure Data Explorer", "Azure Data Factory v2", "Azure Database for MySQL", "Azure Database for PostgreSQL", "Azure Databricks", "Azure Firewall", "Azure Firewall Manager", "Azure Front Door Service", "Azure Grafana Service", "Azure Kubernetes Service", "Azure Monitor", "Azure NetApp Files", "Azure Route Server", "Azure Site Recovery", "Azure Synapse Analytics", "Backup", "Bandwidth", "Container Instances", "Container Registry", "Email", "Event Grid", "Event Hubs", "ExpressRoute", "Foundry Models", "Functions", "HDInsight", "IoT Hub", "Key Vault", "Load Balancer", "Log Analytics", "Logic Apps", "Microsoft Entra Domain Services", "Microsoft Defender for Cloud", "Microsoft Fabric", "NAT Gateway", "Network Watcher", "Notification Hubs", "Power BI Embedded", "Redis Cache", "SQL Database", "SQL Managed Instance", "Service Bus", "SignalR", "Storage", "Stream Analytics", "Traffic Manager", "VPN Gateway", "Virtual Machines", "Virtual Machines Licenses", "Virtual Network", "Virtual WAN", "Web PubSub", "Digital Twins", "IoT Central"}
	// GoogleRegions and GoogleServices are Google's: its SKUs are in
	// prices/google/<service id>.json, in the short form of
	// googletest.Fixture. "global" holds the prices Google states for every
	// region. A price of several regions names them all, joined by "+", and
	// one of them at least is built.
	GoogleRegions  = []string{"asia-northeast1", "europe-central2", "europe-west12", "europe-west3", "global", "me-west1", "southamerica-east1", "southamerica-west1", "us-central1", "us-east7"}
	GoogleServices = []string{"AlloyDB", "Apigee", "App Engine", "Application Integration", "Artifact Registry", "Backup and DR Service", "Backup for GKE", "BigQuery", "BigQuery BI Engine", "BigQuery Reservation API", "Binary Authorization", "Certificate Authority Service", "Certificate Manager", "Cloud Bigtable", "Cloud Build", "Cloud Composer", "Cloud DNS", "Cloud Data Fusion", "Cloud Data Loss Prevention", "Cloud Dataflow", "Cloud Deploy", "Cloud Dialogflow API", "Cloud Document AI API", "Cloud Filestore", "Cloud Firestore", "Cloud Healthcare", "Cloud IDS", "Cloud Key Management Service (KMS)", "Cloud Logging", "Cloud Memorystore", "Cloud Memorystore for Memcached", "Cloud Memorystore for Redis", "Cloud Monitoring", "Cloud Pub/Sub", "Cloud Run", "Cloud Run Functions", "Cloud SQL", "Cloud Scheduler", "Cloud Spanner", "Cloud Storage", "Cloud Tasks", "Cloud Workstations", "Compute Engine", "Database Migration", "Dataproc Metastore", "Datastream", "Eventarc", "Google Service Control", "Identity Platform", "Integration Connectors", "Kubernetes Engine", "Managed Lustre", "Managed Service for Apache Kafka", "NetApp Volumes", "Network Security", "Networking", "Notebooks", "Parallelstore", "Parameter Manager", "Secret Manager", "Source Repository", "Transfer Service", "Vertex AI", "Vertex AI Search", "Workflows", "reCAPTCHA Enterprise"}
)

// At is a moment the bundle's prices hold at, in December 2026.
var At = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

// PriceList serves the files in the shape of AWS's price list, with their
// offer and region indexes.
func PriceList(t testing.TB) *awstest.PriceList {
	t.Helper()
	lists := map[[2]string][]byte{}
	names, err := fs.Glob(files, "prices/*/*.csv")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		data, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		service, region := path.Base(path.Dir(name)), strings.TrimSuffix(path.Base(name), ".csv")
		if !slices.Contains(Services, service) || !slices.Contains(Regions, region) {
			t.Fatalf("%s is not a service and region the bundle is built for", name)
		}
		lists[[2]string{service, region}] = data
	}
	return awstest.NewPriceList(lists)
}

// RetailPrices serves the Azure prices in the shape of the Retail Prices
// API, a part for each service and region. A server changes none of the
// prices it serves, so the files are parsed once for a test program.
func RetailPrices(t testing.TB) *azuretest.Server {
	t.Helper()
	parts, err := retailParts()
	if err != nil {
		t.Fatal(err)
	}
	return &azuretest.Server{Parts: maps.Clone(parts)}
}

var retailParts = sync.OnceValues(func() (map[[2]string][]map[string]any, error) {
	parts := map[[2]string][]map[string]any{}
	names, err := fs.Glob(files, "prices/azure/*.json")
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		data, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		var items []map[string]any
		decoder := json.NewDecoder(strings.NewReader(string(data)))
		decoder.UseNumber()
		if err := decoder.Decode(&items); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		region := strings.TrimSuffix(path.Base(name), ".json")
		if !slices.Contains(AzureRegions, region) {
			return nil, fmt.Errorf("%s is not a region the bundle is built for", name)
		}
		for _, item := range items {
			service, _ := item["serviceName"].(string)
			stated := region
			if region == azure.NoRegion {
				stated = ""
			}
			if !slices.Contains(AzureServices, service) || item["armRegionName"] != stated {
				return nil, fmt.Errorf("%s holds a price of %q in %v, which the bundle is not built for", name, service, item["armRegionName"])
			}
			parts[[2]string{service, stated}] = append(parts[[2]string{service, stated}], item)
		}
	}
	return parts, nil
})

// CatalogAPI serves the Google SKUs in the shape of the Cloud Billing
// Catalog API.
func CatalogAPI(t testing.TB) *googletest.Server {
	t.Helper()
	names, err := fs.Glob(files, "prices/google/*.json")
	if err != nil {
		t.Fatal(err)
	}
	server := &googletest.Server{}
	for _, name := range names {
		data, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var file struct {
			ServiceID   string               `json:"serviceId"`
			DisplayName string               `json:"displayName"`
			SKUs        []googletest.Fixture `json:"skus"`
		}
		decoder := json.NewDecoder(strings.NewReader(string(data)))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&file); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Contains(GoogleServices, file.DisplayName) || path.Base(name) != file.ServiceID+".json" {
			t.Fatalf("%s holds service %q, %s, which the bundle is not built for", name, file.ServiceID, file.DisplayName)
		}
		service := googletest.Service{ID: file.ServiceID, DisplayName: file.DisplayName}
		for _, fixture := range file.SKUs {
			if !slices.ContainsFunc(strings.Split(fixture.Place, "+"), func(place string) bool { return slices.Contains(GoogleRegions, place) }) {
				t.Fatalf("%s: SKU %s is sold in %s, which the bundle is not built for", name, fixture.ID, fixture.Place)
			}
			item, err := fixture.Item(file.ServiceID, file.DisplayName)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			service.SKUs = append(service.SKUs, item)
		}
		server.Services = append(server.Services, service)
	}
	return server
}

// Bundle builds the bundle into a directory of the test's own, unsigned, and
// answers the directory, which prices.Open reads.
func Bundle(t testing.TB) string {
	t.Helper()
	return BundleIn(t, t.TempDir())
}

// BundleIn writes the bundle into the empty directory out and answers it. A
// test program builds it once and writes every later one from memory, as the
// build reads each provider's prices anew.
func BundleIn(t testing.TB, out string) string {
	t.Helper()
	whole.Lock()
	defer whole.Unlock()
	if whole.files == nil {
		services := slices.Concat(Services, AzureServices, GoogleServices)
		regions := slices.Concat(Regions, AzureRegions, GoogleRegions)
		built := os.DirFS(bundleOf(t, out, services, regions, nil, nil))
		read := fstest.MapFS{}
		if err := fs.WalkDir(built, ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			data, err := fs.ReadFile(built, name)
			read[name] = &fstest.MapFile{Data: data, Mode: 0o600}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		whole.files = read
		return out
	}
	if err := os.CopyFS(out, whole.files); err != nil {
		t.Fatal(err)
	}
	return out
}

// whole is the files of the bundle BundleIn builds, once it is built.
var whole struct {
	sync.Mutex
	files fstest.MapFS
}

// BundleOf builds a bundle of the services and regions given, each read from
// the provider whose it is, and with only set, of only the {service,
// region} pairs it names; localZonesOf names pairs whose Local Zones it
// holds too. A bundle of several providers names each source's, as a build
// for a plan of several does.
func BundleOf(t testing.TB, services, regions []string, only, localZonesOf map[[2]string]bool) string {
	t.Helper()
	return bundleOf(t, t.TempDir(), services, regions, only, localZonesOf)
}

func bundleOf(t testing.TB, out string, services, regions []string, only, localZonesOf map[[2]string]bool) string {
	t.Helper()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	of := func(names, own []string) []string {
		return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !slices.Contains(own, name) })
	}
	classes := []string{prices.ClassOnDemand}
	type read struct {
		provider string
		sources  []prices.Source
		absent   []prices.Absent
	}
	var reads []read
	if awsServices, awsRegions := of(services, Services), of(regions, Regions); len(awsServices) > 0 && len(awsRegions) > 0 {
		result, err := aws.Build(context.Background(), aws.Options{
			PriceList: awstest.Base, Services: awsServices, Regions: awsRegions, Classes: classes, Only: only, LocalZonesOf: localZonesOf,
			Client: awstest.Client(PriceList(t)), Now: func() time.Time { return At },
			Sleep:   func(context.Context, time.Duration) error { return nil },
			Backoff: []time.Duration{0, 0, 0},
		}, builder)
		if err != nil {
			t.Fatal(err)
		}
		reads = append(reads, read{aws.Provider, result.Sources, result.Absent})
	}
	if azureServices, azureRegions := of(services, AzureServices), of(regions, AzureRegions); len(azureServices) > 0 && len(azureRegions) > 0 {
		// A bundle of only some pairs is one for a plan, which reads only
		// the products a plan is priced from, as prices build does.
		var narrow map[string]string
		if only != nil {
			narrow = azure.ForPlan
		}
		// The API's own URL, answered in memory, so the manifest names no
		// mirror and is the same on every run.
		result, err := azure.Build(context.Background(), azure.Options{
			Services: azureServices, Regions: azureRegions, Classes: classes, Only: only, Narrow: narrow,
			Client: awstest.Client(RetailPrices(t)), Interval: time.Nanosecond, Waits: []time.Duration{0, 0, 0}, Now: func() time.Time { return At },
			Sleep: func(context.Context, time.Duration) error { return nil },
		}, builder)
		if err != nil {
			t.Fatal(err)
		}
		reads = append(reads, read{azure.Provider, result.Sources, nil})
	}
	if googleServices, googleRegions := of(services, GoogleServices), of(regions, GoogleRegions); len(googleServices) > 0 && len(googleRegions) > 0 {
		// The API's own URL, answered in memory, as Azure's is. Google
		// writes its global prices with every build, so only the regions
		// are asked for.
		locations := slices.DeleteFunc(googleRegions, func(region string) bool { return region == google.Global })
		result, err := google.Build(context.Background(), google.Options{
			Key: googletest.Key, Services: googleServices, Locations: locations, Classes: classes, Only: only,
			Client: awstest.Client(CatalogAPI(t)), Interval: time.Nanosecond, Waits: []time.Duration{0, 0, 0}, Now: func() time.Time { return At },
			Sleep: func(context.Context, time.Duration) error { return nil },
		}, builder)
		if err != nil {
			t.Fatal(err)
		}
		reads = append(reads, read{google.Provider, result.Sources, nil})
	}
	var providers []string
	var sources []prices.Source
	var absent []prices.Absent
	for _, r := range reads {
		if len(reads) > 1 {
			for i := range r.sources {
				r.sources[i].Provider = r.provider
			}
			for i := range r.absent {
				r.absent[i].Provider = r.provider
			}
		}
		providers, sources, absent = append(providers, r.provider), append(sources, r.sources...), append(absent, r.absent...)
	}
	_, err = builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"},
		BuiltAt:   "2026-12-15T12:00:00Z",
		Request:   prices.Request{Provider: strings.Join(providers, ","), Services: slices.Sorted(slices.Values(services)), Regions: slices.Sorted(slices.Values(regions)), Classes: classes},
		Sources:   sources,
		Absent:    absent,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
