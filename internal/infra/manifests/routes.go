package manifests

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// routes are the Ingresses and the Gateways of a set, with what the objects
// they name say of their load balancers.
type routes struct {
	ingresses map[focusfile.WorkloadName]ingress
	gateways  map[focusfile.WorkloadName]gateway
	// classes are those of either kind, by the kind and the name.
	classes map[focusfile.WorkloadName]routeClass
	// usual is the IngressClass of an Ingress that names none.
	usual string
	// settings are the objects of AWS's controllers that a class or a Gateway
	// refers to.
	settings map[focusfile.WorkloadName]balancerSettings
}

type ingress struct {
	class string
	tls   bool
	// kept says that nothing takes it away once its manifest is gone.
	kept        bool
	annotations map[string]string
}

type gateway struct {
	class     string
	listeners []listener
	addresses int
	// settings is the object that the Gateway takes them from, the zero one
	// where it names none.
	settings    focusfile.WorkloadName
	kept        bool
	annotations map[string]string
}

type listener struct {
	Port     count  `yaml:"port"`
	Protocol string `yaml:"protocol"`
}

type routeClass struct {
	controller string
	settings   focusfile.WorkloadName
}

// balancerSettings are what moves the price in an IngressClassParams or a
// LoadBalancerConfiguration.
type balancerSettings struct {
	Scheme    string `yaml:"scheme"`
	Addresses string `yaml:"ipAddressType"`
	Name      string `yaml:"loadBalancerName"`
	Merging   string `yaml:"mergingMode"`
	Group     struct {
		Name string `yaml:"name"`
	} `yaml:"group"`
	Capacity struct {
		// Units is nil where nothing states them. A class that states none of
		// them, as 0, takes away those of an annotation.
		Units *count `yaml:"capacityUnits"`
	} `yaml:"minimumLoadBalancerCapacity"`
}

// or is each setting, or that of other where it states none.
func (b balancerSettings) or(other balancerSettings) balancerSettings {
	b.Scheme, b.Addresses, b.Name = cmp.Or(b.Scheme, other.Scheme), cmp.Or(b.Addresses, other.Addresses), cmp.Or(b.Name, other.Name)
	b.Group.Name, b.Capacity.Units = cmp.Or(b.Group.Name, other.Group.Name), cmp.Or(b.Capacity.Units, other.Capacity.Units)
	return b
}

// refersTo is a reference to an object of a namespace, or of the whole cluster.
type refersTo struct {
	Kind      string `yaml:"kind"`
	Name      string `yaml:"name"`
	Namespace string `yaml:"namespace"`
}

// in is the object that one of a namespace refers to. Where the manifests of
// several clusters stand together, the name of the cluster is before the
// namespace, and the reference stays in it.
func (r refersTo) in(namespace string) focusfile.WorkloadName {
	if cluster, _, one := strings.Cut(namespace, ":"); one && r.Namespace != "" {
		r.Namespace = cluster + ":" + r.Namespace
	}
	return focusfile.WorkloadName{Kind: r.Kind, Namespace: cmp.Or(r.Namespace, namespace), Name: r.Name}
}

const (
	ingressClass  = "kubernetes.io/ingress.class"
	defaultRoutes = "ingressclass.kubernetes.io/is-default-class"
)

// takes keeps an object that has to do with an Ingress or a Gateway.
func (r *routes) takes(o object) error {
	of := o.named()
	switch group := o.group(); {
	case group == "networking.k8s.io" && o.Kind == "Ingress":
		var spec struct {
			Class string `yaml:"ingressClassName"`
			TLS   []any  `yaml:"tls"`
		}
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		r.ingresses[of] = ingress{class: spec.Class, tls: len(spec.TLS) > 0, kept: o.kept() || guarded(o.Metadata.Annotations["alb.ingress.kubernetes.io/load-balancer-attributes"]), annotations: o.Metadata.Annotations}
	case group == "gateway.networking.k8s.io" && o.Kind == "Gateway":
		var spec struct {
			Class          string     `yaml:"gatewayClassName"`
			Listeners      []listener `yaml:"listeners"`
			Addresses      []any      `yaml:"addresses"`
			Infrastructure struct {
				Settings refersTo `yaml:"parametersRef"`
			} `yaml:"infrastructure"`
		}
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		made := gateway{class: spec.Class, listeners: spec.Listeners, addresses: len(spec.Addresses), kept: o.kept(), annotations: o.Metadata.Annotations}
		if spec.Infrastructure.Settings.Name != "" {
			made.settings = spec.Infrastructure.Settings.in(of.Namespace)
		}
		r.gateways[of] = made
	case group == "networking.k8s.io" && o.Kind == "IngressClass", group == "gateway.networking.k8s.io" && o.Kind == "GatewayClass":
		var spec struct {
			Ingress    string   `yaml:"controller"`
			Gateway    string   `yaml:"controllerName"`
			Parameters refersTo `yaml:"parameters"`
			Reference  refersTo `yaml:"parametersRef"`
		}
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		of.Namespace = ""
		class := routeClass{controller: cmp.Or(spec.Ingress, spec.Gateway)}
		if refers := cmp.Or(spec.Parameters, spec.Reference); refers.Name != "" {
			class.settings = refers.in("")
		}
		r.classes[of] = class
		if o.Kind == "IngressClass" && o.Metadata.Annotations[defaultRoutes] == "true" {
			r.usual = of.Name
		}
	case o.Kind == "IngressClassParams" && (group == "elbv2.k8s.aws" || group == "eks.amazonaws.com"),
		o.Kind == "LoadBalancerConfiguration" && group == "gateway.k8s.aws":
		var settings balancerSettings
		if o.Spec.Decode(&settings) != nil {
			return errForm
		}
		if o.Kind == "IngressClassParams" {
			of.Namespace = ""
		}
		r.settings[of] = settings
	}
	return nil
}

// fronts are the Services and the routes that get a load balancer after the
// change from before, nil where there is none: those of the set, and those that
// stay in the cluster though their manifests are gone. A class whose manifest
// goes is still the one of what names it, and the cluster has written the
// default class into each Ingress that it was the default for.
func (s *Set) fronts(before *Set) (map[focusfile.WorkloadName]service, routes) {
	if before == nil {
		return s.billed.services, s.billed.routes
	}
	is, was := s.billed.routes, before.billed.routes
	return staying(s.billed.services, before.billed.services, func(s service) bool { return s.kept }), routes{
		ingresses: staying(is.ingresses, was.ingresses, func(i ingress) bool { return i.kept }),
		gateways:  staying(is.gateways, was.gateways, func(g gateway) bool { return g.kept }),
		classes:   staying(is.classes, was.classes, func(routeClass) bool { return true }),
		settings:  staying(is.settings, was.settings, func(balancerSettings) bool { return true }),
		usual:     cmp.Or(is.usual, was.usual),
	}
}

// staying are the objects of one side of a change, and those of the side before
// that it leaves out and that stay.
func staying[V any](is, was map[focusfile.WorkloadName]V, stays func(V) bool) map[focusfile.WorkloadName]V {
	all := map[focusfile.WorkloadName]V{}
	for of, one := range was {
		if stays(one) {
			all[of] = one
		}
	}
	maps.Copy(all, is)
	return all
}

// guarded says whether the attributes of a load balancer, as in a=b,c=d, protect
// it from deletion. AWS's controller then deletes neither it nor the object that
// asks for it.
func guarded(attributes string) bool {
	return slices.ContainsFunc(strings.Split(attributes, ","), func(attribute string) bool {
		name, value, _ := strings.Cut(attribute, "=")
		return strings.TrimSpace(name) == "deletion_protection.enabled" && truth(strings.TrimSpace(value), false)
	})
}

// fronted are the load balancers after the change from before. AWS keeps the
// capacity that one has reserved until something states another, or none as 0.
func (s *Set) fronted(c Cluster, in cloud, before *Set) []routed {
	services, routes := s.fronts(before)
	var all []routed
	for _, of := range sorted(services) {
		made := in.balancer(services[of], c.ByRequests)
		for n := range made.count {
			one := routed{of: of, reserved: made.reserved, Made: plan.Made{Type: made.kind, Values: made.values, Untold: made.untold, Assumed: made.assumed, Unread: made.unread, Notes: made.noting}}
			if made.count > 1 {
				one.rest = [...]string{" ipv4", " ipv6"}[n]
			}
			all = append(all, one)
		}
	}
	all = append(all, in.routes(&routes)...)
	if before != nil {
		stood := map[string]*count{}
		for _, one := range before.fronted(c, in, nil) {
			stood[one.same()] = one.reserved
		}
		for n, one := range all {
			if units := stood[one.same()]; one.reserved == nil && units != nil && *units > 0 {
				all[n].reserved = units
				all[n].Assumed = append(slices.Clone(one.Assumed), "it keeps the capacity that it had reserved, because the change takes the setting out and does not state it as 0")
			}
		}
	}
	for _, one := range all {
		if one.reserved != nil && *one.reserved > 0 {
			one.Values["minimum_load_balancer_capacity"] = []any{map[string]any{"capacity_units": json.Number(fmt.Sprint(*one.reserved))}}
		}
	}
	return all
}

// same tells a load balancer from another that replaces it.
func (r routed) same() string {
	return fmt.Sprint(r.of, r.rest, r.Values["load_balancer_type"], r.Values["internal"])
}

// annotated says whether an annotation starts so.
func annotated(annotations map[string]string, starts ...string) bool {
	for name := range annotations {
		if slices.ContainsFunc(starts, func(start string) bool { return strings.HasPrefix(name, start) }) {
			return true
		}
	}
	return false
}

// truth reads an annotation that is true or false as the controllers do.
func truth(text string, otherwise bool) bool {
	value, err := strconv.ParseBool(text)
	if err != nil {
		return otherwise
	}
	return value
}

// classOf is the class of an Ingress. Kubernetes gives one that names none the
// cluster's default.
func (r *routes) classOf(i ingress) string {
	return cmp.Or(i.annotations[ingressClass], i.class, r.usual)
}

// held is the object that settings are taken from. A manifest often leaves out
// the namespace that a reference to it states.
func (r *routes) held(of focusfile.WorkloadName) (balancerSettings, bool) {
	settings, here := r.settings[of]
	if !here {
		of.Namespace = ""
		settings, here = r.settings[of]
	}
	return settings, here
}

// routed is a load balancer that an Ingress or a Gateway gets.
type routed struct {
	of   focusfile.WorkloadName
	rest string
	plan.Made
	// unnamed says that no class in the manifests asks for it.
	unnamed bool
	// reserved are the capacity units it is asked to have, nil where nothing
	// states them.
	reserved *count
}

// balancers is how many load balancers stand after the change from before, nil
// where there is none, by a Service of that type or by a class that one of the
// clouds makes them for.
func (s *Set) balancers(before *Set) int64 {
	services, routes := s.fronts(before)
	named := map[string]bool{}
	for _, one := range routes.ofAWS() {
		if one.Type != "" {
			named[one.of.Kind+" "+one.of.Path()+one.rest] = true
		}
	}
	// The rules of one Ingress or Gateway on Google Cloud are one load balancer.
	for _, one := range routes.ofGoogle() {
		if !one.unnamed && one.Type != "" {
			named[one.of.Kind+" "+one.of.Path()] = true
		}
	}
	return int64(len(services) + len(named))
}

// undetermined is a Gateway whose class the manifests do not hold, or give to a
// controller that is not the cloud's. Each controller makes some load balancer.
func undetermined(of focusfile.WorkloadName, class string) routed {
	if !(focusfile.WorkloadName{Kind: "GatewayClass", Name: class}).IsObject() {
		return routed{of: of, unnamed: true, Made: plan.Made{Untold: "its class has a name no cluster takes"}}
	}
	return routed{of: of, unnamed: true, Made: plan.Made{Untold: "the manifests do not tell what load balancer a Gateway of the class " + class + " gets"}}
}

// albs gathers the Ingresses that share one Application Load Balancer.
type albs struct {
	settings balancerSettings
	// front is the scheme of the Network Load Balancer in front of it, empty
	// where there is none.
	front   string
	assumed string
	// told says that the class of one of them is the controller's for sure.
	told bool
}

// groupName is one that the AWS Load Balancer Controller takes for a group, of
// 63 characters at the most.
var groupName = regexp.MustCompile(`^([a-z0-9][-a-z0-9.]{0,61})?[a-z0-9]$`)

// anothers says whether a class has the name that a controller inside the cluster
// gives its own, alone or as a part, as in nginx-internal. An annotation of
// AWS's controller is then more likely left over than read.
func anothers(class string) bool {
	return slices.ContainsFunc(strings.Split(class, "-"), func(part string) bool {
		return slices.Contains([]string{"nginx", "traefik", "haproxy", "kong", "istio", "contour", "cilium"}, part)
	})
}

// ofAWS are the load balancers of the AWS Load Balancer Controller, and of the
// one in EKS Auto Mode.
func (r *routes) ofAWS() []routed {
	const (
		annotation = "alb.ingress.kubernetes.io/"
		auto       = "eks.amazonaws.com/alb"
	)
	var made []routed
	shared := map[focusfile.WorkloadName]albs{}
	for _, of := range sorted(r.ingresses) {
		i := r.ingresses[of]
		name := r.classOf(i)
		older := i.annotations[ingressClass]
		class, here := r.classes[focusfile.WorkloadName{Kind: "IngressClass", Name: name}]
		told := true
		switch {
		case here && class.controller == auto && older != "":
			made = append(made, routed{of: of, Made: plan.Made{Untold: "it names its class in an annotation, which EKS Auto Mode does not read"}})
			continue
		case older == "alb", here && class.controller == "ingress.k8s.aws/alb" && older != "":
			// The controller finds the annotation's class by its name, and takes
			// no settings from an IngressClass.
			class, here = routeClass{}, true
		case here && class.controller != "ingress.k8s.aws/alb" && class.controller != auto:
			continue
		case !here && name != "alb":
			if !annotated(i.annotations, annotation) {
				continue
			}
			if anothers(name) {
				made = append(made, routed{of: of, Made: plan.Made{Untold: "its class has the name of another controller's, and the manifests do not hold it to tell whether the AWS Load Balancer Controller, whose annotations it has, makes it a load balancer"}})
				continue
			}
			told = false
		}
		params, held := r.held(class.settings)
		settings := balancerSettings{Scheme: i.annotations[annotation+"scheme"], Addresses: i.annotations[annotation+"ip-address-type"]}
		settings.Capacity.Units = capacityUnits(i.annotations[annotation+"minimum-load-balancer-capacity"])
		if class.controller != auto {
			// EKS Auto Mode takes a group from the class alone.
			settings.Group.Name = i.annotations[annotation+"group.name"]
		}
		// What the class says stands before what the Ingress does.
		settings = params.or(settings)
		by := of
		switch {
		case settings.Group.Name != "" && !groupName.MatchString(settings.Group.Name):
			made = append(made, routed{of: of, Made: plan.Made{Untold: "its group has a name that the AWS Load Balancer Controller refuses, so it makes no load balancer"}})
			continue
		case settings.Group.Name != "":
			by = focusfile.WorkloadName{Kind: "IngressGroup", Name: settings.Group.Name}
		case settings.Name != "":
			by = focusfile.WorkloadName{Kind: "IngressClass", Name: name}
		}
		// The controller refuses a group whose Ingresses state two values.
		all := shared[by]
		all.settings = all.settings.or(settings)
		all.told = all.told || told
		if truth(i.annotations[annotation+"enable-frontend-nlb"], false) {
			all.front = cmp.Or(all.front, i.annotations[annotation+"frontend-nlb-scheme"], "internal")
		}
		if settings.Group.Name == "" && (!here || class.settings.Name != "" && !held) {
			all.assumed = "its class is read as one that puts it in no group with other Ingresses, because the manifests do not hold all of that class"
		}
		shared[by] = all
	}
	for _, by := range sorted(shared) {
		all := shared[by]
		if !by.IsObject() {
			continue // no cluster holds a class of such a name
		}
		one := routed{of: by, reserved: all.settings.Capacity.Units, Made: balancerOfAWS("application", all.settings)}
		if !all.told {
			one.Assumed = append(one.Assumed, "its class is read as one of the AWS Load Balancer Controller, because it has that controller's annotations and the manifests do not hold the class")
		}
		if all.assumed != "" {
			one.Assumed = append(one.Assumed, all.assumed)
		}
		if by.Kind == "IngressGroup" {
			one.Notes = []plan.Part{{Name: "group", Reason: "The Ingresses of a group share this load balancer. Where another deployment has Ingresses in the group, the estimate counts it there too."}}
		}
		made = append(made, one)
		if all.front != "" {
			made = append(made, routed{of: by, rest: " nlb", Made: balancerOfAWS("network", balancerSettings{Scheme: all.front})})
		}
	}
	for _, of := range sorted(r.gateways) {
		g := r.gateways[of]
		class := r.classes[focusfile.WorkloadName{Kind: "GatewayClass", Name: g.class}]
		kind, ours := strings.CutPrefix(class.controller, "gateway.k8s.aws/")
		kind = map[string]string{"alb": "application", "nlb": "network"}[kind]
		if !ours || kind == "" {
			made = append(made, undetermined(of, g.class))
			continue
		}
		own, ownHeld := r.held(g.settings)
		first, firstHeld := r.held(class.settings)
		if first.Merging == "prefer-gateway" {
			own, first = first, own
		}
		settings := first.or(own)
		one := routed{of: of, reserved: settings.Capacity.Units, Made: balancerOfAWS(kind, settings)}
		if !ownHeld && g.settings.Name != "" || !firstHeld && class.settings.Name != "" {
			one.Assumed = []string{"it is read with the settings that its controller takes where none are stated, because the manifests do not hold its LoadBalancerConfiguration"}
		}
		made = append(made, one)
	}
	return made
}

// balancerOfAWS is what AWS's controllers make of the settings. One whose
// scheme nothing states is inside the network.
func balancerOfAWS(kind string, settings balancerSettings) plan.Made {
	values := map[string]any{"load_balancer_type": kind, "internal": settings.Scheme != "internet-facing"}
	if slices.Contains([]string{"ipv4", "dualstack", "dualstack-without-public-ipv4"}, settings.Addresses) {
		values["ip_address_type"] = settings.Addresses
	}
	return plan.Made{Type: "aws_lb", Values: values}
}

// capacityUnits reads CapacityUnits=1000. The controller refuses another form.
func capacityUnits(text string) *count {
	units, _ := strings.CutPrefix(text, "CapacityUnits=")
	n, err := strconv.ParseInt(units, 10, 64)
	if err != nil || n < 0 || n > maxPods {
		return nil
	}
	stated := count(n)
	return &stated
}

// balancerOfGoogle is a load balancer by the scheme of its forwarding rules,
// and by whether they stand in one region.
type balancerOfGoogle struct {
	scheme   string
	regional bool
}

// gatewaysOfGoogle are the classes that GKE makes for one cluster. A class for
// several has no price here.
var gatewaysOfGoogle = map[string]balancerOfGoogle{
	"gke-l7-global-external-managed":   {"EXTERNAL_MANAGED", false},
	"gke-l7-gxlb":                      {"EXTERNAL", false},
	"gke-l7-regional-external-managed": {"EXTERNAL_MANAGED", true},
	"gke-l7-rilb":                      {"INTERNAL_MANAGED", true},
}

// rule is one forwarding rule, for a listener of the protocol.
func (b balancerOfGoogle) rule(protocol string) plan.Made {
	proxy := "targetHttpProxies"
	switch strings.ToUpper(protocol) {
	case "HTTPS":
		proxy = "targetHttpsProxies"
	case "TLS", "TCP":
		proxy = "targetTcpProxies"
	}
	made := plan.Made{Type: "google_compute_global_forwarding_rule", Values: map[string]any{"load_balancing_scheme": b.scheme, "target": "global/" + proxy + "/gke"}}
	if b.regional {
		made.Type, made.Values["target"] = "google_compute_forwarding_rule", "regions/any/"+proxy+"/gke"
	}
	return made
}

// ofGoogle are the forwarding rules that GKE makes, one for each port of an
// address.
func (r *routes) ofGoogle() []routed {
	var made []routed
	for _, of := range sorted(r.ingresses) {
		i := r.ingresses[of]
		// GKE reads its class from the annotation alone, and leaves an Ingress
		// that names one in its spec to others.
		class := i.annotations[ingressClass]
		balancer := balancerOfGoogle{"EXTERNAL", false}
		switch {
		case class == "" && cmp.Or(i.class, r.usual) != "":
			continue
		case class == "", class == "gce":
		case class == "gce-internal":
			balancer = balancerOfGoogle{"INTERNAL_MANAGED", true}
		default:
			continue
		}
		open := truth(i.annotations["kubernetes.io/ingress.allow-http"], true)
		secure := i.tls || slices.ContainsFunc([]string{"ingress.gcp.kubernetes.io/pre-shared-cert", "networking.gke.io/managed-certificates", "networking.gke.io/certmap"},
			func(name string) bool { return i.annotations[name] != "" })
		one := routed{of: of, unnamed: class == ""}
		made = append(made, one)
		at := &made[len(made)-1]
		switch {
		case !open && !secure:
			at.Untold = "it allows no HTTP and names no certificate, and GKE makes no load balancer for it"
		case open && secure && balancer.regional && i.annotations["kubernetes.io/ingress.regional-static-ip-name"] == "":
			at.Untold = "it asks for HTTP and HTTPS inside the network without a static address for both, and GKE makes no load balancer for it"
		case open:
			at.Made = balancer.rule("HTTP")
			if secure {
				one.rest, one.Made = " https", balancer.rule("HTTPS")
				made = append(made, one)
			}
		default:
			at.Made = balancer.rule("HTTPS")
		}
	}
	for _, of := range sorted(r.gateways) {
		g := r.gateways[of]
		balancer, ours := gatewaysOfGoogle[g.class]
		if !ours {
			made = append(made, undetermined(of, g.class))
			continue
		}
		if len(g.listeners) == 0 {
			made = append(made, routed{of: of, Made: plan.Made{Untold: "its manifest states no listener, and GKE makes a rule for each port of one"}})
			continue
		}
		var ports []count
		rules := 0
		for _, each := range g.listeners {
			if slices.Contains(ports, each.Port) {
				continue
			}
			ports = append(ports, each.Port)
			for range max(1, g.addresses) {
				if rules++; rules > MaxBilled+1 {
					return made
				}
				one := routed{of: of, Made: balancer.rule(each.Protocol)}
				if rules > 1 {
					one.rest = fmt.Sprintf(" rule-%d", rules)
				}
				made = append(made, one)
			}
		}
	}
	return made
}

// ofAzure are named and not priced.
func (r *routes) ofAzure() []routed {
	// azures says whether a class is of Azure's Application Gateway, or of its
	// Application Gateway for Containers, by the class's controller, its usual
	// name, or the annotations that only they read.
	azures := func(kind, name string, annotations map[string]string) bool {
		if class, here := r.classes[focusfile.WorkloadName{Kind: kind, Name: name}]; here {
			return class.controller == "azure/application-gateway" || class.controller == "alb.networking.azure.io/alb-controller"
		}
		return slices.Contains([]string{"azure-application-gateway", "azure/application-gateway", "azure-alb-external"}, name) ||
			annotated(annotations, "appgw.ingress.kubernetes.io/", "alb.networking.azure.io/")
	}
	unpriced := plan.Made{Untold: "it gets a load balancer of Azure's, of its own or shared, which is not priced yet"}
	var made []routed
	for _, of := range sorted(r.ingresses) {
		if i := r.ingresses[of]; azures("IngressClass", r.classOf(i), i.annotations) {
			made = append(made, routed{of: of, Made: unpriced})
		}
	}
	for _, of := range sorted(r.gateways) {
		one := undetermined(of, r.gateways[of].class)
		if g := r.gateways[of]; azures("GatewayClass", g.class, g.annotations) {
			one.Made = unpriced
		}
		made = append(made, one)
	}
	return made
}
