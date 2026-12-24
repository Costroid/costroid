package manifests

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
)

// resource is one that an operator reads. labels and annotations are those of
// its metadata.
func resource(of, name, metadata, spec string) string {
	version, kind, _ := strings.Cut(of, " ")
	return "---\napiVersion: " + version + "\nkind: " + kind + "\nmetadata: {name: " + name + metadata + "}\nspec: {" + spec + "}\n"
}

const (
	ofPostgres = "postgresql.cnpg.io/v1 Cluster"
	ofKafka    = "kafka.strimzi.io/v1 Kafka"
	ofPool     = "kafka.strimzi.io/v1 KafkaNodePool"
	ofOldKafka = "kafka.strimzi.io/v1beta2 Kafka"
	ofOldPool  = "kafka.strimzi.io/v1beta2 KafkaNodePool"
	ofElastic  = "elasticsearch.k8s.elastic.co/v1 Elasticsearch"
	ofKibana   = "kibana.k8s.elastic.co/v1 Kibana"
	ofQueue    = ", labels: {strimzi.io/cluster: queue}"
)

// made is what the pods of a set ask for and run as, then its volumes and its
// load balancers.
func made(s *Set) string {
	var lines []string
	for _, of := range sorted(s.workloads) {
		pods := s.workloads[of].pods
		lines = append(lines, fmt.Sprintf("%s %s: %d of %dm %dMi", of.Kind, of.Path(), pods.Least, pods.Each.CPU, pods.Each.Memory>>20))
	}
	for _, claim := range s.billed.claims {
		for n := range s.volumes(claim) {
			lines = append(lines, fmt.Sprintf("%s: %dGi%s", claim.named(n).Path(), claim.bytes>>30, strings.TrimRight(" "+claim.class, " ")))
		}
	}
	for _, of := range sorted(s.billed.services) {
		lines = append(lines, "Service "+of.Path())
	}
	for _, of := range sorted(s.custom) {
		lines = append(lines, "named: "+of.Kind+" "+of.Path())
	}
	return strings.Join(lines, "\n")
}

// TestADatabaseReadsAsThePodsAndClaimsItMakes changes the size, the count and
// the requests of a CloudNativePG cluster, and the pods and the claims that the
// operator makes of it, each written out. Both changes read the same.
func TestADatabaseReadsAsThePodsAndClaimsItMakes(t *testing.T) {
	const class = "---\napiVersion: storage.k8s.io/v1\nkind: StorageClass\nmetadata: {name: quick}\nprovisioner: ebs.csi.aws.com\nparameters: {type: gp3}\n"
	type size struct {
		instances         int
		cpu, memory       string
		data, log, tables string
	}
	stated := func(s size) string {
		return class + resource(ofPostgres, "orders", ", namespace: shop", fmt.Sprintf(
			"instances: %d, resources: {requests: {cpu: %q, memory: %s}}, storage: {size: %s, storageClass: quick}, walStorage: {pvcTemplate: {storageClassName: quick, resources: {requests: {storage: %s}}}}, tablespaces: [{name: _Old$ones, storage: {size: %s, storageClass: quick}}]",
			s.instances, s.cpu, s.memory, s.data, s.log, s.tables))
	}
	written := func(s size) string {
		text := class
		for n := 1; n <= s.instances; n++ {
			text += fmt.Sprintf("---\napiVersion: v1\nkind: Pod\nmetadata: {name: orders-%d, namespace: shop}\nspec: {containers: [{resources: {requests: {cpu: %q, memory: %s}}}]}\n", n, s.cpu, s.memory)
			for _, claim := range [][2]string{{"", s.data}, {"-wal", s.log}, {"-tbs-1old-ones", s.tables}} {
				text += fmt.Sprintf("---\napiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: orders-%d%s, namespace: shop}\nspec: {storageClassName: quick, resources: {requests: {storage: %s}}}\n", n, claim[0], claim[1])
			}
		}
		return text
	}
	start := size{3, "1", "4Gi", "100Gi", "20Gi", "50Gi"}
	for name, changed := range map[string]size{
		"a larger volume":  {3, "1", "4Gi", "250Gi", "20Gi", "50Gi"},
		"more requests":    {3, "2500m", "16Gi", "100Gi", "20Gi", "50Gi"},
		"more instances":   {5, "1", "4Gi", "100Gi", "20Gi", "50Gi"},
		"fewer instances":  {1, "1", "4Gi", "100Gi", "20Gi", "50Gi"},
		"all of it larger": {4, "2", "8Gi", "200Gi", "40Gi", "80Gi"},
		"taken out":        {},
	} {
		text := stated(changed)
		if changed.instances == 0 {
			text = class
		}
		alike(t, name, stated(start), text, written(start), written(changed))
	}
}

// alike holds the change of a resource to that of the pods, the claims and the
// Services that its operator makes of it, each written out.
func alike(t *testing.T, name, before, after, writtenBefore, writtenAfter string) {
	t.Helper()
	got, want := Compare("shop", read(t, before), read(t, after)), Compare("shop", read(t, writtenBefore), read(t, writtenAfter))
	if got.Sentence() != want.Sentence() || got.Volumes != want.Volumes || got.LoadBalancers != want.LoadBalancers || !reflect.DeepEqual(got.Least, want.Least) || !reflect.DeepEqual(got.Most, want.Most) {
		t.Errorf("%s: %q with %+v, want %q with %+v", name, got.Sentence(), got.Volumes, want.Sentence(), want.Volumes)
	}
	in := Cluster{Region: inFrankfurt}
	gotDisks, wantDisks := strings.Split(said(billedOf(t, in, before, after)), "\n"), strings.Split(said(billedOf(t, in, writtenBefore, writtenAfter)), "\n")
	slices.Sort(gotDisks)
	slices.Sort(wantDisks)
	if !slices.Equal(gotDisks, wantDisks) {
		t.Errorf("%s: the volumes are\n%s\nwant\n%s", name, strings.Join(gotDisks, "\n"), strings.Join(wantDisks, "\n"))
	}
}

// TestWhatAnOperatorMakesOfItsResource follows the fields and the defaults of
// the schemas that each operator publishes.
func TestWhatAnOperatorMakesOfItsResource(t *testing.T) {
	const (
		sized     = "resources: {requests: {cpu: 500m, memory: 1Gi}}"
		disk      = "storage: {type: persistent-claim, size: 100Gi, class: quick}"
		instances = "instances: 2, " + sized + ", storage: {size: 10Gi}"
		balancer  = "service: {spec: {type: LoadBalancer}}"
	)
	pool := func(name, metadata, spec string) string { return resource(ofPool, name, ofQueue+metadata, spec) }
	listener := func(with string) string {
		return resource(ofKafka, "queue", "", "kafka: {listeners: [{name: plain, type: internal}, {name: out, type: loadbalancer"+with+"}]}")
	}
	brokers, controllers := pool("own", "", "replicas: 2, roles: [broker], "+sized+", storage: {type: ephemeral}"), pool("rule", "", "replicas: 3, roles: [controller], "+sized+", storage: {type: ephemeral}")
	const theirs = "KafkaNodePool own: 2 of 500m 1024Mi\nKafkaNodePool rule: 3 of 500m 1024Mi"
	for name, c := range map[string]struct{ text, want string }{
		"a database":                {resource(ofPostgres, "db", "", instances), "Cluster db: 2 of 500m 1024Mi\ndb-1: 10Gi\ndb-2: 10Gi"},
		"one of a single instance":  {resource(ofPostgres, "db", "", "storage: {size: 10Gi}"), "Cluster db: 1 of 0m 0Mi\ndb-1: 10Gi"},
		"one that sleeps":           {resource(ofPostgres, "db", `, annotations: {cnpg.io/hibernation: "on"}`, instances+", walStorage: {size: 5Gi}"), "Cluster db: 0 of 500m 1024Mi\ndb-1: 10Gi\ndb-1-wal: 5Gi\ndb-2: 10Gi\ndb-2-wal: 5Gi"},
		"one with space to work in": {resource(ofPostgres, "db", "", "storage: {size: 10Gi}, ephemeralVolumeSource: {volumeClaimTemplate: {spec: {resources: {requests: {storage: 4Gi}}}}}"), "Cluster db: 1 of 0m 0Mi\ndb-1: 10Gi\ndb-1-scratch-data: 4Gi"},
		"one that faces the network": {resource(ofPostgres, "db", "", "storage: {size: 10Gi}, managed: {services: {additional: [{serviceTemplate: {metadata: {name: db-out}, spec: {type: LoadBalancer}}}, {serviceTemplate: {metadata: {name: db-in}}}]}}"),
			"Cluster db: 1 of 0m 0Mi\ndb-1: 10Gi\nService db-out"},
		"the pooler of one": {resource("postgresql.cnpg.io/v1 Pooler", "db-rw", "", "instances: 3, template: {spec: {containers: [{name: pgbouncer, "+sized+"}]}}, serviceTemplate: {spec: {type: LoadBalancer}}"),
			"Pooler db-rw: 3 of 500m 1024Mi\nService db-rw"},

		"a pool of brokers": {pool("own", "", "replicas: 2, roles: [broker], "+sized+", "+disk), "KafkaNodePool own: 2 of 500m 1024Mi\ndata-queue-own-0: 100Gi quick\ndata-queue-own-1: 100Gi quick"},
		"one of several disks": {pool("own", "", "replicas: 1, roles: [broker], "+sized+", storage: {type: jbod, volumes: [{id: 0, type: persistent-claim, size: 100Gi}, {id: 3, type: persistent-claim, size: 50Gi}, {id: 4, type: ephemeral}]}"),
			"KafkaNodePool own: 1 of 500m 1024Mi\ndata-0-queue-own-0: 100Gi\ndata-3-queue-own-0: 50Gi"},
		"one that takes the size of its Kafka": {resource(ofOldKafka, "queue", "", "kafka: {"+sized+"}") + pool("own", "", "replicas: 1, roles: [broker], storage: {type: ephemeral}"), "KafkaNodePool own: 1 of 500m 1024Mi"},
		"one whose Kafka is elsewhere":         {resource(ofOldPool, "own", ofQueue, "replicas: 2, roles: [broker], "+disk), "named: KafkaNodePool own"},
		"one whose Kafka has no size to give":  {pool("own", "", "replicas: 1, roles: [broker], "+disk), "KafkaNodePool own: 1 of 0m 0Mi\ndata-queue-own-0: 100Gi quick"},
		"a Kafka whose pools are elsewhere":    {resource(ofOldKafka, "queue", "", "kafka: {"+sized+"}, entityOperator: {topicOperator: {"+sized+"}}"), "named: Kafka queue"},
		"a class for each broker":              {pool("own", "", "replicas: 2, roles: [broker], storage: {type: persistent-claim, size: 100Gi, overrides: [{broker: 0, class: a}]}"), "named: KafkaNodePool own"},
		"a load balancer for each broker":      {listener("") + brokers + controllers, theirs + "\nService queue-kafka-out-bootstrap\nService queue-own-out-0\nService queue-own-out-1"},
		"none for all of them":                 {listener(", configuration: {createBootstrapService: false}") + brokers + controllers, theirs + "\nService queue-own-out-0\nService queue-own-out-1"},
		"what runs beside the brokers": {resource(ofKafka, "queue", "", "kafka: {}, entityOperator: {topicOperator: {"+sized+"}, userOperator: {"+sized+"}}, cruiseControl: {"+sized+"}, kafkaExporter: {"+sized+"}"),
			"Kafka queue-cruise-control: 1 of 500m 1024Mi\nKafka queue-entity-operator: 1 of 1000m 2048Mi\nKafka queue-kafka-exporter: 1 of 500m 1024Mi"},
		"a Kafka of before the pools": {resource(ofOldKafka, "queue", "", "kafka: {replicas: 1, "+sized+", "+disk+"}, zookeeper: {replicas: 1, "+sized+", storage: {type: persistent-claim, size: 5Gi}}"),
			"Kafka queue-kafka: 1 of 500m 1024Mi\nKafka queue-zookeeper: 1 of 500m 1024Mi\ndata-queue-kafka-0: 100Gi quick\ndata-queue-zookeeper-0: 5Gi"},
		"one whose nodes are in pools already": {resource(ofOldKafka, "queue", ", annotations: {strimzi.io/node-pools: enabled, strimzi.io/kraft: enabled}", "kafka: {replicas: 3, "+sized+", "+disk+"}, zookeeper: {replicas: 3, storage: {type: ephemeral}}") + brokers,
			"KafkaNodePool own: 2 of 500m 1024Mi"},
		"one whose nodes are in pools with no word of it": {resource(ofOldKafka, "queue", "", "kafka: {replicas: 3, "+sized+", "+disk+"}, zookeeper: {replicas: 3, "+sized+", storage: {type: ephemeral}}") + brokers,
			"KafkaNodePool own: 2 of 500m 1024Mi"},
		"one that has ZooKeeper beside its pools": {resource(ofOldKafka, "queue", ", annotations: {strimzi.io/node-pools: enabled}", "kafka: {}, zookeeper: {replicas: 3, "+sized+", storage: {type: ephemeral}}") + brokers,
			"KafkaNodePool own: 2 of 500m 1024Mi\nKafka queue-zookeeper: 3 of 500m 1024Mi"},
		"Kafka's connectors":                 {resource("kafka.strimzi.io/v1 KafkaConnect", "sync", "", "replicas: 2, "+sized), "KafkaConnect sync: 2 of 500m 1024Mi"},
		"connectors of no stated number":     {resource("kafka.strimzi.io/v1beta2 KafkaConnect", "sync", "", sized), "KafkaConnect sync: 3 of 500m 1024Mi"},
		"a bridge of no stated number":       {resource("kafka.strimzi.io/v1beta2 KafkaBridge", "sync", "", sized), "KafkaBridge sync: 1 of 500m 1024Mi"},
		"connectors that have to state one":  {resource("kafka.strimzi.io/v1 KafkaConnect", "sync", "", sized), "named: KafkaConnect sync"},
		"a search cluster that says nothing": {resource(ofElastic, "logs", "", "nodeSets: [{name: hot, count: 2}]"), "Elasticsearch logs-es-hot: 2 of 0m 2048Mi\nelasticsearch-data-logs-es-hot-0: 1Gi\nelasticsearch-data-logs-es-hot-1: 1Gi"},
		"one of two node sets": {resource(ofElastic, "logs", "", "http: {"+balancer+"}, nodeSets: [{name: rule, count: 1, "+sized+"}, {name: hot, count: 1, podTemplate: {spec: {containers: [{name: elasticsearch, "+sized+"}, {name: side, resources: {limits: {cpu: 250m}}}]}}, volumeClaimTemplates: [{metadata: {name: elasticsearch-data}, spec: {storageClassName: quick, resources: {requests: {storage: 200Gi}}}}]}]"),
			"Elasticsearch logs-es-hot: 1 of 750m 1024Mi\nElasticsearch logs-es-rule: 1 of 500m 1024Mi\nelasticsearch-data-logs-es-rule-0: 1Gi\nelasticsearch-data-logs-es-hot-0: 200Gi quick\nService logs-es-http"},
		"one with the short form of its size": {resource(ofElastic, "logs", "", "nodeSets: [{name: hot, count: 1, resources: {limits: {memory: 8Gi}, storage: 300Gi}, podTemplate: {spec: {containers: [{name: elasticsearch, "+sized+"}]}}}]"),
			"Elasticsearch logs-es-hot: 1 of 500m 1024Mi\nelasticsearch-data-logs-es-hot-0: 300Gi"},
		"one that keeps nothing": {resource(ofElastic, "logs", "", "nodeSets: [{name: hot, count: 1, podTemplate: {spec: {volumes: [{name: elasticsearch-data, emptyDir: {}}]}}}]"), "Elasticsearch logs-es-hot: 1 of 0m 2048Mi"},
		"one that scales by itself": {resource(ofElastic, "logs", "", "nodeSets: [{name: hot, count: 1}]") + resource("autoscaling.k8s.elastic.co/v1alpha1 ElasticsearchAutoscaler", "logs", "", "elasticsearchRef: {name: logs}"),
			"named: Elasticsearch logs\nnamed: ElasticsearchAutoscaler logs"},
		"a Kibana":                          {resource(ofKibana, "view", "", "count: 2, http: {"+balancer+"}"), "Kibana view: 2 of 0m 2048Mi\nService view-kb-http"},
		"a Kibana with pods for tasks":      {resource(ofKibana, "view", "", "count: 2, backgroundTasks: {count: 1}"), "named: Kibana view"},
		"another operator's":                {resource("example.com/v1 Cache", "fast", "", "replicas: 3, "+sized), "named: Cache fast"},
		"a version that nothing here knows": {resource("postgresql.cnpg.io/v2 Cluster", "db", "", "storage: {size: 10Gi}"), "named: Cluster db"},
		"a Beat of the usual size":          {resource("beat.k8s.elastic.co/v1beta1 Beat", "in", "", "type: filebeat, daemonSet: {}"), "named: Beat in"},
		"what makes no pod":                 {resource("postgresql.cnpg.io/v1 Database", "app", "", "name: app"), ""},
		"a size in a form of its own":       {resource(ofPostgres, "db", "", "instances: some, "+sized), "named: Cluster db"},
		"a size that is no amount":          {resource(ofPostgres, "db", "", "storage: {size: large}, "+sized), "named: Cluster db"},
	} {
		makes(t, name, c.text, c.want)
	}
}

// makes holds what an operator makes of the resources to what is wanted.
func makes(t *testing.T, name, text, want string) {
	t.Helper()
	if got := made(read(t, text)); got != want {
		t.Errorf("%s:\n%s\nwant\n%s", name, got, want)
	}
}

// TestAnOperatorKeepsTheVolumesItSaysItKeeps takes nodes, volumes and whole
// resources away.
func TestAnOperatorKeepsTheVolumesItSaysItKeeps(t *testing.T) {
	pool := func(replicas int, deletes bool, size string) string {
		return resource(ofPool, "own", ofQueue, fmt.Sprintf("replicas: %d, roles: [broker], resources: {limits: {cpu: 1}}, storage: {type: persistent-claim, size: %s, deleteClaim: %t}", replicas, size, deletes))
	}
	search := func(policy, sets string) string {
		return resource(ofElastic, "logs", "", "volumeClaimDeletePolicy: "+policy+", nodeSets: ["+sets+"]")
	}
	const (
		hot, cold       = "{name: hot, count: 3}", "{name: cold, count: 2}"
		always, onScale = "DeleteOnScaledownAndClusterDeletion", "DeleteOnScaledownOnly"
	)
	// disks are the volumes of three brokers, each the number and the size.
	disks := func(all ...string) string {
		text := ""
		for _, each := range all {
			id, size, _ := strings.Cut(each, ", ")
			text += "{id: " + id + ", type: persistent-claim, deleteClaim: true, size: " + size + "}, "
		}
		return resource(ofPool, "own", ofQueue, "replicas: 3, roles: [broker], storage: {type: jbod, volumes: ["+strings.TrimSuffix(text, ", ")+"]}")
	}
	old := resource(ofOldKafka, "queue", "", "kafka: {replicas: 3, storage: {type: persistent-claim, size: 100Gi}}, zookeeper: {replicas: 1, storage: {type: ephemeral}}")
	for name, c := range map[string]struct {
		before, after string
		gib           int64
	}{
		"fewer brokers":                     {pool(3, false, "100Gi"), pool(1, false, "100Gi"), 300},
		"fewer, and larger":                 {pool(3, false, "100Gi"), pool(1, false, "200Gi"), 400},
		"fewer brokers, with their claims":  {pool(3, true, "100Gi"), pool(1, true, "100Gi"), 100},
		"no brokers":                        {pool(3, false, "100Gi"), other, 300},
		"no brokers, with their claims":     {pool(3, true, "100Gi"), other, 0},
		"brokers that move into a pool":     {old, resource(ofOldKafka, "queue", ", annotations: {strimzi.io/node-pools: enabled}", "kafka: {}") + resource(ofOldPool, "kafka", ofQueue, "replicas: 3, roles: [broker], storage: {type: persistent-claim, size: 100Gi}"), 300},
		"fewer nodes of a search cluster":   {search(onScale, hot), search(onScale, "{name: hot, count: 1}"), 1},
		"no node set, though it keeps some": {search(onScale, hot+", "+cold), search(onScale, hot), 3},
		"no search cluster, and it keeps":   {search(onScale, hot), other, 3},
		"no search cluster, and all of it":  {search(always, hot), other, 0},
		"a database that goes to sleep":     {resource(ofPostgres, "db", "", "instances: 2, storage: {size: 5Gi}"), resource(ofPostgres, "db", `, annotations: {cnpg.io/hibernation: "on"}`, "instances: 2, storage: {size: 5Gi}"), 10},
		"one that Helm leaves in its place": {resource(ofPostgres, "db", ", annotations: {helm.sh/resource-policy: keep}", "instances: 2, storage: {size: 5Gi}"), other, 10},
		// The operator refuses to take a volume from a database that runs.
		"a log with no volume any more":         {resource(ofPostgres, "db", "", "storage: {size: 5Gi}, walStorage: {size: 3Gi}"), resource(ofPostgres, "db", "", "storage: {size: 5Gi}"), 8},
		"a tablespace less, on fewer instances": {resource(ofPostgres, "db", "", "instances: 3, storage: {size: 5Gi}, tablespaces: [{name: a, storage: {size: 3Gi}}, {name: b, storage: {size: 2Gi}}]"), resource(ofPostgres, "db", "", "instances: 2, storage: {size: 5Gi}, tablespaces: [{name: b, storage: {size: 2Gi}}]"), 20},
		"a log less on a database that sleeps":  {resource(ofPostgres, "db", `, annotations: {cnpg.io/hibernation: "on"}`, "storage: {size: 5Gi}, walStorage: {size: 3Gi}"), resource(ofPostgres, "db", `, annotations: {cnpg.io/hibernation: "on"}`, "storage: {size: 5Gi}"), 8},
		"a database and its log, taken out":     {resource(ofPostgres, "db", "", "storage: {size: 5Gi}, walStorage: {size: 3Gi}"), other, 0},
		// The claims of the brokers that go say what they said before.
		"fewer brokers, and claims that go from now on":   {pool(3, false, "100Gi"), pool(1, true, "100Gi"), 300},
		"fewer brokers, and claims that stay from now on": {pool(3, true, "100Gi"), pool(1, false, "100Gi"), 100},
		// Strimzi ignores a change of the type of a storage.
		"brokers that would keep nothing": {pool(3, true, "100Gi"), resource(ofPool, "own", ofQueue, "replicas: 3, roles: [broker], storage: {type: ephemeral}"), 300},
		// It ignores what else the change does to a storage that it refuses.
		"a volume less beside one that is as it was": {disks("0, 100Gi", "1, 200Gi"), disks("0, 100Gi"), 300},
		"a volume less beside a smaller one":         {disks("0, 100Gi", "1, 200Gi"), disks("0, 50Gi"), 750},
		// Elastic's operator refuses to take a claim from the nodes of a set.
		"nodes that would keep nothing":      {search(always, hot), search(always, "{name: hot, count: 3, podTemplate: {spec: {volumes: [{name: elasticsearch-data, emptyDir: {}}]}}}"), 3},
		"a node set in the place of another": {search(always, hot), search(always, cold), 2},
	} {
		leaves(t, name, c.before, c.after, c.gib)
	}
}

// leaves holds the volumes after a change to so many GiB, both in the count and
// in the plan.
func leaves(t *testing.T, name, before, after string, gib int64) {
	t.Helper()
	if got := Compare("", read(t, before), read(t, after)).Volumes.After >> 30; got != gib {
		t.Errorf("%s: %d GiB stay, want %d", name, got, gib)
	}
	var billed int64
	for _, one := range billedOf(t, Cluster{Region: inGoogles}, before, after) {
		if one.Kind == "PersistentVolumeClaim" {
			size, _ := one.Values["size"].(int64)
			billed += size
		}
	}
	if billed != gib {
		t.Errorf("%s: %d GiB are priced, want %d", name, billed, gib)
	}
}

// TestAnOperatorTakesNoSmallerVolume says so on the volume, and says nothing of
// a larger one.
func TestAnOperatorTakesNoSmallerVolume(t *testing.T) {
	database := func(size, class string) string {
		return resource(ofPostgres, "db", "", "storage: {size: "+size+", storageClass: "+class+"}")
	}
	fixed := strings.Replace(database("20Gi", "premium-rwo"), "storage: {", "storage: {resizeInUseVolumes: false, ", 1)
	for name, c := range map[string]struct {
		after string
		notes int
	}{
		"larger": {database("20Gi", "premium-rwo"), 0}, "larger, where it resizes none": {fixed, 1}, "smaller": {database("5Gi", "premium-rwo"), 1}, "of another class": {database("10Gi", "standard-rwo"), 1},
	} {
		all := billedOf(t, Cluster{Region: inGoogles}, database("10Gi", "premium-rwo"), c.after)
		if len(all) != 1 || len(all[0].Notes) != c.notes {
			t.Errorf("a volume that is %s: %+v, want %d notes", name, all, c.notes)
		}
	}
}

// TestAVolumeThatAnOperatorKeepsSaysSo changes the type of a storage of Kafka,
// which Strimzi ignores.
func TestAVolumeThatAnOperatorKeepsSaysSo(t *testing.T) {
	pool := func(storage string) string {
		return resource(ofPool, "own", ofQueue, "replicas: 1, roles: [broker], storage: {"+storage+"}")
	}
	const disk = "type: persistent-claim, size: 100Gi, class: premium-rwo"
	got := map[string]string{}
	for _, one := range billedOf(t, Cluster{Region: inGoogles}, pool(disk), pool("type: jbod, volumes: [{id: 0, "+disk+"}]")) {
		for _, note := range one.Notes {
			got[one.Address] += note.Reason
		}
	}
	want := map[string]string{
		"PersistentVolumeClaim data-queue-own-0":   "The operator refuses a change that takes this volume away, so the volume stays and is billed.",
		"PersistentVolumeClaim data-0-queue-own-0": "The same change takes a volume away, which the operator refuses, so this volume does not come either. The figure counts it.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the notes are %q, want %q", got, want)
	}
}

// TestAnOperatorGivesNoNewVolumeToPodsThatAreThere reads the notes on volumes
// that the resource states and that do not come, or do not change.
func TestAnOperatorGivesNoNewVolumeToPodsThatAreThere(t *testing.T) {
	volume := disk("5Gi")
	const (
		claimed = "type: persistent-claim, size: 100Gi"
		noNew   = "gives no new volume to pods that are there"
		ignores = "ignores this one with it"
		smaller = "cannot make one smaller"
		fills   = "makes the volume larger as it fills"
	)
	pool := func(storage string) string {
		return resource(ofPool, "own", ofQueue, "replicas: 1, roles: [broker], storage: {"+storage+"}")
	}
	jbod := func(volumes string) string { return pool("type: jbod, volumes: [" + volumes + "]") }
	claims := func(names ...string) string {
		text := ""
		for _, name := range names {
			text += "{metadata: {name: " + name + "}, spec: {resources: {requests: {storage: 10Gi}}}}, "
		}
		return "volumeClaimTemplates: [" + strings.TrimSuffix(text, ", ") + "]"
	}
	search := func(sets string) string { return resource(ofElastic, "logs", "", "nodeSets: ["+sets+"]") }
	queue := func(size string) string {
		return resource(ofRabbit, "queue", "", "persistence: {storage: "+size+"}")
	}
	database := func(more string) string {
		return resource(ofMySQL, "db", "", "mysql: {clusterType: async, size: 1"+more+"}")
	}
	grows := func(more string) string {
		return resource(ofXtraDB, "db", "", "pxc: {size: 1, "+volume+"}, storageScaling: {enableVolumeScaling: true"+more+"}")
	}
	for name, c := range map[string]struct {
		before, after string
		want          []string
	}{
		"brokers with no claim":               {pool("type: ephemeral"), pool(claimed), []string{noNew}},
		"brokers whose type changes":          {pool("type: ephemeral"), jbod("{id: 0, " + claimed + "}"), []string{noNew}},
		"a volume more":                       {jbod("{id: 0, " + claimed + "}"), jbod("{id: 0, " + claimed + "}, {id: 1, " + claimed + "}"), []string{"", ""}},
		"a volume more beside one with none":  {jbod("{id: 0, type: ephemeral}"), jbod("{id: 0, type: ephemeral}, {id: 1, " + claimed + "}"), []string{""}},
		"a volume more beside a smaller one":  {jbod("{id: 0, type: persistent-claim, size: 200Gi}"), jbod("{id: 0, " + claimed + "}, {id: 1, " + claimed + "}"), []string{smaller, ignores}},
		"a larger volume beside a smaller":    {jbod("{id: 0, type: persistent-claim, size: 200Gi}, {id: 1, type: persistent-claim, size: 50Gi}"), jbod("{id: 0, " + claimed + "}, {id: 1, " + claimed + "}"), []string{smaller, ignores}},
		"a pool that is new":                  {other, pool(claimed), []string{""}},
		"a claim more of a search cluster":    {search("{name: hot, count: 1, " + claims("elasticsearch-data") + "}"), search("{name: hot, count: 1, " + claims("elasticsearch-data", "logs") + "}"), []string{"", noNew}},
		"a node set more":                     {search("{name: hot, count: 1}"), search("{name: hot, count: 1}, {name: cold, count: 1}"), []string{"", ""}},
		"a claim more of a Logstash":          {resource(ofLogstash, "in", "", "count: 1"), resource(ofLogstash, "in", "", "count: 1, "+claims("queue")), []string{noNew, ""}},
		"a queue that had no volume":          {queue(`"0"`), queue("10Gi"), []string{noNew}},
		"a database that had no volume":       {database(""), database(", " + volume), []string{noNew}},
		"a volume that the operator grows":    {grows(""), grows(", autoscaling: {enabled: true}"), []string{fills}},
		"one that the operator does not grow": {grows(""), grows(", enableExternalAutoscaling: true, autoscaling: {enabled: true}"), []string{""}},
	} {
		var got []string
		for _, one := range billedOf(t, Cluster{Region: inGoogles}, c.before, c.after) {
			note := ""
			for _, part := range one.Notes {
				note += part.Reason
			}
			got = append(got, note)
		}
		if !slices.EqualFunc(got, c.want, func(note, part string) bool { return (note == "") == (part == "") && strings.Contains(note, part) }) {
			t.Errorf("%s: the notes are %q, want %q", name, got, c.want)
		}
	}
}

// TestAPoolTakesWhatItLeavesOutFromTheTemplateOfItsKafka has Autopilot raise a
// pod that keeps to nodes of its own, and a listener whose load balancers are of
// the type that the template names.
func TestAPoolTakesWhatItLeavesOutFromTheTemplateOfItsKafka(t *testing.T) {
	const (
		kind  = "service.beta.kubernetes.io/aws-load-balancer-type: "
		apart = "pod: {tolerations: [{key: group, value: a}], affinity: {nodeAffinity: {requiredDuringSchedulingIgnoredDuringExecution: {nodeSelectorTerms: [{matchExpressions: [{key: group, operator: In, values: [a]}]}]}}}}"
	)
	kafka := resource(ofKafka, "queue", "", "kafka: {listeners: [{name: out, type: loadbalancer}], template: {"+apart+", externalBootstrapService: {metadata: {annotations: {"+kind+"nlb}}}, perPodService: {metadata: {annotations: {"+kind+"nlb}}}}}")
	pool := func(template string) string {
		return resource(ofPool, "own", ofQueue, "replicas: 1, roles: [broker], resources: {requests: {cpu: 100m, memory: 128Mi}}, storage: {type: ephemeral}"+template)
	}
	for template, c := range map[string]struct {
		cpu      int64
		balancer string
	}{
		"": {500, "aws_lb load_balancer_type=network internal=false"},
		", template: {perPodService: {metadata: {annotations: {" + kind + "external}}}}": {500, "aws_lb load_balancer_type=network internal=true"},
		", template: {pod: {}, perPodService: {metadata: {annotations: {}}}}":            {100, "aws_elb internal=false"},
	} {
		var cpu any
		for _, one := range billedOf(t, Cluster{Region: inGoogles, ByRequests: true}, "", kafka+pool(template)) {
			if one.Kind == "KafkaNodePool" {
				cpu = one.Values["vcpu_millis"]
			}
		}
		if cpu != c.cpu {
			t.Errorf("%s: the pod is billed for %v, want %d", template, cpu, c.cpu)
		}
		want := "Service queue-kafka-out-bootstrap: aws_lb load_balancer_type=network internal=false\nService queue-own-out-0: " + c.balancer
		if got := said(billedOf(t, Cluster{Region: inFrankfurt}, "", kafka+pool(template))); got != want {
			t.Errorf("%s: the load balancers are\n%s\nwant\n%s", template, got, want)
		}
	}
}

// TestAResourceThatOneSideCannotCountIsNamed keeps the pods of such a resource
// out of both sides, for they would seem to come or to go. It names what the
// change edits, here the autoscaler and not the search cluster it is for.
func TestAResourceThatOneSideCannotCountIsNamed(t *testing.T) {
	const autoscaler = "autoscaling.k8s.elastic.co/v1alpha1 ElasticsearchAutoscaler"
	search := resource(ofElastic, "logs", "", "nodeSets: [{name: hot, count: 3}], http: {service: {spec: {type: LoadBalancer}}}")
	scaled := search + resource(autoscaler, "logs", "", "elasticsearchRef: {name: logs}")
	kafka := func(size string) string {
		return resource(ofOldKafka, "queue", "", "kafka: {resources: {requests: {cpu: "+size+"}}}") + resource(ofPool, "own", ofQueue, "replicas: 3, storage: {type: ephemeral}")
	}
	for name, c := range map[string]struct {
		before, after string
		want          []string
	}{
		"an autoscaler that comes":     {search, scaled, []string{"ElasticsearchAutoscaler logs"}},
		"one that goes":                {scaled, search, []string{"ElasticsearchAutoscaler logs"}},
		"a Kafka of no readable size":  {kafka("1"), kafka("much"), []string{"Kafka queue"}},
		"fewer nodes of a queue":       {resource(ofRabbit, "queue", "", "replicas: 3"), resource(ofRabbit, "queue", "", "replicas: 1"), []string{"RabbitmqCluster queue"}},
		"a database of no such change": {resource(ofPostgres, "db", "", "storage: {size: 1Gi}"), resource(ofPostgres, "db", "", "storage: {size: some}"), []string{"Cluster db"}},
	} {
		d := Compare("", read(t, c.before), read(t, c.after))
		var got []string
		for _, of := range d.Custom {
			got = append(got, of.Kind+" "+of.Path())
			// Only the queue's operator turns the change down.
			if refuses := of.Note == focusfile.NoteOperatorRefuses; refuses != (name == "fewer nodes of a queue") || !refuses && of.Note != "" {
				t.Errorf("%s: the note on %s is %q", name, of.Path(), of.Note)
			}
		}
		if !slices.Equal(got, c.want) || len(d.Workloads) != 0 || d.Volumes != (focusfile.CountChange{}) || d.LoadBalancers != (focusfile.CountChange{}) {
			t.Errorf("%s: it names %q with the workloads %+v, the volumes %+v and the load balancers %+v, want %q alone", name, got, d.Workloads, d.Volumes, d.LoadBalancers, c.want)
		}
		if all := billedOf(t, Cluster{Region: inGoogles, ByRequests: true}, c.before, c.after); len(all) != 0 {
			t.Errorf("%s: %s are priced", name, said(all))
		}
	}
	// What the change leaves as it is, is not named, whether counted or not.
	if d := Compare("", read(t, scaled), read(t, scaled)); len(d.Custom) != 0 {
		t.Errorf("a resource that stays as it is is named: %+v", d.Custom)
	}
}
