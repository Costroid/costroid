package manifests

import (
	"fmt"
	"strings"
	"testing"
)

const (
	ofPrometheus   = "monitoring.coreos.com/v1 Prometheus"
	ofAlertmanager = "monitoring.coreos.com/v1 Alertmanager"
	ofRuler        = "monitoring.coreos.com/v1 ThanosRuler"
	ofAgent        = "monitoring.coreos.com/v1alpha1 PrometheusAgent"
	ofLogstash     = "logstash.k8s.elastic.co/v1alpha1 Logstash"
	ofRabbit       = "rabbitmq.com/v1beta1 RabbitmqCluster"
	ofXtraDB       = "pxc.percona.com/v1 PerconaXtraDBCluster"
	ofMySQL        = "ps.percona.com/v1 PerconaServerMySQL"
	ofMongoDB      = "psmdb.percona.com/v1 PerconaServerMongoDB"
	ofPercona      = "pgv2.percona.com/v2 PerconaPGCluster"

	other = "---\napiVersion: v1\nkind: ConfigMap\nmetadata: {name: other}\n"
	sized = "resources: {requests: {cpu: 500m, memory: 1Gi}}"
	small = "resources: {requests: {cpu: 100m, memory: 256Mi}}"
)

// disk is the volume of a resource of Percona.
func disk(size string) string {
	return "volumeSpec: {persistentVolumeClaim: {resources: {requests: {storage: " + size + "}}}}"
}

// TestAResourceReadsAsTheSetsItsOperatorMakes changes the size, the count and
// the requests of a resource of each kind, and the StatefulSets that its
// operator makes of it, written out. Both changes read the same.
func TestAResourceReadsAsTheSetsItsOperatorMakes(t *testing.T) {
	type size struct {
		count             int
		cpu, memory, disk string
	}
	// set is a StatefulSet whose pods run containers of these requests, and
	// drops says that its claims go with it.
	set := func(name, claim string, count int, disk string, drops bool, requests ...string) string {
		text, keeps := "", ""
		for _, each := range requests {
			text += "{resources: {requests: {" + each + "}}}, "
		}
		if drops {
			keeps = ", persistentVolumeClaimRetentionPolicy: {whenDeleted: Delete}"
		}
		if claim != "" {
			keeps += ", volumeClaimTemplates: [{metadata: {name: " + claim + "}, spec: {resources: {requests: {storage: " + disk + "}}}}]"
		}
		return resource("apps/v1 StatefulSet", name, ", namespace: shop", fmt.Sprintf("replicas: %d, template: {spec: {containers: [%s]}}%s", count, text, keeps))
	}
	requests := func(s size) string { return fmt.Sprintf("cpu: %q, memory: %s", s.cpu, s.memory) }
	const beside = "cpu: 100m, memory: 256Mi"
	storage := func(s size) string {
		return "storage: {volumeClaimTemplate: {spec: {resources: {requests: {storage: " + s.disk + "}}}}}"
	}
	for of, c := range map[string]struct {
		metadata        string
		stated, written func(size) string
	}{
		ofPrometheus: {"", func(s size) string {
			return fmt.Sprintf("replicas: %d, shards: 2, thanos: {%s}, resources: {requests: {%s}}, %s", s.count, small, requests(s), storage(s))
		}, func(s size) string {
			return set("prometheus-it", "prometheus-it-db", s.count, s.disk, false, requests(s), beside) + set("prometheus-it-shard-1", "prometheus-it-db", s.count, s.disk, false, requests(s), beside)
		}},
		ofAgent: {"", func(s size) string {
			return fmt.Sprintf("replicas: %d, resources: {requests: {%s}}, %s", s.count, requests(s), storage(s))
		}, func(s size) string {
			return set("prom-agent-it", "prom-agent-it-db", s.count, s.disk, false, requests(s))
		}},
		ofAlertmanager: {"", func(s size) string {
			return fmt.Sprintf("replicas: %d, resources: {requests: {%s}}, %s", s.count, requests(s), storage(s))
		}, func(s size) string {
			return set("alertmanager-it", "alertmanager-it-db", s.count, s.disk, false, requests(s))
		}},
		ofRuler: {"", func(s size) string {
			return fmt.Sprintf("replicas: %d, resources: {requests: {%s}}, %s", s.count, requests(s), storage(s))
		}, func(s size) string {
			return set("thanos-ruler-it", "thanos-ruler-it-data", s.count, s.disk, false, requests(s))
		}},
		ofLogstash: {"", func(s size) string {
			return fmt.Sprintf("count: %d, resources: {requests: {%s}}, volumeClaimTemplates: [{metadata: {name: logstash-data}, spec: {resources: {requests: {storage: %s}}}}]", s.count, requests(s), s.disk)
		}, func(s size) string { return set("it-ls", "logstash-data", s.count, s.disk, false, requests(s)) }},
		ofRabbit: {"", func(s size) string {
			return fmt.Sprintf("replicas: %d, resources: {requests: {%s}}, persistence: {storage: %s}", s.count, requests(s), s.disk)
		}, func(s size) string { return set("it-server", "persistence", s.count, s.disk, true, requests(s)) }},
		ofXtraDB: {", finalizers: [percona.com/delete-pxc-pvc]", func(s size) string {
			return fmt.Sprintf("pxc: {size: %d, resources: {requests: {%s}}, %s}, logcollector: {enabled: true, %s}, haproxy: {enabled: true, size: 2, %s}", s.count, requests(s), disk(s.disk), small, small)
		}, func(s size) string {
			return set("it-pxc", "datadir", s.count, s.disk, true, requests(s), beside, beside) + set("it-haproxy", "", 2, "", true, beside)
		}},
		ofMySQL: {"", func(s size) string {
			return fmt.Sprintf("mysql: {clusterType: group-replication, size: %d, resources: {requests: {%s}}, %s}, backup: {enabled: true, %s}, proxy: {router: {enabled: true, size: 2, %s}}", s.count, requests(s), disk(s.disk), small, small)
		}, func(s size) string {
			return set("it-mysql", "datadir", s.count, s.disk, false, requests(s), beside) + set("it-router", "", 2, "", false, beside)
		}},
		ofMongoDB: {"", func(s size) string {
			return fmt.Sprintf("replsets: [{name: rs0, size: %d, resources: {requests: {%s}}, %s}], sharding: {enabled: true, configsvrReplSet: {size: 3, %s, %s}, mongos: {size: 2, %s}}", s.count, requests(s), disk(s.disk), small, disk("3Gi"), small)
		}, func(s size) string {
			return set("it-rs0", "mongod-data", s.count, s.disk, false, requests(s)) + set("it-cfg", "mongod-data", 3, "3Gi", false, beside) + set("it-mongos", "", 2, "", false, beside)
		}},
	} {
		start := size{3, "1", "4Gi", "100Gi"}
		stated := func(s size) string { return resource(of, "it", ", namespace: shop"+c.metadata, c.stated(s)) }
		for name, changed := range map[string]size{
			"a larger volume":  {3, "1", "4Gi", "250Gi"},
			"more requests":    {3, "2500m", "16Gi", "100Gi"},
			"more pods":        {5, "1", "4Gi", "100Gi"},
			"fewer pods":       {1, "1", "4Gi", "100Gi"},
			"all of it larger": {4, "2", "8Gi", "200Gi"},
		} {
			if of == ofRabbit && name == "fewer pods" {
				continue // its operator refuses the change
			}
			alike(t, of+", "+name, stated(start), stated(changed), c.written(start), c.written(changed))
		}
		alike(t, of+", taken out", stated(start), other, c.written(start), other)
		alike(t, of+", new", other, stated(start), other, c.written(start))
	}
}

// TestAPerconaPostgresReadsAsThePodsAndClaimsItMakes does the same for the one
// kind of these whose instances are each a set of one pod.
func TestAPerconaPostgresReadsAsThePodsAndClaimsItMakes(t *testing.T) {
	stated := func(replicas int, cpu, data, repo string) string {
		return resource(ofPercona, "it", ", namespace: shop, finalizers: [percona.com/delete-pvc]", fmt.Sprintf(
			"instances: [{name: main, replicas: %d, resources: {requests: {cpu: %q}}, dataVolumeClaimSpec: {resources: {requests: {storage: %s}}}, walVolumeClaimSpec: {resources: {requests: {storage: 10Gi}}}}], proxy: {pgBouncer: {replicas: 2, %s}}, backups: {pgbackrest: {repoHost: {%s}, repos: [{name: repo1, volume: {volumeClaimSpec: {resources: {requests: {storage: %s}}}}}, {name: repo2, s3: {bucket: far}}]}}",
			replicas, cpu, data, small, small, repo))
	}
	written := func(replicas int, cpu, data, repo string) string {
		claim := func(name, size string) string {
			return resource("v1 PersistentVolumeClaim", name, ", namespace: shop", "resources: {requests: {storage: "+size+"}}")
		}
		text := claim("it-repo1", repo)
		for n := range replicas {
			text += resource("v1 Pod", fmt.Sprintf("it-main-%d", n), ", namespace: shop", fmt.Sprintf("containers: [{resources: {requests: {cpu: %q}}}]", cpu))
			text += claim(fmt.Sprintf("it-main-%d-pgdata", n), data) + claim(fmt.Sprintf("it-main-%d-pgwal", n), "10Gi")
		}
		return text + resource("v1 Pod", "it-repo-host-0", ", namespace: shop", "containers: [{"+small+"}]") +
			resource("apps/v1 Deployment", "it-pgbouncer", ", namespace: shop", "replicas: 2, template: {spec: {containers: [{"+small+"}]}}")
	}
	before, writtenBefore := stated(2, "1", "100Gi", "300Gi"), written(2, "1", "100Gi", "300Gi")
	alike(t, "a larger volume", before, stated(2, "1", "250Gi", "300Gi"), writtenBefore, written(2, "1", "250Gi", "300Gi"))
	alike(t, "more room for backups", before, stated(2, "1", "100Gi", "900Gi"), writtenBefore, written(2, "1", "100Gi", "900Gi"))
	alike(t, "more instances", before, stated(3, "2", "100Gi", "300Gi"), writtenBefore, written(3, "2", "100Gi", "300Gi"))
	alike(t, "taken out", before, other, writtenBefore, other)
	alike(t, "new", other, before, other, writtenBefore)
}

// TestWhatTheMonitoringAndTheQueueOperatorsMake follows the fields and the
// defaults of the schemas of the Prometheus and the RabbitMQ operator.
func TestWhatTheMonitoringAndTheQueueOperatorsMake(t *testing.T) {
	const (
		volume = "storage: {volumeClaimTemplate: {spec: {storageClassName: quick, resources: {requests: {storage: 50Gi}}}}}"
		set    = "override: {statefulSet: {spec: "
	)
	for name, c := range map[string]struct{ text, want string }{
		"a Prometheus that says nothing":  {resource(ofPrometheus, "main", "", ""), "Prometheus main: 1 of 0m 0Mi"},
		"one with a volume":               {resource(ofPrometheus, "main", "", sized+", replicas: 2, "+volume), "Prometheus main: 2 of 500m 1024Mi\nprometheus-main-db-prometheus-main-0: 50Gi quick\nprometheus-main-db-prometheus-main-1: 50Gi quick"},
		"one whose volume has a name":     {resource(ofPrometheus, "main", "", "storage: {volumeClaimTemplate: {metadata: {name: data}, spec: {resources: {requests: {storage: 50Gi}}}}}"), "Prometheus main: 1 of 0m 0Mi\ndata-prometheus-main-0: 50Gi"},
		"one of two shards":               {resource(ofPrometheus, "main", "", sized+", shards: 2, "+volume), "Prometheus main: 1 of 500m 1024Mi\nPrometheus prometheus-main-shard-1: 1 of 500m 1024Mi\nprometheus-main-db-prometheus-main-0: 50Gi quick\nprometheus-main-db-prometheus-main-shard-1-0: 50Gi quick"},
		"one with Thanos beside it":       {resource(ofPrometheus, "main", "", sized+", thanos: {"+small+"}"), "Prometheus main: 1 of 600m 1280Mi"},
		"one with more beside it":         {resource(ofPrometheus, "main", "", sized+", containers: [{name: prometheus, resources: {requests: {memory: 8Gi}}}, {name: proxy, "+small+"}, {name: config-reloader}]"), "Prometheus main: 1 of 600m 8448Mi"},
		"one whose reloader has a size":   {resource(ofPrometheus, "main", "", sized+", containers: [{name: config-reloader, "+small+"}]"), "Prometheus main: 1 of 600m 1280Mi"},
		"one in the memory of its node":   {resource(ofPrometheus, "main", "", "storage: {emptyDir: {medium: Memory}, volumeClaimTemplate: {spec: {resources: {requests: {storage: 50Gi}}}}}"), "Prometheus main: 1 of 0m 0Mi"},
		"one whose volume goes with it":   {resource(ofPrometheus, "main", "", "storage: {ephemeral: {volumeClaimTemplate: {spec: {resources: {requests: {storage: 50Gi}}}}}}"), "Prometheus main: 1 of 0m 0Mi\nprometheus-main-0-prometheus-main-db: 50Gi"},
		"one that the operator lets be":   {resource(ofPrometheus, "main", "", sized+", paused: true"), "named: Prometheus main"},
		"an agent":                        {resource(ofAgent, "edge", "", sized+", replicas: 2"), "PrometheusAgent edge: 2 of 500m 1024Mi"},
		"an agent on each node":           {resource(ofAgent, "edge", "", sized+", mode: DaemonSet"), "named: PrometheusAgent edge"},
		"an Alertmanager":                 {resource(ofAlertmanager, "main", "", "replicas: 3"), "Alertmanager main: 3 of 0m 200Mi"},
		"one that asks for processors":    {resource(ofAlertmanager, "main", "", "resources: {requests: {cpu: 50m}}, "+volume), "Alertmanager main: 1 of 50m 200Mi\nalertmanager-main-db-alertmanager-main-0: 50Gi quick"},
		"one that asks for less memory":   {resource(ofAlertmanager, "main", "", "resources: {requests: {memory: 32Mi}}"), "Alertmanager main: 1 of 0m 32Mi"},
		"a ruler of Thanos":               {resource(ofRuler, "rules", "", volume), "ThanosRuler rules: 1 of 0m 200Mi\nthanos-ruler-rules-data-thanos-ruler-rules-0: 50Gi quick"},
		"a RabbitMQ that says nothing":    {resource(ofRabbit, "queue", "", ""), "RabbitmqCluster queue: 1 of 1000m 2048Mi\npersistence-queue-server-0: 10Gi"},
		"one that states its size":        {resource(ofRabbit, "queue", "", sized+", replicas: 2, persistence: {storageClassName: quick, storage: 40Gi}, service: {type: LoadBalancer}"), "RabbitmqCluster queue: 2 of 500m 1024Mi\npersistence-queue-server-0: 40Gi quick\npersistence-queue-server-1: 40Gi quick\nService queue"},
		"one that keeps nothing":          {resource(ofRabbit, "queue", "", `persistence: {storage: "0"}`), "RabbitmqCluster queue: 1 of 1000m 2048Mi"},
		"one of no nodes":                 {resource(ofRabbit, "queue", "", "replicas: 0"), "RabbitmqCluster queue: 0 of 1000m 2048Mi"},
		"a node with more beside it":      {resource(ofRabbit, "queue", "", set+"{replicas: 1, template: {spec: {containers: [{name: rabbitmq, resources: {requests: {cpu: 3}}}, {name: side, "+small+"}]}}}}}"), "RabbitmqCluster queue: 1 of 3100m 2304Mi\npersistence-queue-server-0: 10Gi"},
		"one that states its claims":      {resource(ofRabbit, "queue", "", set+"{volumeClaimTemplates: [{metadata: {name: persistence}, spec: {resources: {requests: {storage: 20Gi}}}}, {metadata: {name: log}, spec: {resources: {requests: {storage: 5Gi}}}}]}}}"), "RabbitmqCluster queue: 1 of 1000m 2048Mi\npersistence-queue-server-0: 20Gi\nlog-queue-server-0: 5Gi"},
		"one whose Service is overridden": {resource(ofRabbit, "queue", "", "override: {service: {spec: {type: LoadBalancer}}}"), "RabbitmqCluster queue: 1 of 1000m 2048Mi\npersistence-queue-server-0: 10Gi\nService queue"},
		"one that waits":                  {resource(ofRabbit, "queue", `, labels: {rabbitmq.com/pauseReconciliation: "true"}`, ""), "named: RabbitmqCluster queue"},
		"a Logstash that says nothing":    {resource(ofLogstash, "in", "", "count: 1"), "Logstash in: 1 of 1000m 2048Mi\nlogstash-data-in-ls-0: 1Gi"},
		"one that says more":              {resource(ofLogstash, "in", "", "count: 1, podTemplate: {spec: {containers: [{name: logstash, "+sized+"}, {name: side, "+small+"}]}}, volumeClaimTemplates: [{metadata: {name: queue}, spec: {storageClassName: quick, resources: {requests: {storage: 8Gi}}}}], services: [{name: beats, service: {spec: {type: LoadBalancer}}}, {name: api}]"), "Logstash in: 1 of 600m 1280Mi\nqueue-in-ls-0: 8Gi quick\nlogstash-data-in-ls-0: 1Gi\nService in-ls-beats"},
		"one that keeps its data nowhere": {resource(ofLogstash, "in", "", "count: 2, "+sized+", podTemplate: {spec: {volumes: [{name: logstash-data, emptyDir: {}}]}}"), "Logstash in: 2 of 500m 1024Mi"},
		"another version of the API":      {resource("rabbitmq.com/v1 RabbitmqCluster", "queue", "", "replicas: 3"), "named: RabbitmqCluster queue"},
		"one of an odd size":              {resource(ofRabbit, "queue", "", "persistence: {storage: much}"), "named: RabbitmqCluster queue"},
	} {
		makes(t, name, c.text, c.want)
	}
}

// TestWhatTheOperatorsOfPerconaMake does the same for the four operators of
// Percona.
func TestWhatTheOperatorsOfPerconaMake(t *testing.T) {
	const (
		logs     = "logcollector: {enabled: true, " + small + "}"
		monitor  = "pmm: {enabled: true, " + small + "}"
		out      = "{enabled: true, type: LoadBalancer}"
		instance = "{name: main, " + sized + ", dataVolumeClaimSpec: {resources: {requests: {storage: 9Gi}}}}"
		repo     = "{name: repo1, volume: {volumeClaimSpec: {resources: {requests: {storage: 7Gi}}}}}"
		bare     = "backups: {enabled: false}"
	)
	nodes := "size: 1, " + sized + ", " + disk("5Gi")
	xtradb := func(more string) string { return resource(ofXtraDB, "db", "", "pxc: {"+nodes+"}"+more) }
	mysql := func(server, more string) string {
		return resource(ofMySQL, "db", "", "mysql: {"+nodes+server+"}"+more)
	}
	mongo := func(set, more string) string {
		return resource(ofMongoDB, "db", "", "replsets: [{name: rs0, "+nodes+set+"}]"+more)
	}
	postgres := func(more string) string { return resource(ofPercona, "db", "", "instances: ["+instance+"]"+more) }
	const (
		ofNode   = "PerconaXtraDBCluster db-pxc: 1 of 500m 1024Mi\ndatadir-db-pxc-0: 5Gi"
		ofServer = "PerconaServerMySQL db-mysql: 1 of 500m 1024Mi\ndatadir-db-mysql-0: 5Gi"
		ofMember = "PerconaServerMongoDB db-rs0: 1 of 500m 1024Mi\nmongod-data-db-rs0-0: 5Gi"
	)
	for name, c := range map[string]struct{ text, want string }{
		"an XtraDB cluster":              {xtradb(""), ofNode},
		"one with all that runs beside":  {xtradb(", " + logs + ", " + monitor), "PerconaXtraDBCluster db-pxc: 1 of 800m 1792Mi\ndatadir-db-pxc-0: 5Gi"},
		"one behind HAProxy":             {xtradb(", haproxy: {enabled: true, size: 2, " + small + ", sidecarResources: {requests: {cpu: 50m}}, exposePrimary: {type: LoadBalancer}, exposeReplicas: " + out + "}"), "PerconaXtraDBCluster db-haproxy: 2 of 150m 256Mi\n" + ofNode + "\nService db-haproxy\nService db-haproxy-replicas"},
		"one behind ProxySQL":            {xtradb(", proxysql: {enabled: true, size: 1, " + small + ", sidecarResources: {requests: {cpu: 50m}}, " + disk("2Gi") + ", expose: {type: LoadBalancer}}"), "PerconaXtraDBCluster db-proxysql: 1 of 200m 256Mi\n" + ofNode + "\nproxydata-db-proxysql-0: 2Gi\nService db-proxysql"},
		"ProxySQL with its scheduler":    {xtradb(", proxysql: {enabled: true, size: 1, " + small + ", sidecarResources: {requests: {cpu: 50m}}, scheduler: {enabled: true}}"), "PerconaXtraDBCluster db-proxysql: 1 of 150m 256Mi\n" + ofNode},
		"one that keeps its binary logs": {xtradb(", backup: {pitr: {enabled: true, " + small + "}}"), "PerconaXtraDBCluster db-pitr: 1 of 100m 256Mi\n" + ofNode},
		"a Service for each node":        {resource(ofXtraDB, "db", "", "pxc: {size: 2, expose: "+out+"}"), "PerconaXtraDBCluster db-pxc: 2 of 0m 0Mi\nService db-pxc-0\nService db-pxc-1"},
		"one on the disks of its nodes":  {resource(ofXtraDB, "db", "", "pxc: {size: 3, volumeSpec: {hostPath: {path: /data}}}"), "PerconaXtraDBCluster db-pxc: 3 of 0m 0Mi"},
		"one with a sidecar of its own":  {resource(ofXtraDB, "db", "", "pxc: {"+nodes+", sidecars: [{name: side, "+small+"}], sidecarPVCs: [{metadata: {name: more}, spec: {resources: {requests: {storage: 1Gi}}}}]}"), "PerconaXtraDBCluster db-pxc: 1 of 600m 1280Mi\ndatadir-db-pxc-0: 5Gi\nmore-db-pxc-0: 1Gi"},
		"one that is paused":             {xtradb(", pause: true"), "PerconaXtraDBCluster db-pxc: 0 of 500m 1024Mi\ndatadir-db-pxc-0: 5Gi"},

		"a MySQL":                            {mysql("", ""), ofServer},
		"a server with all that runs beside": {mysql("", ", backup: {enabled: true, "+small+"}, "+logs+", "+monitor), "PerconaServerMySQL db-mysql: 1 of 900m 2048Mi\ndatadir-db-mysql-0: 5Gi"},
		"one behind its proxies": {mysql(", exposePrimary: "+out, ", proxy: {haproxy: {enabled: true, size: 2, "+small+", sidecarResources: {mysql-monit: {requests: {cpu: 50m}}}, expose: {type: LoadBalancer}}, router: {enabled: true, size: 1, "+small+", expose: {type: LoadBalancer}}}"),
			"PerconaServerMySQL db-haproxy: 2 of 150m 256Mi\nPerconaServerMySQL db-mysql: 1 of 500m 1024Mi\nPerconaServerMySQL db-router: 1 of 100m 256Mi\ndatadir-db-mysql-0: 5Gi\nService db-haproxy\nService db-mysql-primary\nService db-router"},
		"one of asynchronous replication":   {mysql(", clusterType: async", ", orchestrator: {size: 3, "+small+"}, toolkit: {"+small+"}"), "PerconaServerMySQL db-mysql: 1 of 600m 1280Mi\nPerconaServerMySQL db-orc: 3 of 200m 512Mi\ndatadir-db-mysql-0: 5Gi"},
		"one that goes without the watcher": {mysql(", clusterType: async", ", unsafeFlags: {orchestrator: true}, orchestrator: {enabled: false, size: 3}"), ofServer},
		"a watcher that nothing needs":      {mysql(", clusterType: group-replication", ", orchestrator: {enabled: true, size: 3, "+small+"}"), ofServer},
		"one that keeps its binary log":     {mysql("", ", backup: {pitr: {enabled: true, binlogServer: {size: 1, "+small+"}}}"), "PerconaServerMySQL db-binlog-server: 1 of 100m 256Mi\n" + ofServer},

		"a MongoDB":                 {mongo("", ""), ofMember},
		"one with all beside it":    {mongo(", logStorage: {persistentVolumeClaim: {resources: {requests: {storage: 1Gi}}}}", ", backup: {enabled: true, "+small+"}, "+logs+", "+monitor), "PerconaServerMongoDB db-rs0: 1 of 900m 2048Mi\nmongod-data-db-rs0-0: 5Gi\nmongod-logs-db-rs0-0: 1Gi"},
		"one with a journal volume": {mongo(", journalStorage: {persistentVolumeClaim: {resources: {requests: {storage: 1Gi}}}}, logStorage: {persistentVolumeClaim: {resources: {requests: {storage: 1Gi}}}}", ""), "PerconaServerMongoDB db-rs0: 1 of 500m 1024Mi\nmongod-data-db-rs0-0: 5Gi\nmongod-journal-db-rs0-0: 1Gi"},
		"members that do not vote": {mongo(", arbiter: {enabled: true, size: 1, "+small+"}, nonvoting: {enabled: true, size: 1, "+small+"}, hidden: {enabled: true, size: 1, "+small+", "+disk("2Gi")+"}", ", backup: {enabled: true}, "+monitor),
			"PerconaServerMongoDB db-rs0: 1 of 600m 1280Mi\nPerconaServerMongoDB db-rs0-arbiter: 1 of 100m 256Mi\nPerconaServerMongoDB db-rs0-hidden: 1 of 200m 512Mi\nPerconaServerMongoDB db-rs0-nv: 1 of 200m 512Mi\nmongod-data-db-rs0-0: 5Gi\nmongod-data-db-rs0-nv-0: 5Gi\nmongod-data-db-rs0-hidden-0: 2Gi"},
		"one of shards": {mongo("", ", sharding: {enabled: true, configsvrReplSet: {size: 1, "+small+", "+disk("1Gi")+"}, mongos: {size: 2, "+small+", expose: {type: LoadBalancer}}}"),
			"PerconaServerMongoDB db-cfg: 1 of 100m 256Mi\nPerconaServerMongoDB db-mongos: 2 of 100m 256Mi\nPerconaServerMongoDB db-rs0: 1 of 500m 1024Mi\nmongod-data-db-rs0-0: 5Gi\nmongod-data-db-cfg-0: 1Gi\nService db-mongos"},
		"a Service for each router": {mongo("", ", sharding: {enabled: true, configsvrReplSet: {size: 1}, mongos: {size: 2, expose: {type: LoadBalancer, servicePerPod: true}}}"),
			"PerconaServerMongoDB db-cfg: 1 of 0m 0Mi\nPerconaServerMongoDB db-mongos: 2 of 0m 0Mi\nPerconaServerMongoDB db-rs0: 1 of 500m 1024Mi\nmongod-data-db-rs0-0: 5Gi\nService db-mongos-0\nService db-mongos-1"},
		"shards that are off":               {mongo("", ", sharding: {enabled: false, configsvrReplSet: {size: 3}, mongos: {size: 3}}"), ofMember},
		"a Service for each member":         {mongo(", expose: {enabled: true, exposeType: LoadBalancer}", ""), ofMember + "\nService db-rs0-0"},
		"an exposure that is off":           {mongo(", expose: {enabled: false, type: LoadBalancer}", ""), ofMember},
		"one that searches":                 {mongo("", ", search: {enabled: true}"), "named: PerconaServerMongoDB db"},
		"one that an autoscaler sizes":      {mongo("", ", vpa: {enabled: true}"), "named: PerconaServerMongoDB db"},
		"one whose operator picks the sets": {resource(ofMongoDB, "db", "", "sharding: {enabled: true}"), "named: PerconaServerMongoDB db"},

		"a PostgreSQL":                 {postgres(", " + bare), "PerconaPGCluster db-main: 1 of 500m 1024Mi\ndb-main-0-pgdata: 9Gi"},
		"one with its backups":         {postgres(", backups: {pgbackrest: {containers: {pgbackrest: {" + small + "}, pgbackrestConfig: {" + small + "}}, repoHost: {" + small + "}, repos: [" + repo + "]}}"), "PerconaPGCluster db-main: 1 of 700m 1536Mi\nPerconaPGCluster db-repo-host: 1 of 200m 512Mi\ndb-main-0-pgdata: 9Gi\ndb-repo1: 7Gi"},
		"one behind its pooler":        {postgres(", expose: {type: LoadBalancer}, exposeReplicas: {type: LoadBalancer}, proxy: {pgBouncer: {replicas: 2, " + small + ", expose: {type: LoadBalancer}}}, " + bare), "PerconaPGCluster db-main: 1 of 500m 1024Mi\nPerconaPGCluster db-pgbouncer: 2 of 100m 256Mi\ndb-main-0-pgdata: 9Gi\nService db-ha\nService db-pgbouncer\nService db-replicas"},
		"one with tablespaces":         {resource(ofPercona, "db", "", "instances: [{name: main, dataVolumeClaimSpec: {resources: {requests: {storage: 9Gi}}}, tablespaceVolumes: [{name: old, dataVolumeClaimSpec: {resources: {requests: {storage: 3Gi}}}}]}], "+bare), "PerconaPGCluster db-main: 1 of 0m 0Mi\ndb-main-0-pgdata: 9Gi\ndb-main-0-old-tablespace: 3Gi"},
		"one that is monitored":        {postgres(", " + monitor + ", " + bare), "PerconaPGCluster db-main: 1 of 600m 1280Mi\ndb-main-0-pgdata: 9Gi"},
		"one that collects its logs":   {postgres(", " + logs + ", " + bare), "PerconaPGCluster db-main: 1 of 700m 1536Mi\ndb-main-0-pgdata: 9Gi"},
		"one with a logical replica":   {postgres(", logicalReplicas: [{name: far, " + small + ", expose: {type: LoadBalancer}, dataVolumeClaimSpec: {resources: {requests: {storage: 4Gi}}}}], " + bare), "PerconaPGCluster db-lr-far: 1 of 100m 256Mi\nPerconaPGCluster db-main: 1 of 500m 1024Mi\ndb-main-0-pgdata: 9Gi\ndb-lr-far-pgdata: 4Gi\nService db-lr-far"},
		"one that the operator leaves": {postgres(", unmanaged: true, " + bare), "named: PerconaPGCluster db"},
		"one of too many instances":    {resource(ofPercona, "db", "", "instances: [{name: main, replicas: 5001}]"), "named: PerconaPGCluster db"},
		"a claim for the sidecar":      {resource(ofPercona, "db", "", "instances: [{name: main, replicas: 2, dataVolumeClaimSpec: {resources: {requests: {storage: 9Gi}}}, sidecarPVCs: [{name: more, spec: {resources: {requests: {storage: 1Gi}}}}]}], "+bare), "PerconaPGCluster db-main: 2 of 0m 0Mi\ndb-main-0-pgdata: 9Gi\ndb-main-1-pgdata: 9Gi\nmore: 1Gi"},
	} {
		makes(t, name, c.text, c.want)
	}
}

// TestTheClaimsOfASetStayAsItsOperatorSays takes nodes, volumes and whole
// resources away, and pauses some.
func TestTheClaimsOfASetStayAsItsOperatorSays(t *testing.T) {
	prometheus := func(replicas, shards int, keeps string) string {
		return resource(ofPrometheus, "main", "", fmt.Sprintf("replicas: %d, shards: %d, storage: {volumeClaimTemplate: {spec: {resources: {requests: {storage: 10Gi}}}}}%s", replicas, shards, keeps))
	}
	queue := func(replicas int, more string) string {
		return resource(ofRabbit, "queue", "", fmt.Sprintf("replicas: %d%s", replicas, more))
	}
	logstash := func(count int) string {
		return resource(ofLogstash, "in", "", fmt.Sprintf("count: %d, volumeClaimTemplates: [{metadata: {name: logstash-data}, spec: {resources: {requests: {storage: 10Gi}}}}]", count))
	}
	finalizers := func(names string) string { return ", finalizers: [" + names + "]" }
	xtradb := func(metadata, size string, count int, paused bool) string {
		return resource(ofXtraDB, "db", metadata, fmt.Sprintf("pause: %t, pxc: {size: %d, %s}, proxysql: {enabled: true, size: 1, %s}", paused, count, disk(size), disk("1Gi")))
	}
	postgres := func(metadata string, replicas int, paused bool, repos ...string) string {
		text := ""
		for _, name := range repos {
			text += "{name: " + name + ", volume: {volumeClaimSpec: {resources: {requests: {storage: 7Gi}}}}}, "
		}
		return resource(ofPercona, "db", metadata, fmt.Sprintf("pause: %t, instances: [{name: main, replicas: %d, dataVolumeClaimSpec: {resources: {requests: {storage: 10Gi}}}}], backups: {pgbackrest: {repos: [%s]}}", paused, replicas, strings.TrimSuffix(text, ", ")))
	}
	replicated := func(paused bool) string {
		return strings.TrimSuffix(postgres("", 1, paused, "repo1"), "}\n") + ", logicalReplicas: [{name: far, dataVolumeClaimSpec: {resources: {requests: {storage: 4Gi}}}}]}\n"
	}
	withoutProxy := func(of string) string {
		return strings.Replace(of, "proxysql: {enabled: true", "proxysql: {enabled: false", 1)
	}
	const (
		deletes    = ", persistentVolumeClaimRetentionPolicy: {whenDeleted: Delete, whenScaled: Delete}"
		onDeletion = ", persistentVolumeClaimRetentionPolicy: {whenDeleted: Delete}"
	)
	for name, c := range map[string]struct {
		before, after string
		gib           int64
	}{
		"fewer pods of a Prometheus":           {prometheus(3, 1, ""), prometheus(1, 1, ""), 30},
		"fewer, with their claims":             {prometheus(3, 1, deletes), prometheus(1, 1, deletes), 10},
		"fewer shards":                         {prometheus(1, 3, ""), prometheus(1, 1, ""), 30},
		"no Prometheus":                        {prometheus(3, 1, ""), other, 30},
		"no Prometheus, with its claims":       {prometheus(3, 1, deletes), other, 0},
		"fewer shards, whose sets take theirs": {prometheus(1, 3, onDeletion), prometheus(1, 1, onDeletion), 10},
		"fewer pods, which keep theirs":        {prometheus(3, 1, onDeletion), prometheus(1, 1, onDeletion), 30},
		"fewer pods, by a rule that is new":    {prometheus(3, 1, ""), prometheus(1, 1, deletes), 10},
		"fewer nodes of a Logstash":            {logstash(3), logstash(1), 30},
		"no Logstash":                          {logstash(3), other, 30},
		"a queue that gives up its volume":     {queue(3, ""), queue(3, `, persistence: {storage: "0"}`), 30},
		"fewer nodes of a queue":               {queue(3, ""), queue(0, ""), 30},
		"no queue":                             {queue(3, ""), other, 0},
		"no queue, though it keeps its claims": {queue(3, ", override: {statefulSet: {spec: {persistentVolumeClaimRetentionPolicy: {whenDeleted: Retain}}}}"), other, 30},
		"fewer nodes of a database":            {xtradb("", "5Gi", 3, false), xtradb("", "5Gi", 1, false), 16},
		"no database":                          {xtradb("", "5Gi", 3, false), other, 16},
		"no database, with its claims":         {xtradb(finalizers("percona.com/delete-pxc-pvc"), "5Gi", 3, false), other, 1},
		"a proxy that is turned off":           {xtradb("", "5Gi", 3, false), withoutProxy(xtradb("", "5Gi", 3, false)), 16},
		"one that takes its claims with it":    {xtradb(finalizers("percona.com/delete-proxysql-pvc"), "5Gi", 3, false), withoutProxy(xtradb(finalizers("percona.com/delete-proxysql-pvc"), "5Gi", 3, false)), 15},
		"with those of the proxy too":          {xtradb(finalizers("delete-pxc-pvc, delete-proxysql-pvc"), "5Gi", 3, false), other, 0},
		"a database that is paused":            {xtradb("", "5Gi", 3, false), xtradb("", "5Gi", 3, true), 16},
		"one that wakes":                       {xtradb("", "5Gi", 3, true), xtradb("", "5Gi", 3, false), 16},
		"one that wakes with fewer nodes":      {xtradb("", "5Gi", 3, true), xtradb("", "5Gi", 1, false), 16},
		"one that wakes with more":             {xtradb("", "5Gi", 1, true), xtradb("", "5Gi", 3, false), 16},
		"a paused one that goes":               {xtradb("", "5Gi", 3, true), other, 16},
		"a paused one, with its claims":        {xtradb(finalizers("percona.com/delete-pxc-pvc"), "5Gi", 3, true), other, 1},
		"fewer instances of PostgreSQL":        {postgres("", 3, false, "repo1"), postgres("", 1, false, "repo1"), 37},
		"no PostgreSQL":                        {postgres("", 3, false, "repo1"), other, 37},
		"no PostgreSQL, with its claims":       {postgres(finalizers("percona.com/delete-pvc"), 3, false, "repo1"), other, 0},
		"a PostgreSQL that is paused":          {postgres("", 2, false, "repo1"), postgres("", 2, true, "repo1"), 27},
		"a logical replica that goes":          {replicated(false), postgres("", 1, false, "repo1"), 17},
		"one of a paused cluster":              {replicated(false), replicated(true), 21},
		"one whose cluster goes":               {replicated(false), other, 17},
		"backups that go elsewhere":            {postgres("", 1, false, "repo1", "repo2"), postgres("", 1, false, "repo1"), 17},
	} {
		leaves(t, name, c.before, c.after, c.gib)
	}
}

// TestAnOperatorSaysWhichChangesOfAVolumeItMakes reads the note on a volume
// that is there before the change.
func TestAnOperatorSaysWhichChangesOfAVolumeItMakes(t *testing.T) {
	mongo := func(scaling string) func(size, class string) string {
		return func(size, class string) string {
			return resource(ofMongoDB, "db", "", "storageScaling: {"+scaling+"}, replsets: [{name: rs0, size: 1, volumeSpec: {persistentVolumeClaim: {storageClassName: "+class+", resources: {requests: {storage: "+size+"}}}}}]")
		}
	}
	const (
		never  = "The operator does not change the claims that are there. The figure holds once each claim is resized or made again."
		larger = "The operator can make a volume larger. It cannot make one smaller or change its class, so the figure holds once each claim is made again."
		size   = "The operator does not change the class of a claim that is there. The figure holds once each claim is made again."
	)
	for name, c := range map[string]struct {
		of                         func(size, class string) string
		larger, smaller, reclassed string
	}{
		"a Prometheus": {func(size, class string) string {
			return resource(ofPrometheus, "main", "", "storage: {volumeClaimTemplate: {spec: {storageClassName: "+class+", resources: {requests: {storage: "+size+"}}}}}")
		}, never, never, never},
		"a Prometheus whose set takes its claims with it": {func(size, class string) string {
			return resource(ofPrometheus, "main", "", "persistentVolumeClaimRetentionPolicy: {whenDeleted: Delete}, storage: {volumeClaimTemplate: {spec: {storageClassName: "+class+", resources: {requests: {storage: "+size+"}}}}}")
		}, "", "", ""},
		"a Logstash": {func(size, class string) string {
			return resource(ofLogstash, "in", "", "count: 1, volumeClaimTemplates: [{metadata: {name: logstash-data}, spec: {storageClassName: "+class+", resources: {requests: {storage: "+size+"}}}}]")
		}, "", larger, larger},
		"a RabbitMQ": {func(size, class string) string {
			return resource(ofRabbit, "queue", "", "persistence: {storageClassName: "+class+", storage: "+size+"}")
		}, "", larger, larger},
		"a RabbitMQ whose override states the claim": {func(size, class string) string {
			return resource(ofRabbit, "queue", "", "override: {statefulSet: {spec: {volumeClaimTemplates: [{metadata: {name: persistence}, spec: {storageClassName: "+class+", resources: {requests: {storage: "+size+"}}}}]}}}")
		}, never, never, larger},
		"an Elasticsearch": {func(size, class string) string {
			return resource(ofElastic, "logs", "", "nodeSets: [{name: hot, count: 1, volumeClaimTemplates: [{metadata: {name: elasticsearch-data}, spec: {storageClassName: "+class+", resources: {requests: {storage: "+size+"}}}}]}]")
		}, "", larger, larger},
		"the journal of a MongoDB that shrinks": {func(size, class string) string {
			return resource(ofMongoDB, "db", "", "storageScaling: {enableVolumeScaling: true, enableVolumeShrink: true}, replsets: [{name: rs0, size: 1, journalStorage: {persistentVolumeClaim: {storageClassName: "+class+", resources: {requests: {storage: "+size+"}}}}}]")
		}, "", larger, larger},
		"a MongoDB that something else grows": {mongo("enableVolumeScaling: true, enableExternalAutoscaling: true"), never, never, never},
		"a MongoDB":                           {mongo(""), never, never, never},
		"a MongoDB that grows":                {mongo("enableVolumeScaling: true"), "", larger, larger},
		"one that shrinks too":                {mongo("enableVolumeScaling: true, enableVolumeShrink: true"), "", "", size},
		"one that would only shrink":          {mongo("enableVolumeShrink: true"), never, never, never},
	} {
		for changed, want := range map[string][2]string{"larger": {c.of("20Gi", "premium-rwo"), c.larger}, "smaller": {c.of("5Gi", "premium-rwo"), c.smaller}, "of another class": {c.of("10Gi", "standard-rwo"), c.reclassed}, "the same": {c.of("10Gi", "premium-rwo"), ""}} {
			all, got := billedOf(t, Cluster{Region: inGoogles}, c.of("10Gi", "premium-rwo"), want[0]), ""
			if len(all) != 1 {
				t.Fatalf("%s: %d volumes, want one", name, len(all))
			}
			for _, note := range all[0].Notes {
				got += note.Reason
			}
			if got != want[1] {
				t.Errorf("%s with a volume that is %s: %q, want %q", name, changed, got, want[1])
			}
		}
	}
}

// TestAVolumeThatTheOperatorLeftOutIsNotStatedLater reads the note on a Logstash
// and on an Elasticsearch whose data moves from the usual claim to one that it
// states.
func TestAVolumeThatTheOperatorLeftOutIsNotStatedLater(t *testing.T) {
	usual := resource(ofLogstash, "in", "", "count: 1")
	stated := resource(ofLogstash, "in", "", "count: 1, volumeClaimTemplates: [{metadata: {name: logstash-data}, spec: {resources: {requests: {storage: 10Gi}}}}]")
	search := resource(ofElastic, "logs", "", "nodeSets: [{name: hot, count: 1}]")
	larger := resource(ofElastic, "logs", "", "nodeSets: [{name: hot, count: 1, volumeClaimTemplates: [{metadata: {name: elasticsearch-data}, spec: {resources: {requests: {storage: 10Gi}}}}]}]")
	for name, sides := range map[string][2]string{"stated": {usual, stated}, "left out": {stated, usual}, "stated for a search cluster": {search, larger}} {
		if all := billedOf(t, Cluster{Region: inGoogles}, sides[0], sides[1]); len(all) != 1 || len(all[0].Notes) != 1 || !strings.Contains(all[0].Notes[0].Reason, "does not change the claims") {
			t.Errorf("a volume that is %s: %+v, want a note that the operator does not change it", name, all)
		}
	}
	// The size alone is a change that Elastic's operator makes.
	sized := resource(ofElastic, "logs", "", "nodeSets: [{name: hot, count: 1, resources: {storage: 10Gi}}]")
	if all := billedOf(t, Cluster{Region: inGoogles}, search, sized); len(all) != 1 || len(all[0].Notes) != 0 {
		t.Errorf("a size with no claim: %+v, want no note", all)
	}
}

// TestAResourceLeftAloneIsNamed has each operator told to do nothing, so that a
// larger size changes nothing in the cluster.
func TestAResourceLeftAloneIsNamed(t *testing.T) {
	for name, c := range map[string]struct{ of, metadata, before, after string }{
		"a database":     {ofPostgres, `annotations: {cnpg.io/reconciliationLoop: disabled}`, "storage: {size: 1Gi}", "storage: {size: 9Gi}"},
		"connectors":     {"kafka.strimzi.io/v1 KafkaConnect", `annotations: {strimzi.io/pause-reconciliation: "true"}`, "replicas: 1", "replicas: 9"},
		"a search":       {ofElastic, `annotations: {eck.k8s.elastic.co/managed: "false"}`, "nodeSets: [{name: a, count: 1}]", "nodeSets: [{name: a, count: 9}]"},
		"a paused one":   {ofLogstash, `annotations: {eck.k8s.elastic.co/pause-orchestration: "true"}`, "count: 1", "count: 9"},
		"a queue":        {ofRabbit, `labels: {rabbitmq.com/pauseReconciliation: "true"}`, "replicas: 1", "replicas: 9"},
		"a Prometheus":   {ofPrometheus, "labels: {team: a}", "paused: true, replicas: 1", "paused: true, replicas: 9"},
		"one of Percona": {ofPercona, "labels: {team: a}", "unmanaged: true, instances: [{name: a}]", "unmanaged: true, instances: [{name: a}, {name: b}]"},
	} {
		d := Compare("", read(t, resource(c.of, "it", ", "+c.metadata, c.before)), read(t, resource(c.of, "it", ", "+c.metadata, c.after)))
		if len(d.Custom) != 1 || len(d.Workloads) != 0 || d.Volumes.After != 0 {
			t.Errorf("%s: %+v, want it named and not counted", name, d)
		}
	}
	pool := resource(ofPool, "own", ofQueue, "replicas: 2, roles: [broker], storage: {type: ephemeral}, "+sized)
	makes(t, "a pool of a Kafka that rests", resource(ofKafka, "queue", `, annotations: {strimzi.io/pause-reconciliation: "true"}`, "kafka: {}, entityOperator: {topicOperator: {"+sized+"}}")+pool, "named: KafkaNodePool own\nnamed: Kafka queue")
}
