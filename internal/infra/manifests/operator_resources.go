package manifests

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/focusfile"
)

// operators read the resources that are counted, by apiVersion and kind. The
// fields and what stands where one is left out are those of the schemas that
// CloudNativePG 1.31, Strimzi 0.45 and 1.4, Elastic Cloud on Kubernetes 3.6, the
// Prometheus operator 0.96, the RabbitMQ cluster operator 2.23 and Percona's
// operators publish, which are 1.20 for XtraDB, 1.3 for MySQL, 1.24 for MongoDB
// and 2.9 and 3.1 for PostgreSQL.
var operators = map[string]func(object, []object) (operated, error){
	"postgresql.cnpg.io/v1 Cluster": postgres,
	"postgresql.cnpg.io/v1 Pooler":  pooler,

	"kafka.strimzi.io/v1 Kafka":                  kafka,
	"kafka.strimzi.io/v1 KafkaNodePool":          kafkaNodePool,
	"kafka.strimzi.io/v1 KafkaConnect":           kafkaClient,
	"kafka.strimzi.io/v1 KafkaMirrorMaker2":      kafkaClient,
	"kafka.strimzi.io/v1 KafkaBridge":            kafkaClient,
	"kafka.strimzi.io/v1beta2 Kafka":             kafka,
	"kafka.strimzi.io/v1beta2 KafkaNodePool":     kafkaNodePool,
	"kafka.strimzi.io/v1beta2 KafkaConnect":      kafkaClient,
	"kafka.strimzi.io/v1beta2 KafkaMirrorMaker2": kafkaClient,
	"kafka.strimzi.io/v1beta2 KafkaBridge":       kafkaClient,

	"monitoring.coreos.com/v1 Prometheus":            monitoring{container: "prometheus", set: "prometheus-", volume: "-db"}.reads,
	"monitoring.coreos.com/v1 Alertmanager":          monitoring{container: "alertmanager", set: "alertmanager-", volume: "-db", memory: alertingMemory}.reads,
	"monitoring.coreos.com/v1 ThanosRuler":           monitoring{container: "thanos-ruler", set: "thanos-ruler-", volume: "-data", memory: alertingMemory}.reads,
	"monitoring.coreos.com/v1alpha1 PrometheusAgent": monitoring{container: "prometheus", set: "prom-agent-", volume: "-db"}.reads,

	"rabbitmq.com/v1beta1 RabbitmqCluster": rabbit,

	"pxc.percona.com/v1 PerconaXtraDBCluster":   perconaXtraDB,
	"ps.percona.com/v1 PerconaServerMySQL":      perconaMySQL,
	"psmdb.percona.com/v1 PerconaServerMongoDB": perconaMongoDB,
	"pgv2.percona.com/v2 PerconaPGCluster":      perconaPostgres,

	"elasticsearch.k8s.elastic.co/v1 Elasticsearch":               elasticsearch,
	"kibana.k8s.elastic.co/v1 Kibana":                             kibana,
	"logstash.k8s.elastic.co/v1alpha1 Logstash":                   logstash,
	"autoscaling.k8s.elastic.co/v1alpha1 ElasticsearchAutoscaler": func(object, []object) (operated, error) { return operated{}, errNotCounted },
}

// podMakers are the resources of these operators that pods are made from, in
// every version. The comment names one that nothing here reads, for it can leave
// the size of its pods and its volumes to the operator.
var podMakers = map[string]bool{
	"postgresql.cnpg.io Cluster": true, "postgresql.cnpg.io Pooler": true,

	"kafka.strimzi.io Kafka": true, "kafka.strimzi.io KafkaNodePool": true, "kafka.strimzi.io KafkaConnect": true,
	"kafka.strimzi.io KafkaMirrorMaker": true, "kafka.strimzi.io KafkaMirrorMaker2": true, "kafka.strimzi.io KafkaBridge": true,

	"elasticsearch.k8s.elastic.co Elasticsearch": true, "kibana.k8s.elastic.co Kibana": true, "logstash.k8s.elastic.co Logstash": true,
	"beat.k8s.elastic.co Beat": true, "agent.k8s.elastic.co Agent": true, "apm.k8s.elastic.co ApmServer": true,
	"enterprisesearch.k8s.elastic.co EnterpriseSearch": true, "maps.k8s.elastic.co ElasticMapsServer": true,
	"packageregistry.k8s.elastic.co PackageRegistry": true, "autoops.k8s.elastic.co AutoOpsAgentPolicy": true,

	"monitoring.coreos.com Prometheus": true, "monitoring.coreos.com PrometheusAgent": true,
	"monitoring.coreos.com Alertmanager": true, "monitoring.coreos.com ThanosRuler": true,

	"rabbitmq.com RabbitmqCluster": true,

	// Flux makes the pods of these from a chart or a directory. infra flux prints
	// one where it could not read a part of it.
	"helm.toolkit.fluxcd.io HelmRelease": true, "kustomize.toolkit.fluxcd.io Kustomization": true, "fluxcd.controlplane.io ResourceSet": true,
	// infra helmfile prints one for the same reason.
	"helmfile.costroid.com HelmfileRelease": true,

	"pxc.percona.com PerconaXtraDBCluster": true, "ps.percona.com PerconaServerMySQL": true,
	"psmdb.percona.com PerconaServerMongoDB": true, "pgv2.percona.com PerconaPGCluster": true,
}

// postgresStorage is one volume of an instance.
type postgresStorage struct {
	Size     quantity  `yaml:"size"`
	Class    *string   `yaml:"storageClass"`
	Template claimSpec `yaml:"pvcTemplate"`
	// Resizes is read for the first volume and holds for all of them.
	Resizes *bool `yaml:"resizeInUseVolumes"`
}

func (s postgresStorage) claim() claimSpec {
	spec := s.Template
	if s.Class != nil {
		spec.Class = s.Class
	}
	if s.Size != "" {
		spec.Resources = resources{Requests: map[string]quantity{"storage": s.Size}}
	}
	return spec
}

// tablespaceName is how the claims of a tablespace are named after it.
func tablespaceName(name string) string {
	if rest, starts := strings.CutPrefix(name, "_"); starts {
		name = "1" + rest
	}
	return strings.ToLower(strings.NewReplacer("$", "-", "_", "-").Replace(name))
}

// postgres reads a Cluster of CloudNativePG: an instance is a pod with the
// cluster's resources and with a volume for each storage. The operator deletes
// the claims of an instance with it, and refuses to take the volume of the log or
// of a tablespace from one that runs. A cluster that hibernates has no pod and
// keeps its claims.
func postgres(o object, _ []object) (operated, error) {
	type tablespace struct {
		Name    string          `yaml:"name"`
		Storage postgresStorage `yaml:"storage"`
	}
	spec, err := decoded[struct {
		Instances   *count           `yaml:"instances"`
		Resources   resources        `yaml:"resources"`
		Storage     postgresStorage  `yaml:"storage"`
		WAL         *postgresStorage `yaml:"walStorage"`
		Tablespaces []tablespace     `yaml:"tablespaces"`
		Scratch     struct {
			Claim *struct {
				Spec claimSpec `yaml:"spec"`
			} `yaml:"volumeClaimTemplate"`
		} `yaml:"ephemeralVolumeSource"`
		Affinity struct {
			NodeSelector map[string]string `yaml:"nodeSelector"`
			Nodes        yaml.Node         `yaml:"nodeAffinity"`
			Tolerations  []toleration      `yaml:"tolerations"`
		} `yaml:"affinity"`
		Managed struct {
			Services struct {
				Additional []struct {
					Template serviceTemplate `yaml:"serviceTemplate"`
				} `yaml:"additional"`
			} `yaml:"services"`
		} `yaml:"managed"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	instances, name := spec.Instances.or(1), o.Metadata.Name
	hibernates := o.Metadata.Annotations["cnpg.io/hibernation"] == "on"
	if hibernates && instances > MaxBilled {
		return operated{}, errNotCounted
	}
	var made operated
	pods := podsMade{name: name, count: instances, spec: podSpec{
		Containers: []container{{Resources: spec.Resources}}, NodeSelector: spec.Affinity.NodeSelector, Affinity: spec.Affinity.Nodes, Tolerations: spec.Affinity.Tolerations,
	}}
	resizes := onlyGrows
	if spec.Storage.Resizes != nil && !*spec.Storage.Resizes {
		resizes = notInUse
	}
	claim := func(suffix string, spec claimSpec, podOwn bool) {
		made := claimMade{names: claimNames{before: name + "-", after: suffix, first: 1}, spec: spec, dropped: true, shrunk: true, podOwn: podOwn, resizes: resizes}
		if !podOwn {
			made.part = suffix
		}
		pods.claims = append(pods.claims, made)
	}
	claim("", spec.Storage.claim(), false)
	if spec.WAL != nil {
		claim("-wal", spec.WAL.claim(), false)
	}
	for _, each := range spec.Tablespaces {
		claim("-tbs-"+tablespaceName(each.Name), each.Storage.claim(), false)
	}
	if spec.Scratch.Claim != nil {
		// Its volume goes with the pod.
		claim("-scratch-data", spec.Scratch.Claim.Spec, true)
	}
	if hibernates {
		pods = made.rests(pods)
	}
	templates := map[string]serviceTemplate{}
	for _, each := range spec.Managed.Services.Additional {
		templates[each.Template.Metadata.Name] = each.Template
	}
	made.pods, made.services = []podsMade{pods}, balancers(templates)
	return made, nil
}

// pooler reads a Pooler of CloudNativePG, whose pods run PgBouncer.
func pooler(o object, _ []object) (operated, error) {
	spec, err := decoded[struct {
		Instances *count          `yaml:"instances"`
		Template  podTemplate     `yaml:"template"`
		Service   serviceTemplate `yaml:"serviceTemplate"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	name := o.Metadata.Name
	return operated{
		pods:     []podsMade{{name: name, count: spec.Instances.or(1), spec: spec.Template.pod().alike("pgbouncer", func(own resources) resources { return own })}},
		services: balancers(map[string]serviceTemplate{name: spec.Service}),
	}, nil
}

// kafkaStorage is a volume of a Kafka node, or a list of them.
type kafkaStorage struct {
	Type      string         `yaml:"type"`
	ID        *count         `yaml:"id"`
	Size      quantity       `yaml:"size"`
	Class     *string        `yaml:"class"`
	Deleted   bool           `yaml:"deleteClaim"`
	Overrides []yaml.Node    `yaml:"overrides"`
	Volumes   []kafkaStorage `yaml:"volumes"`
}

// claims are those of the nodes whose names begin with nodes. Strimzi keeps a
// claim when its node goes, unless the storage says otherwise. It ignores a
// change of a storage that gives a volume another type or class or makes one
// smaller, with all else that the change does to the storage.
func (s kafkaStorage) claims(nodes string) ([]claimMade, error) {
	volumes := []kafkaStorage{s}
	if s.Type == "jbod" {
		volumes = s.Volumes
	}
	// A volume with no claim can have been of the same type before.
	mixed := s.Type == "jbod" && slices.ContainsFunc(volumes, func(v kafkaStorage) bool { return v.Type == "ephemeral" })
	var made []claimMade
	for _, v := range volumes {
		id := ""
		if s.Type == "jbod" {
			id = strconv.FormatInt(v.ID.or(0), 10)
		}
		switch {
		case v.Type == "ephemeral":
		case v.Type != "persistent-claim", len(v.Overrides) > 0:
			return nil, errNotCounted
		default:
			made = append(made, claimMade{
				names: claimNames{before: joined("data", id, nodes) + "-"}, dropped: v.Deleted, shrunk: v.Deleted, part: joined(nodes, s.Type), fixed: !mixed, together: true,
				spec: claimSpec{Class: v.Class, Resources: resources{Requests: map[string]quantity{"storage": v.Size}}},
			})
		}
	}
	return made, nil
}

// kafkaTemplate is what a resource of Strimzi says of its pods beside their
// size, and of the Services that its listeners make.
type kafkaTemplate struct {
	Pod *struct {
		Affinity    yaml.Node    `yaml:"affinity"`
		Tolerations []toleration `yaml:"tolerations"`
	} `yaml:"pod"`
	Bootstrap *kafkaMetadata `yaml:"externalBootstrapService"`
	Broker    *kafkaMetadata `yaml:"perPodService"`
}

type kafkaMetadata struct {
	Metadata struct {
		Annotations map[string]string `yaml:"annotations"`
	} `yaml:"metadata"`
}

// with are the annotations of the template and those of the listener.
func (m *kafkaMetadata) with(own map[string]string) map[string]string {
	if m == nil {
		return own
	}
	return overlaid(m.Metadata.Annotations, own)
}

// or takes each part that a pool leaves out from its Kafka.
func (t kafkaTemplate) or(of kafkaTemplate) kafkaTemplate {
	return kafkaTemplate{Pod: cmp.Or(t.Pod, of.Pod), Bootstrap: of.Bootstrap, Broker: cmp.Or(t.Broker, of.Broker)}
}

// pod is a pod of the containers.
func (t kafkaTemplate) pod(containers ...container) podSpec {
	spec := podSpec{Containers: containers}
	if t.Pod != nil {
		spec.Affinity, spec.Tolerations = t.Pod.Affinity, t.Pod.Tolerations
	}
	return spec
}

// kafkaNodes are the nodes that a pool, or a Kafka with no pool, states.
type kafkaNodes struct {
	Replicas  *count        `yaml:"replicas"`
	Resources resources     `yaml:"resources"`
	Storage   kafkaStorage  `yaml:"storage"`
	Template  kafkaTemplate `yaml:"template"`
	Roles     []string      `yaml:"roles"`
}

// made are the pods of the nodes. set is the name before the number of each.
func (n kafkaNodes) made(name, set string) (podsMade, error) {
	if n.Replicas == nil {
		return podsMade{}, errNotCounted
	}
	claims, err := n.Storage.claims(set)
	return podsMade{name: name, count: int64(*n.Replicas), spec: n.Template.pod(container{Resources: n.Resources}), claims: claims}, err
}

const (
	kafkaCluster = "strimzi.io/cluster"
	kafkaPools   = "strimzi.io/node-pools"
	kafkaKRaft   = "strimzi.io/kraft"
	kafkaOlder   = "kafka.strimzi.io/v1beta2"
)

// kafkaSpec is a Kafka of Strimzi. Its brokers are in its pools, unless it is of
// a release that could do without.
type kafkaSpec struct {
	Kafka struct {
		kafkaNodes `yaml:",inline"`
		Listeners  []kafkaListener `yaml:"listeners"`
	} `yaml:"kafka"`
	ZooKeeper      *kafkaNodes `yaml:"zookeeper"`
	EntityOperator *struct {
		Topics   *kafkaPart    `yaml:"topicOperator"`
		Users    *kafkaPart    `yaml:"userOperator"`
		Template kafkaTemplate `yaml:"template"`
	} `yaml:"entityOperator"`
	CruiseControl *kafkaPart `yaml:"cruiseControl"`
	Exporter      *kafkaPart `yaml:"kafkaExporter"`
	Metrics       *kafkaPart `yaml:"extraMetrics"`
}

// kafkaOf reads a Kafka. Version v1 states neither the nodes nor their size, and
// a cluster drops those fields of it.
func kafkaOf(o object) (kafkaSpec, error) {
	spec, err := decoded[kafkaSpec](o)
	if o.APIVersion != kafkaOlder {
		spec.ZooKeeper, spec.Kafka.Replicas, spec.Kafka.Resources = nil, nil, resources{}
	}
	return spec, err
}

// kafkaPart is a program that Strimzi runs beside the brokers.
type kafkaPart struct {
	Resources resources     `yaml:"resources"`
	Template  kafkaTemplate `yaml:"template"`
}

// kafkaListener is a way to the brokers. One of type loadbalancer is a load
// balancer for all of them and one for each.
type kafkaListener struct {
	Name string `yaml:"name"`
	Type string `yaml:"type"`
	With struct {
		Class       string            `yaml:"class"`
		Families    string            `yaml:"ipFamilyPolicy"`
		Bootstraps  *bool             `yaml:"createBootstrapService"`
		Annotations map[string]string `yaml:"perBrokerAnnotationsTemplate"`
		Bootstrap   struct {
			Annotations map[string]string `yaml:"annotations"`
			Address     string            `yaml:"loadBalancerIP"`
		} `yaml:"bootstrap"`
		Brokers []struct {
			Broker      *count            `yaml:"broker"`
			Annotations map[string]string `yaml:"annotations"`
			Address     string            `yaml:"loadBalancerIP"`
		} `yaml:"brokers"`
	} `yaml:"configuration"`
}

// bootstrap is the load balancer of all brokers.
func (l kafkaListener) bootstrap(of kafkaTemplate) service {
	return l.service(of.Bootstrap.with(l.With.Bootstrap.Annotations), l.With.Bootstrap.Address)
}

func (l kafkaListener) service(annotations map[string]string, address string) service {
	return serviceSpec{Class: l.With.Class, Families: l.With.Families, Address: address}.made(annotations, false)
}

// ofBroker is the load balancer of one broker.
func (l kafkaListener) ofBroker(n int64, of kafkaTemplate) service {
	annotations, address := l.With.Annotations, ""
	for _, broker := range l.With.Brokers {
		if broker.Broker != nil && int64(*broker.Broker) == n {
			address = broker.Address
			if len(broker.Annotations) > 0 {
				annotations = broker.Annotations
			}
		}
	}
	return l.service(of.Broker.with(annotations), address)
}

// kafka reads what a Kafka of Strimzi makes beside the pods of its pools.
func kafka(o object, all []object) (operated, error) {
	spec, err := kafkaOf(o)
	if err != nil {
		return operated{}, err
	}
	// Its pools take this size, so a change of it has to read.
	if _, _, err := (podSpec{Containers: []container{{Resources: spec.Kafka.Resources}}}).asks(); err != nil {
		return operated{}, err
	}
	name, made := o.Metadata.Name, operated{services: map[string]service{}}
	// brokers are the sets of nodes that take traffic, by the name of the set.
	type set struct {
		count    int64
		template kafkaTemplate
	}
	brokers, pooled := map[string]set{}, false
	for _, other := range all {
		if other.Kind != "KafkaNodePool" || other.Metadata.Namespace != o.Metadata.Namespace || other.Metadata.Labels[kafkaCluster] != name {
			continue
		}
		pooled = true
		if pool, err := decoded[kafkaNodes](other); err == nil && slices.Contains(pool.Roles, "broker") {
			brokers[joined(name, other.Metadata.Name)] = set{pool.Replicas.or(0), pool.Template.or(spec.Kafka.Template)}
		}
	}
	// Strimzi from 0.48 on runs the pools whether the annotations are there or
	// not, and reads neither the nodes of the Kafka nor ZooKeeper.
	newer := pooled && o.Metadata.Annotations[kafkaPools] != "enabled"
	poolless := spec.Kafka.Replicas != nil && !pooled && o.Metadata.Annotations[kafkaPools] != "enabled"
	if poolless {
		pods, err := spec.Kafka.made(name+"-kafka", name+"-kafka")
		if err != nil {
			return operated{}, err
		}
		made.pods, brokers[pods.name] = append(made.pods, pods), set{pods.count, spec.Kafka.Template}
	}
	if spec.ZooKeeper != nil && !newer && o.Metadata.Annotations[kafkaKRaft] != "enabled" {
		pods, err := spec.ZooKeeper.made(name+"-zookeeper", name+"-zookeeper")
		if err != nil {
			return operated{}, err
		}
		made.pods = append(made.pods, pods)
	}
	outside := func(l kafkaListener) bool { return l.Type == "loadbalancer" }
	if !poolless && !pooled && (spec.Kafka.Resources.stated() || slices.ContainsFunc(spec.Kafka.Listeners, outside)) {
		return operated{}, errNotCounted // its nodes are in pools that the manifests leave out
	}
	part := func(suffix string, template kafkaTemplate, each ...*kafkaPart) {
		var runs []container
		for _, part := range each {
			if part != nil {
				runs = append(runs, container{Resources: part.Resources})
			}
		}
		if len(runs) > 0 {
			made.pods = append(made.pods, podsMade{name: name + suffix, count: 1, spec: template.pod(runs...)})
		}
	}
	if operator := spec.EntityOperator; operator != nil {
		part("-entity-operator", operator.Template, operator.Topics, operator.Users)
	}
	for suffix, each := range map[string]*kafkaPart{"-cruise-control": spec.CruiseControl, "-kafka-exporter": cmp.Or(spec.Exporter, spec.Metrics)} {
		if each != nil {
			part(suffix, each.Template, each)
		}
	}
	for _, listener := range spec.Kafka.Listeners {
		if !outside(listener) {
			continue
		}
		if listener.With.Bootstraps == nil || *listener.With.Bootstraps {
			made.services[joined(name, "kafka", listener.Name, "bootstrap")] = listener.bootstrap(spec.Kafka.Template)
		}
		for of, nodes := range brokers {
			if nodes.count > MaxBilled {
				return operated{}, errNotCounted
			}
			for n := range nodes.count {
				made.services[fmt.Sprintf("%s-%s-%d", of, listener.Name, n)] = listener.ofBroker(n, nodes.template)
			}
		}
	}
	return made, nil
}

// kafkaNodePool reads a pool of Kafka nodes. One of v1beta2 that states no size
// takes that of its Kafka, and is not counted where the manifests leave the Kafka
// out. In v1 a Kafka has no size to give, so the pods ask for nothing. What the
// pool leaves out of its template is as in that of the Kafka.
func kafkaNodePool(o object, all []object) (operated, error) {
	nodes, err := decoded[kafkaNodes](o)
	if err != nil {
		return operated{}, err
	}
	cluster := o.Metadata.Labels[kafkaCluster]
	var made operated
	its := focusfile.WorkloadName{Kind: "Kafka", Namespace: o.Metadata.Namespace, Name: cluster}
	n := slices.IndexFunc(all, func(other object) bool { return other.named() == its })
	inherits := !nodes.Resources.stated()
	switch {
	case n >= 0 && all[n].leftAlone():
		return operated{}, errNotCounted
	case n >= 0:
		of, err := kafkaOf(all[n])
		if err != nil && inherits {
			return operated{}, err
		}
		nodes.Template = nodes.Template.or(of.Kafka.Template)
		if inherits {
			nodes.Resources, made.under = of.Kafka.Resources, its
		}
	case inherits && o.APIVersion == kafkaOlder:
		return operated{}, errNotCounted
	}
	pods, err := nodes.made(o.Metadata.Name, joined(cluster, o.Metadata.Name))
	made.pods = []podsMade{pods}
	return made, err
}

// kafkaClient reads a KafkaConnect, a KafkaMirrorMaker2 or a KafkaBridge.
func kafkaClient(o object, _ []object) (operated, error) {
	nodes, err := decoded[kafkaNodes](o)
	if err != nil {
		return operated{}, err
	}
	if nodes.Replicas == nil {
		if o.APIVersion != kafkaOlder {
			return operated{}, errNotCounted
		}
		nodes.Replicas = new(count(3))
		if o.Kind == "KafkaBridge" {
			nodes.Replicas = new(count(1))
		}
	}
	nodes.Storage = kafkaStorage{Type: "ephemeral"}
	pods, err := nodes.made(o.Metadata.Name, o.Metadata.Name)
	return operated{pods: []podsMade{pods}}, err
}

// elasticSize is the short way to state the size of the operator's own
// container.
type elasticSize struct {
	Requests map[string]quantity `yaml:"requests"`
	Limits   map[string]quantity `yaml:"limits"`
	Storage  quantity            `yaml:"storage"`
}

// elasticUsual is what Elasticsearch and Kibana are given where nothing states a
// size.
var elasticUsual = map[string]quantity{memory: "2Gi"}

// over puts the size over what the pod template states, or the usual requests
// where neither states any.
func (s elasticSize) over(usual map[string]quantity) func(resources) resources {
	return func(own resources) resources {
		if own.Requests == nil && own.Limits == nil && len(s.Requests)+len(s.Limits) == 0 {
			return resources{Requests: usual}
		}
		return resources{Requests: overlaid(own.Requests, s.Requests), Limits: overlaid(own.Limits, s.Limits)}
	}
}

// has says whether one of the claims or one of the volumes has the name.
func (t podTemplate) has(name string, claims []claimTemplate) bool {
	return slices.ContainsFunc(t.Spec.Volumes, func(v podVolume) bool { return v.Name == name }) ||
		slices.ContainsFunc(claims, func(c claimTemplate) bool { return c.Metadata.Name == name })
}

// usualClaim is one of the size that an operator gives where nothing states one.
func usualClaim(name string, size quantity) claimTemplate {
	claim := claimTemplate{Spec: claimSpec{Resources: resources{Requests: map[string]quantity{"storage": size}}}}
	claim.Metadata.Name = name
	return claim
}

const (
	elasticVolume      = "elasticsearch-data"
	elasticVolumeSize  = "1Gi"
	elasticKeepsClaims = "DeleteOnScaledownOnly"
	elasticAutoscaling = "elasticsearch.alpha.elastic.co/autoscaling-spec"
)

// elasticsearch reads an Elasticsearch of Elastic's operator: a StatefulSet for
// each node set. The operator refuses every change of the claims of a set but a
// larger size. An autoscaler of its own sets the counts and the sizes, so such a
// one is not counted.
func elasticsearch(o object, all []object) (operated, error) {
	type nodeSet struct {
		Name      string          `yaml:"name"`
		Count     *count          `yaml:"count"`
		Resources elasticSize     `yaml:"resources"`
		Template  podTemplate     `yaml:"podTemplate"`
		Claims    []claimTemplate `yaml:"volumeClaimTemplates"`
	}
	type server struct {
		Service serviceTemplate `yaml:"service"`
	}
	spec, err := decoded[struct {
		NodeSets  []nodeSet `yaml:"nodeSets"`
		HTTP      server    `yaml:"http"`
		Transport server    `yaml:"transport"`
		Remote    server    `yaml:"remoteClusterServer"`
		Deletes   string    `yaml:"volumeClaimDeletePolicy"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	name := o.Metadata.Name
	_, scaled := o.Metadata.Annotations[elasticAutoscaling]
	for _, other := range all {
		if other.Kind == "ElasticsearchAutoscaler" && other.Metadata.Namespace == o.Metadata.Namespace {
			of, err := decoded[struct {
				Target reference `yaml:"elasticsearchRef"`
			}](other)
			scaled = scaled || err != nil || of.Target.Name == name
		}
	}
	if scaled {
		return operated{}, errNotCounted
	}
	made := operated{services: balancers(map[string]serviceTemplate{
		name + "-es-http": spec.HTTP.Service, name + "-es-transport": spec.Transport.Service, name + "-es-remote-cluster": spec.Remote.Service,
	})}
	for _, set := range spec.NodeSets {
		pods := podsMade{name: joined(name, "es", set.Name), count: set.Count.or(0), spec: set.Template.pod().alike("elasticsearch", set.Resources.over(elasticUsual))}
		resizes := onlyGrows
		if len(set.Claims) == 0 && !set.Template.has(elasticVolume, nil) {
			set.Claims, resizes = []claimTemplate{usualClaim(elasticVolume, elasticVolumeSize)}, unstated
		}
		for _, c := range set.Claims {
			if set.Resources.Storage != "" && (c.Metadata.Name == elasticVolume || len(set.Claims) == 1) {
				c.Spec.Resources = resources{Requests: map[string]quantity{"storage": set.Resources.Storage}}
			}
			names := claimNames{before: joined(c.Metadata.Name, pods.name) + "-"}
			pods.claims = append(pods.claims, claimMade{names: names, spec: c.Spec, dropped: spec.Deletes != elasticKeepsClaims, shrunk: true, resizes: resizes, part: names.before, fixed: true})
		}
		made.pods = append(made.pods, pods)
	}
	return made, nil
}

// kibana reads a Kibana of Elastic's operator. One whose background tasks have
// pods of their own is not counted.
func kibana(o object, _ []object) (operated, error) {
	spec, err := decoded[struct {
		Count     *count      `yaml:"count"`
		Resources elasticSize `yaml:"resources"`
		Template  podTemplate `yaml:"podTemplate"`
		HTTP      struct {
			Service serviceTemplate `yaml:"service"`
		} `yaml:"http"`
		Background *yaml.Node `yaml:"backgroundTasks"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	if spec.Background != nil {
		return operated{}, errNotCounted
	}
	name := o.Metadata.Name
	return operated{
		pods:     []podsMade{{name: name, count: spec.Count.or(0), spec: spec.Template.pod().alike("kibana", spec.Resources.over(elasticUsual))}},
		services: balancers(map[string]serviceTemplate{name + "-kb-http": spec.HTTP.Service}),
	}, nil
}

const (
	logstashVolume     = "logstash-data"
	logstashVolumeSize = "1536Mi"
)

// logstash reads a Logstash of Elastic's operator, which is one StatefulSet with
// a claim for its data beside those that the resource states. Kubernetes keeps
// the claims, and the operator refuses every change of them but a larger size.
func logstash(o object, _ []object) (operated, error) {
	spec, err := decoded[struct {
		Count     *count          `yaml:"count"`
		Resources elasticSize     `yaml:"resources"`
		Template  podTemplate     `yaml:"podTemplate"`
		Claims    []claimTemplate `yaml:"volumeClaimTemplates"`
		Services  []struct {
			Name    string          `yaml:"name"`
			Service serviceTemplate `yaml:"service"`
		} `yaml:"services"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	set, services := o.Metadata.Name+"-ls", map[string]serviceTemplate{}
	for _, each := range spec.Services {
		services[joined(set, each.Name)] = each.Service
	}
	usual := map[string]quantity{cpu: "1", memory: "2Gi"}
	pods := podsMade{name: o.Metadata.Name, count: spec.Count.or(0), spec: spec.Template.pod().alike("logstash", spec.Resources.over(usual))}
	claim := func(c claimTemplate, resizes resizing) {
		made := setClaims{}.claim(c.Metadata.Name, set, c.Spec)
		made.part, made.resizes, made.fixed = c.Metadata.Name, resizes, true
		pods.claims = append(pods.claims, made)
	}
	for _, c := range spec.Claims {
		claim(c, onlyGrows)
	}
	if !spec.Template.has(logstashVolume, spec.Claims) {
		claim(usualClaim(logstashVolume, logstashVolumeSize), unstated)
	}
	return operated{pods: []podsMade{pods}, services: balancers(services)}, nil
}
