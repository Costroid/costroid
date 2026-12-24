package manifests

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// perconaPods are equal pods that a resource of Percona states, each with a
// volume of its own where it states one.
type perconaPods struct {
	Enabled      bool              `yaml:"enabled"`
	Size         *count            `yaml:"size"`
	Annotations  map[string]string `yaml:"annotations"`
	Resources    resources         `yaml:"resources"`
	Sidecars     []container       `yaml:"sidecars"`
	Volumes      []podVolume       `yaml:"sidecarVolumes"`
	Claims       []perconaClaim    `yaml:"sidecarPVCs"`
	NodeSelector map[string]string `yaml:"nodeSelector"`
	Affinity     yaml.Node         `yaml:"affinity"`
	Tolerations  []toleration      `yaml:"tolerations"`
	Volume       perconaVolume     `yaml:"volumeSpec"`
}

// perconaVolume is a volume, which without a claim goes with its pod.
type perconaVolume struct {
	Claim *claimSpec `yaml:"persistentVolumeClaim"`
	Empty *yaml.Node `yaml:"emptyDir"`
	Host  *yaml.Node `yaml:"hostPath"`
}

func (v perconaVolume) unstated() bool { return v.Claim == nil && v.Empty == nil && v.Host == nil }

// perconaClaim is a claim that a sidecar has. The operators do not name it alike.
type perconaClaim struct {
	Name          string `yaml:"name"`
	claimTemplate `yaml:",inline"`
}

// perconaPart is a program that runs beside the main one of several pods.
type perconaPart struct {
	Enabled   bool      `yaml:"enabled"`
	Resources resources `yaml:"resources"`
}

// beside is the container of the part so many times, none where it is off.
func (p perconaPart) beside(times int) []container {
	if !p.Enabled {
		return nil
	}
	return slices.Repeat([]container{{Resources: p.Resources}}, times)
}

// perconaScaling says whether the operator resizes the volume of its database.
type perconaScaling struct {
	Older bool `yaml:"enableVolumeExpansion"`
	Now   *struct {
		Grows   bool `yaml:"enableVolumeScaling"`
		Shrinks bool `yaml:"enableVolumeShrink"`
		// Outside leaves the sizes to a program outside the operator, and Fills
		// has the operator make a volume larger as it fills.
		Outside bool        `yaml:"enableExternalAutoscaling"`
		Fills   perconaPart `yaml:"autoscaling"`
	} `yaml:"storageScaling"`
}

func (s perconaScaling) resizes() resizing {
	grows, shrinks := s.Older, false
	if s.Now != nil {
		grows, shrinks = s.Now.Grows && !s.Now.Outside, s.Now.Shrinks
	}
	switch {
	case !grows:
		return neverResized
	case shrinks:
		return anySize
	}
	return onlyGrows
}

// perconaExpose is a Service, or one for each pod, that a resource of Percona
// states.
type perconaExpose struct {
	Enabled     bool              `yaml:"enabled"`
	Type        string            `yaml:"type"`
	Older       string            `yaml:"exposeType"`
	Class       string            `yaml:"loadBalancerClass"`
	Address     string            `yaml:"loadBalancerIP"`
	Annotations map[string]string `yaml:"annotations"`
	OlderNotes  map[string]string `yaml:"serviceAnnotations"`
	EachPod     bool              `yaml:"servicePerPod"`
}

// percona is what an operator of Percona makes of one resource.
type percona struct {
	operated
	paused bool
	// drops says that the claims go with the resource, which a finalizer asks
	// for.
	drops bool
	// fills says that the operator makes the volumes that it resizes larger as
	// they fill.
	fills bool
	// uncounted says that the resource states more pods than are counted.
	uncounted bool
}

// newPercona starts what the operator makes of a resource. The finalizer is the
// one that deletes the claims.
func newPercona(o object, paused bool, finalizer string, scaling perconaScaling) *percona {
	return &percona{operated: operated{services: map[string]service{}}, paused: paused, fills: scaling.Now != nil && scaling.Now.Fills.Enabled, drops: slices.ContainsFunc(o.Metadata.Finalizers, func(f string) bool {
		return strings.TrimPrefix(f, "percona.com/") == finalizer
	})}
}

// adds adds the pods of a set, which run the containers of the operator beside
// the sidecars of the resource.
func (m *percona) adds(set string, p perconaPods, claims []claimMade, runs ...container) {
	of := podTemplate{Spec: podSpec{Containers: slices.Concat(runs, p.Sidecars), Volumes: p.Volumes, NodeSelector: p.NodeSelector, Affinity: p.Affinity, Tolerations: p.Tolerations}}
	of.Metadata.Annotations = p.Annotations
	pods := podsMade{name: set, count: p.Size.or(0), spec: of.pod(), claims: claims}
	for _, each := range p.Claims {
		pods.claims = append(pods.claims, m.claim(cmp.Or(each.Name, each.Metadata.Name), set, &each.Spec, neverResized)...)
	}
	m.stands(pods)
}

// claim is the one that each pod of a set has under the name, none where the
// resource states none.
func (m *percona) claim(name, set string, spec *claimSpec, resizes resizing) []claimMade {
	if spec == nil {
		return nil
	}
	return []claimMade{{names: claimNames{before: joined(name, set) + "-"}, spec: *spec, dropped: m.drops, resizes: resizes, fills: m.fills && resizes != neverResized}}
}

// data is the claim of a database for its data. Its operator neither takes it
// from pods that are there nor gives it to them.
func (m *percona) data(name, set string, spec *claimSpec, resizes resizing) []claimMade {
	made := m.claim(name, set, spec, resizes)
	for n := range made {
		made[n].part, made[n].fixed = made[n].names.before, true
	}
	return made
}

// stands adds pods, or the claims alone that those of a paused resource leave.
func (m *percona) stands(pods podsMade) {
	if pods.count > MaxBilled {
		m.uncounted = true
		return
	}
	if m.paused {
		pods = m.rests(pods)
	}
	m.pods = append(m.pods, pods)
}

// faces adds the Service of the name where it is a load balancer.
func (m *percona) faces(name string, e perconaExpose) {
	if cmp.Or(e.Type, e.Older) == "LoadBalancer" {
		m.services[name] = serviceSpec{Class: e.Class, Address: e.Address}.made(overlaid(e.OlderNotes, e.Annotations), false)
	}
}

// facesEach adds one for each pod of a set.
func (m *percona) facesEach(set string, pods *count, e perconaExpose) {
	for n := range min(pods.or(0), MaxBilled) {
		if e.Enabled {
			m.faces(fmt.Sprintf("%s-%d", set, n), e)
		}
	}
}

func (m *percona) made() (operated, error) {
	if m.uncounted {
		return operated{}, errNotCounted
	}
	return m.operated, nil
}

// perconaXtraDB reads a PerconaXtraDBCluster: the nodes of the cluster, and
// HAProxy or ProxySQL before them.
func perconaXtraDB(o object, _ []object) (operated, error) {
	type proxy struct {
		perconaPods `yaml:",inline"`
		Beside      resources     `yaml:"sidecarResources"`
		Expose      perconaExpose `yaml:"expose"`
		Primary     perconaExpose `yaml:"exposePrimary"`
		Replicas    perconaExpose `yaml:"exposeReplicas"`
		Scheduler   perconaPart   `yaml:"scheduler"`
	}
	spec, err := decoded[struct {
		Paused         bool        `yaml:"pause"`
		Nodes          proxy       `yaml:"pxc"`
		HAProxy        proxy       `yaml:"haproxy"`
		ProxySQL       proxy       `yaml:"proxysql"`
		Logs           perconaPart `yaml:"logcollector"`
		Monitor        perconaPart `yaml:"pmm"`
		perconaScaling `yaml:",inline"`
		Backup         struct {
			Binlogs perconaPart `yaml:"pitr"`
		} `yaml:"backup"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	name, m := o.Metadata.Name, newPercona(o, spec.Paused, "delete-pxc-pvc", spec.perconaScaling)
	monitor := spec.Monitor.beside(1)
	m.adds(name+"-pxc", spec.Nodes.perconaPods, m.data("datadir", name+"-pxc", spec.Nodes.Volume.Claim, spec.resizes()), slices.Concat([]container{{Resources: spec.Nodes.Resources}}, spec.Logs.beside(2), monitor)...)
	m.facesEach(name+"-pxc", spec.Nodes.Size, spec.Nodes.Expose)
	if p := spec.HAProxy; p.Enabled {
		m.adds(name+"-haproxy", p.perconaPods, m.claim("haproxydata", name+"-haproxy", p.Volume.Claim, neverResized), slices.Concat([]container{{Resources: p.Resources}, {Resources: p.Beside}}, monitor)...)
		m.faces(name+"-haproxy", p.Primary)
		if p.Replicas.Enabled {
			m.faces(name+"-haproxy-replicas", p.Replicas)
		}
	}
	if p := spec.ProxySQL; p.Enabled {
		watch := []container{{Resources: p.Beside}, {Resources: p.Beside}}
		if p.Scheduler.Enabled {
			watch = watch[:1]
		}
		m.drops = newPercona(o, false, "delete-proxysql-pvc", spec.perconaScaling).drops
		claims := m.claim("proxydata", name+"-proxysql", p.Volume.Claim, neverResized)
		for n := range claims {
			claims[n].ended = m.drops
		}
		m.adds(name+"-proxysql", p.perconaPods, claims, slices.Concat([]container{{Resources: p.Resources}}, watch, monitor)...)
		m.faces(name+"-proxysql", p.Expose)
	}
	if binlogs := spec.Backup.Binlogs; binlogs.Enabled {
		m.stands(podsMade{name: name + "-pitr", count: 1, spec: podSpec{Containers: binlogs.beside(1)}})
	}
	return m.made()
}

// perconaMySQL reads a PerconaServerMySQL: the servers, HAProxy or the router
// before them, and Orchestrator, which a cluster of asynchronous replication
// has.
func perconaMySQL(o object, _ []object) (operated, error) {
	type part struct {
		perconaPods `yaml:",inline"`
		Expose      perconaExpose        `yaml:"expose"`
		Primary     perconaExpose        `yaml:"exposePrimary"`
		Type        string               `yaml:"clusterType"`
		Beside      map[string]resources `yaml:"sidecarResources"`
	}
	spec, err := decoded[struct {
		Paused bool `yaml:"pause"`
		Unsafe struct {
			Orchestrator bool `yaml:"orchestrator"`
		} `yaml:"unsafeFlags"`
		Servers      part `yaml:"mysql"`
		Orchestrator part `yaml:"orchestrator"`
		Proxy        struct {
			HAProxy part `yaml:"haproxy"`
			Router  part `yaml:"router"`
		} `yaml:"proxy"`
		Logs           perconaPart  `yaml:"logcollector"`
		Monitor        perconaPart  `yaml:"pmm"`
		Toolkit        *perconaPart `yaml:"toolkit"`
		perconaScaling `yaml:",inline"`
		Backup         struct {
			perconaPart `yaml:",inline"`
			Binlogs     struct {
				Enabled bool         `yaml:"enabled"`
				Server  *perconaPods `yaml:"binlogServer"`
			} `yaml:"pitr"`
		} `yaml:"backup"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	name, m := o.Metadata.Name, newPercona(o, spec.Paused, "delete-mysql-pvc", spec.perconaScaling)
	monitor, main := spec.Monitor.beside(1), func(p part) []container { return []container{{Resources: p.Resources}} }
	orchestrated := spec.Servers.Type == "async" && (spec.Orchestrator.Enabled || !spec.Unsafe.Orchestrator)
	var heartbeat []container
	if orchestrated {
		// The operator runs it whether the resource states a toolkit or not.
		heartbeat = []container{{}}
		if spec.Toolkit != nil {
			heartbeat[0].Resources = spec.Toolkit.Resources
		}
	}
	m.adds(name+"-mysql", spec.Servers.perconaPods, m.data("datadir", name+"-mysql", spec.Servers.Volume.Claim, spec.resizes()), slices.Concat(main(spec.Servers), spec.Backup.beside(1), heartbeat, monitor, spec.Logs.beside(2))...)
	m.facesEach(name+"-mysql", spec.Servers.Size, spec.Servers.Expose)
	if spec.Servers.Primary.Enabled {
		m.faces(name+"-mysql-primary", spec.Servers.Primary)
	}
	if p := spec.Proxy.HAProxy; p.Enabled {
		m.adds(name+"-haproxy", p.perconaPods, nil, slices.Concat(main(p), []container{{Resources: p.Beside["mysql-monit"]}}, monitor)...)
		m.faces(name+"-haproxy", p.Expose)
	}
	if p := spec.Proxy.Router; p.Enabled {
		m.adds(name+"-router", p.perconaPods, nil, main(p)...)
		m.faces(name+"-router", p.Expose)
	}
	if p := spec.Orchestrator; orchestrated {
		m.adds(name+"-orc", p.perconaPods, nil, slices.Repeat(main(p), 2)...)
		p.Expose.Enabled = true
		m.facesEach(name+"-orc", p.Size, p.Expose)
	}
	if server := spec.Backup.Binlogs.Server; server != nil && spec.Backup.Binlogs.Enabled {
		server.Size = new(count(1))
		m.adds(name+"-binlog-server", *server, nil, container{Resources: server.Resources})
	}
	return m.made()
}

// perconaMongoDB reads a PerconaServerMongoDB: the members of each replica set,
// and the routers and the config servers of one with shards. The search pods
// and a Vertical Pod Autoscaler of the operator's own set sizes that the
// resource does not show, so such a one is not counted.
func perconaMongoDB(o object, _ []object) (operated, error) {
	type members struct {
		perconaPods `yaml:",inline"`
		Journal     perconaVolume `yaml:"journalStorage"`
		Logs        perconaVolume `yaml:"logStorage"`
	}
	type replicaSet struct {
		members   `yaml:",inline"`
		Name      string        `yaml:"name"`
		Expose    perconaExpose `yaml:"expose"`
		Arbiter   perconaPods   `yaml:"arbiter"`
		NonVoting members       `yaml:"nonvoting"`
		Hidden    members       `yaml:"hidden"`
	}
	spec, err := decoded[struct {
		Paused   bool         `yaml:"pause"`
		Sets     []replicaSet `yaml:"replsets"`
		Sharding struct {
			Enabled bool       `yaml:"enabled"`
			Config  replicaSet `yaml:"configsvrReplSet"`
			Routers struct {
				perconaPods `yaml:",inline"`
				Expose      perconaExpose `yaml:"expose"`
				Logs        perconaVolume `yaml:"logs"`
			} `yaml:"mongos"`
		} `yaml:"sharding"`
		Logs           perconaPart `yaml:"logcollector"`
		Monitor        perconaPart `yaml:"pmm"`
		Backup         perconaPart `yaml:"backup"`
		Search         perconaPart `yaml:"search"`
		Autoscaler     perconaPart `yaml:"vpa"`
		perconaScaling `yaml:",inline"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	if spec.Search.Enabled || spec.Autoscaler.Enabled || len(spec.Sets) == 0 {
		return operated{}, errNotCounted
	}
	name, m := o.Metadata.Name, newPercona(o, spec.Paused, "delete-psmdb-pvc", spec.perconaScaling)
	logs, monitor, resizes := spec.Logs.beside(2), spec.Monitor.beside(1), spec.resizes()
	beside := resizes
	if beside == anySize {
		// It makes only the volume of the data smaller.
		beside = onlyGrows
	}
	each := func(set string, p members, expose perconaExpose) {
		claims := slices.Concat(m.data("mongod-data", set, p.Volume.Claim, resizes), m.claim("mongod-journal", set, p.Journal.Claim, beside))
		if spec.Logs.Enabled {
			claims = append(claims, m.claim("mongod-logs", set, p.Logs.Claim, beside)...)
		}
		m.adds(set, p.perconaPods, claims, slices.Concat([]container{{Resources: p.Resources}}, spec.Backup.beside(1), monitor, logs)...)
		m.facesEach(set, p.Size, expose)
	}
	sets := spec.Sets
	if spec.Sharding.Enabled {
		spec.Sharding.Config.Name, spec.Sharding.Config.Arbiter.Enabled = "cfg", false
		sets = append(slices.Clone(sets), spec.Sharding.Config)
	}
	for n, rs := range sets {
		set := joined(name, cmp.Or(rs.Name, fmt.Sprintf("rs%d", n)))
		each(set, rs.members, rs.Expose)
		for _, more := range []struct {
			name string
			members
		}{{"nv", rs.NonVoting}, {"hidden", rs.Hidden}} {
			if !more.Enabled {
				continue
			}
			if more.Volume.unstated() {
				more.Volume = rs.Volume
			}
			each(joined(set, more.name), more.members, rs.Expose)
		}
		if rs.Arbiter.Enabled {
			m.adds(set+"-arbiter", rs.Arbiter, nil, container{Resources: rs.Arbiter.Resources})
			m.facesEach(set+"-arbiter", rs.Arbiter.Size, rs.Expose)
		}
	}
	if routers := spec.Sharding.Routers; spec.Sharding.Enabled {
		m.adds(name+"-mongos", routers.perconaPods, m.claim("mongos-logs", name+"-mongos", routers.Logs.Claim, resizes), slices.Concat([]container{{Resources: routers.Resources}}, monitor, logs)...)
		if routers.Expose.EachPod {
			routers.Expose.Enabled = true
			m.facesEach(name+"-mongos", routers.Size, routers.Expose)
		} else {
			m.faces(name+"-mongos", routers.Expose)
		}
	}
	return m.made()
}

// perconaPostgres reads a PerconaPGCluster: the instances of each set, the
// host of the backups with their volumes, PgBouncer and the logical replicas.
// The operator ends the names of the instances in letters of its own, for which
// numbers stand here, and does nothing for a cluster that is unmanaged.
func perconaPostgres(o object, _ []object) (operated, error) {
	type sidecars map[string]struct {
		Resources resources `yaml:"resources"`
	}
	type pods struct {
		perconaPods `yaml:",inline"`
		Name        string        `yaml:"name"`
		Replicas    *count        `yaml:"replicas"`
		Beside      sidecars      `yaml:"containers"`
		Data        claimSpec     `yaml:"dataVolumeClaimSpec"`
		WAL         *claimSpec    `yaml:"walVolumeClaimSpec"`
		Expose      perconaExpose `yaml:"expose"`
		Tablespaces []struct {
			Name string    `yaml:"name"`
			Data claimSpec `yaml:"dataVolumeClaimSpec"`
		} `yaml:"tablespaceVolumes"`
	}
	spec, err := decoded[struct {
		Paused   bool          `yaml:"pause"`
		Left     bool          `yaml:"unmanaged"`
		Primary  perconaExpose `yaml:"expose"`
		Replicas perconaExpose `yaml:"exposeReplicas"`
		Sets     []pods        `yaml:"instances"`
		Proxy    struct {
			Bouncer *pods `yaml:"pgBouncer"`
		} `yaml:"proxy"`
		Logical []pods      `yaml:"logicalReplicas"`
		Logs    perconaPart `yaml:"logcollector"`
		Monitor perconaPart `yaml:"pmm"`
		Backups struct {
			Enabled *bool `yaml:"enabled"`
			With    struct {
				Host   perconaPods `yaml:"repoHost"`
				Beside sidecars    `yaml:"containers"`
				Repos  []struct {
					Name   string `yaml:"name"`
					Volume *struct {
						Claim claimSpec `yaml:"volumeClaimSpec"`
					} `yaml:"volume"`
				} `yaml:"repos"`
			} `yaml:"pgbackrest"`
		} `yaml:"backups"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	if spec.Left {
		return operated{}, errNotCounted
	}
	name, m := o.Metadata.Name, newPercona(o, spec.Paused, "delete-pvc", perconaScaling{})
	beside, backups := slices.Concat(spec.Logs.beside(2), spec.Monitor.beside(1)), spec.Backups.With
	backed := spec.Backups.Enabled == nil || *spec.Backups.Enabled
	// Their claims are of the cluster and not of each pod.
	add := func(set string, replicas int64, p perconaPods, claims []claimMade, runs ...container) {
		for _, each := range p.Claims {
			m.claims = append(m.claims, claimMade{names: claimNames{before: each.Name, whole: true}, spec: each.Spec, dropped: m.drops})
		}
		p.Claims, p.Size = nil, new(count(replicas))
		m.adds(set, p, claims, runs...)
	}
	for _, p := range spec.Sets {
		set := joined(name, p.Name)
		runs := []container{{Resources: p.Resources}, {Resources: p.Beside["replicaCertCopy"].Resources}}
		if backed {
			runs = append(runs, container{Resources: backups.Beside["pgbackrest"].Resources}, container{Resources: backups.Beside["pgbackrestConfig"].Resources})
		}
		var claims []claimMade
		claim := func(suffix string, spec claimSpec) {
			claims = append(claims, claimMade{names: claimNames{before: set + "-", after: suffix}, spec: spec, dropped: m.drops})
		}
		claim("-pgdata", p.Data)
		if p.WAL != nil {
			claim("-pgwal", *p.WAL)
		}
		for _, each := range p.Tablespaces {
			claim("-"+each.Name+"-tablespace", each.Data)
		}
		add(set, p.Replicas.or(1), p.perconaPods, claims, append(runs, beside...)...)
	}
	m.faces(name+"-ha", spec.Primary)
	m.faces(name+"-replicas", spec.Replicas)
	if backed {
		add(name+"-repo-host", 1, backups.Host, nil, container{Resources: backups.Host.Resources}, container{Resources: backups.Beside["pgbackrestConfig"].Resources})
		for _, repo := range backups.Repos {
			if repo.Volume != nil {
				m.claims = append(m.claims, claimMade{names: claimNames{before: joined(name, repo.Name), whole: true}, spec: repo.Volume.Claim, dropped: m.drops, shrunk: true})
			}
		}
	}
	if p := spec.Proxy.Bouncer; p != nil {
		add(name+"-pgbouncer", p.Replicas.or(1), p.perconaPods, nil, container{Resources: p.Resources}, container{Resources: p.Beside["pgbouncerConfig"].Resources})
		m.faces(name+"-pgbouncer", p.Expose)
	}
	// They run on while the cluster is paused, and their claims go with them.
	m.paused = false
	for _, p := range spec.Logical {
		set := joined(name, "lr", p.Name)
		add(set, 1, p.perconaPods, []claimMade{{names: claimNames{before: set + "-pgdata", whole: true}, spec: p.Data, dropped: true, shrunk: true}}, container{Resources: p.Resources})
		m.faces(set, p.Expose)
	}
	return m.made()
}
