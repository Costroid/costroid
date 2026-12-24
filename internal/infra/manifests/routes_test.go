package manifests

import (
	"slices"
	"strings"
	"testing"
)

func routeOf(kind, name, spec, annotations string) string {
	group := map[string]string{
		"Ingress": "networking.k8s.io/v1", "IngressClass": "networking.k8s.io/v1", "IngressClassParams": "elbv2.k8s.aws/v1beta1",
		"Gateway": "gateway.networking.k8s.io/v1", "GatewayClass": "gateway.networking.k8s.io/v1", "LoadBalancerConfiguration": "gateway.k8s.aws/v1",
	}[kind]
	return "---\napiVersion: " + group + "\nkind: " + kind + "\nmetadata: {name: " + name + ", annotations: {" + annotations + "}}\nspec: {" + spec + "}\n"
}

const ofALB = "alb.ingress.kubernetes.io/"

// TestIngressesOfAGroupShareOneLoadBalancer follows the guide of the AWS Load
// Balancer Controller: an Ingress alone is a group of its own.
func TestIngressesOfAGroupShareOneLoadBalancer(t *testing.T) {
	alone := func(name, annotations string) string {
		return routeOf("Ingress", name, "ingressClassName: alb", annotations)
	}
	class := func(controller, params string) string {
		return routeOf("IngressClass", "alb", "controller: "+controller+", parameters: {kind: IngressClassParams, name: own}", "") + routeOf("IngressClassParams", "own", params, "")
	}
	const (
		lbc, auto = "ingress.k8s.aws/alb", "eks.amazonaws.com/alb"
		inside    = ": aws_lb load_balancer_type=application internal=true"
		open      = ": aws_lb load_balancer_type=application internal=false"
		another   = "its class has the name of another controller's, and the manifests do not hold it to tell whether the AWS Load Balancer Controller, whose annotations it has, makes it a load balancer"
	)
	shop := ofALB + "group.name: shop"
	for name, c := range map[string]struct{ text, want string }{
		"one":                         {alone("web", ""), "Ingress web" + inside},
		"one that faces the internet": {alone("web", ofALB+"scheme: internet-facing"), "Ingress web" + open},
		"by the older annotation":     {routeOf("Ingress", "web", "", ingressClass+": alb"), "Ingress web" + inside},
		"two apart":                   {alone("web", "") + alone("api", ""), "Ingress api" + inside + "\nIngress web" + inside},
		"two of a group":              {alone("web", shop) + alone("api", shop+", "+ofALB+"scheme: internet-facing"), "IngressGroup shop" + open},
		"a group of the class":        {class(lbc, "group: {name: all}, scheme: internet-facing") + alone("web", shop) + alone("api", ""), "IngressGroup all" + open},
		"a name of the class":         {class(lbc, "loadBalancerName: edge") + alone("web", "") + alone("api", ""), "IngressClass alb" + inside},
		"EKS's own mode":              {class(auto, "scheme: internet-facing") + alone("web", shop) + alone("api", shop), "Ingress api" + open + "\nIngress web" + open},
		"a reserved capacity": {alone("web", ofALB+"minimum-load-balancer-capacity: CapacityUnits=500, "+ofALB+"ip-address-type: dualstack-without-public-ipv4"),
			"Ingress web" + inside + " ip_address_type=dualstack-without-public-ipv4 minimum_load_balancer_capacity=[map[capacity_units:500]]"},
		"a network one in front":                  {alone("web", ofALB+`enable-frontend-nlb: "true"`), "Ingress web" + inside + "\nIngress web nlb: aws_lb load_balancer_type=network internal=true"},
		"the cluster's default":                   {routeOf("IngressClass", "own", "controller: "+lbc, defaultRoutes+`: "true"`) + routeOf("Ingress", "web", "", ""), "Ingress web" + inside},
		"no class":                                {routeOf("Ingress", "web", "", ""), ""},
		"one inside the cluster":                  {routeOf("Ingress", "web", "ingressClassName: nginx", ""), ""},
		"with the controller's annotations alone": {routeOf("Ingress", "web", "ingressClassName: public", ofALB+"scheme: internet-facing"), "Ingress web" + open},
		"two such of a group":                     {routeOf("Ingress", "web", "ingressClassName: public", shop) + routeOf("Ingress", "api", "", shop), "IngressGroup shop" + inside},
		"nginx, with an annotation left over":     {routeOf("Ingress", "web", "ingressClassName: nginx", shop), "Ingress web: " + another},
		"nginx by a longer name, among a group":   {routeOf("Ingress", "web", "", shop+", "+ingressClass+": nginx-internal") + alone("api", shop), "Ingress web: " + another + "\nIngressGroup shop" + inside},
		"a class of another's with them":          {routeOf("IngressClass", "own", "controller: example.com/own", "") + routeOf("Ingress", "web", "ingressClassName: own", shop), ""},
		"the older annotation, and a class with a group": {class(lbc, "group: {name: all}, scheme: internet-facing") + routeOf("Ingress", "web", "", ingressClass+": alb") + routeOf("Ingress", "api", "", ingressClass+": alb"),
			"Ingress api" + inside + "\nIngress web" + inside},
		"the older annotation, in EKS's own mode": {class(auto, "") + routeOf("Ingress", "web", "", ingressClass+": alb"), "Ingress web: it names its class in an annotation, which EKS Auto Mode does not read"},
		"a group of no name that it takes":        {alone("web", ofALB+"group.name: Shop"), "Ingress web: its group has a name that the AWS Load Balancer Controller refuses, so it makes no load balancer"},
		"no reserved capacity, by the class":      {class(lbc, "minimumLoadBalancerCapacity: {capacityUnits: 0}") + alone("web", ofALB+"minimum-load-balancer-capacity: CapacityUnits=500"), "Ingress web" + inside},
		"a network one in front, by another word": {alone("web", ofALB+"enable-frontend-nlb: \"True\", "+ofALB+"frontend-nlb-scheme: internet-facing"),
			"Ingress web" + inside + "\nIngress web nlb: aws_lb load_balancer_type=network internal=false"},
		"alb of another's": {routeOf("IngressClass", "alb", "controller: example.com/own", "") + alone("web", ""), ""},
	} {
		if got := said(billedOf(t, Cluster{Region: inFrankfurt}, "", c.text)); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
	}
	// A class that the manifests do not hold may put its Ingresses in a group,
	// and only the annotations tell whose it is where it is not named alb.
	public := func(annotations string) string {
		return routeOf("Ingress", "own", "ingressClassName: public", annotations)
	}
	for text, assumed := range map[string]int{
		alone("web", ""): 1, alone("web", shop): 0, class(lbc, "") + alone("web", ""): 0, routeOf("Ingress", "web", "", ingressClass+": alb"): 0,
		public(ofALB + "scheme: internal"): 2, public(shop): 1, public(shop) + alone("web", shop): 0,
	} {
		if made := billedOf(t, Cluster{Region: inFrankfurt}, "", text); len(made) != 1 || len(made[0].Assumed) != assumed {
			t.Errorf("%s\nmakes %+v, want %d assumed", text, made, assumed)
		}
	}
	// The group keeps its load balancer when one of its Ingresses goes.
	d := Compare("", read(t, alone("web", shop)+alone("api", shop)), read(t, alone("web", shop)+alone("api", "")))
	if d.LoadBalancers.Before != 1 || d.LoadBalancers.After != 2 {
		t.Errorf("a group of two that loses one goes from %d load balancers to %d", d.LoadBalancers.Before, d.LoadBalancers.After)
	}
	d = Compare("", nil, read(t, alone("web", ofALB+`enable-frontend-nlb: "true"`)))
	if d.LoadBalancers.After != 2 {
		t.Errorf("an Ingress with a network load balancer in front has %d", d.LoadBalancers.After)
	}
}

// TestALoadBalancerStandsWhenItsManifestGoes has the routes that Helm and Argo
// CD leave in the cluster, and a class whose manifest moves elsewhere.
func TestALoadBalancerStandsWhenItsManifestGoes(t *testing.T) {
	const keep, argo = "helm.sh/resource-policy: keep", "argocd.argoproj.io/sync-options: Prune=false"
	const web = "Ingress web: aws_lb load_balancer_type=application internal=true"
	const other = "---\napiVersion: v1\nkind: ConfigMap\nmetadata: {name: a}\n"
	class := routeOf("IngressClass", "own", "controller: ingress.k8s.aws/alb", defaultRoutes+`: "true"`)
	of := func(name string) string { return routeOf("Ingress", "web", "ingressClassName: "+name, "") }
	gateway := routeOf("Gateway", "web", "gatewayClassName: gke-l7-gxlb, listeners: [{port: 80, protocol: HTTP}]", keep)
	for name, c := range map[string]struct {
		region, before, after, want string
		count                       int64
	}{
		"an Ingress":                       {inFrankfurt, of("alb"), other, "", 0},
		"one that Helm keeps":              {inFrankfurt, routeOf("Ingress", "web", "ingressClassName: alb", keep), other, web, 1},
		"one that Argo CD does not prune":  {inFrankfurt, class + routeOf("Ingress", "web", "ingressClassName: own", argo), other, web, 1},
		"a Gateway that Helm keeps":        {inGoogles, gateway, other, "Gateway web: google_compute_global_forwarding_rule load_balancing_scheme=EXTERNAL target=global/targetHttpProxies/gke", 1},
		"one that is protected":            {inFrankfurt, routeOf("Ingress", "web", "ingressClassName: alb", ofALB+`load-balancer-attributes: "idle_timeout.timeout_seconds=60, deletion_protection.enabled=true"`), other, web, 1},
		"one that is protected no longer":  {inFrankfurt, routeOf("Ingress", "web", "ingressClassName: alb", ofALB+"load-balancer-attributes: deletion_protection.enabled=false"), other, "", 0},
		"a class whose manifest goes":      {inFrankfurt, class + of("own"), of("own"), web, 1},
		"the default one":                  {inFrankfurt, class + routeOf("Ingress", "web", "", ""), routeOf("Ingress", "web", "", ""), web, 1},
		"a default that is one no longer":  {inFrankfurt, class + routeOf("Ingress", "web", "", ""), strings.Replace(class, `"true"`, `"false"`, 1) + routeOf("Ingress", "web", "", ""), web, 1},
		"a class given to another's hands": {inFrankfurt, class + of("own"), strings.Replace(class, "ingress.k8s.aws/alb", "example.com/own", 1) + of("own"), "", 0},
	} {
		if got := said(billedOf(t, Cluster{Region: c.region}, c.before, c.after)); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
		if got := Compare("", read(t, c.before), read(t, c.after)).LoadBalancers; got.Before != 1 || got.After != c.count {
			t.Errorf("%s: the comment counts %d load balancers and then %d, want 1 and %d", name, got.Before, got.After, c.count)
		}
	}
}

// TestAReservedCapacityStaysUntilItIsStatedAsNone follows the same guide, for an
// Ingress and for a Service.
func TestAReservedCapacityStaysUntilItIsStatedAsNone(t *testing.T) {
	const reserves, open = "minimum-load-balancer-capacity: CapacityUnits=", "scheme: internet-facing"
	ingress := func(annotations string) string {
		return routeOf("Ingress", "web", "ingressClassName: alb", annotations)
	}
	service := func(annotations string) string {
		return "---\napiVersion: v1\nkind: Service\nmetadata: {name: web, annotations: {" + annotations + "}}\nspec: {type: LoadBalancer, loadBalancerClass: service.k8s.aws/nlb}\n"
	}
	const ofNLB = "service.beta.kubernetes.io/aws-load-balancer-"
	for name, c := range map[string]struct {
		before, after string
		units         string
		assumed       bool
	}{
		"the setting is taken out":         {ingress(ofALB + reserves + "500"), ingress(""), "500", true},
		"another is stated":                {ingress(ofALB + reserves + "500"), ingress(ofALB + reserves + "200"), "200", false},
		"none is stated":                   {ingress(ofALB + reserves + "500"), ingress(ofALB + reserves + "0"), "", false},
		"another load balancer in place":   {ingress(ofALB + reserves + "500"), ingress(ofALB + open), "", false},
		"a new one":                        {"", ingress(""), "", false},
		"a Service's":                      {"", service(ofNLB + reserves + "3000"), "3000", false},
		"a Service's setting taken out":    {service(ofNLB + reserves + "3000"), service(""), "3000", true},
		"a Service that states it as none": {service(ofNLB + reserves + "3000"), service(ofNLB + reserves + "0"), "", false},
	} {
		made := billedOf(t, Cluster{Region: inFrankfurt}, c.before, c.after)
		if len(made) != 1 {
			t.Fatalf("%s: %+v", name, made)
		}
		want := ""
		if c.units != "" {
			want = " minimum_load_balancer_capacity=[map[capacity_units:" + c.units + "]]"
		}
		_, after, _ := strings.Cut(said(made), " internal=true")
		says := slices.ContainsFunc(made[0].Assumed, func(text string) bool { return strings.Contains(text, "had reserved") })
		if after != want || says != c.assumed {
			t.Errorf("%s: %s, said %t, want %q and %t", name, said(made), says, want, c.assumed)
		}
	}
	// A Service whose load balancer is protected is not deleted.
	was := service(ofNLB + "attributes: deletion_protection.enabled=true")
	if got := said(billedOf(t, Cluster{Region: inFrankfurt}, was, "")); got != "Service web: aws_lb load_balancer_type=network internal=true" {
		t.Errorf("a Service whose load balancer is protected is billed as %q", got)
	}
}

func TestAGatewayGetsTheLoadBalancerOfItsClass(t *testing.T) {
	const http, https = "{port: 80, protocol: HTTP}", "{port: 443, protocol: HTTPS}"
	gateway := func(class, listeners, more string) string {
		return routeOf("Gateway", "web", "gatewayClassName: "+class+", listeners: ["+listeners+"]"+more, "")
	}
	config := func(name, spec string) string { return routeOf("LoadBalancerConfiguration", name, spec, "") }
	class := func(controller, more string) string {
		return routeOf("GatewayClass", "own", "controllerName: "+controller+more, "")
	}
	refers := func(field, name string) string {
		return ", " + field + ": {group: gateway.k8s.aws, kind: LoadBalancerConfiguration, name: " + name + ", namespace: edge}"
	}
	const (
		external = "google_compute_forwarding_rule load_balancing_scheme=EXTERNAL_MANAGED target=regions/any/"
		internal = "google_compute_forwarding_rule load_balancing_scheme=INTERNAL_MANAGED target=regions/any/"
		global   = "google_compute_global_forwarding_rule load_balancing_scheme="
		untold   = "the manifests do not tell what load balancer a Gateway of the class "
		alb      = "aws_lb load_balancer_type=application internal="
		azures   = ": it gets a load balancer of Azure's, of its own or shared, which is not priced yet"
	)
	open, closed := config("open", "scheme: internet-facing"), config("closed", "scheme: internal")
	for name, c := range map[string]struct{ region, text, want string }{
		"GKE, global":             {inGoogles, gateway("gke-l7-global-external-managed", http, ""), ": " + global + "EXTERNAL_MANAGED target=global/targetHttpProxies/gke"},
		"GKE, classic, two ports": {inGoogles, gateway("gke-l7-gxlb", http+", "+https+", "+https, ""), ": " + global + "EXTERNAL target=global/targetHttpProxies/gke\nGateway web rule-2: " + global + "EXTERNAL target=global/targetHttpsProxies/gke"},
		"GKE, in one region":      {inGoogles, gateway("gke-l7-regional-external-managed", "{port: 443, protocol: TLS}", ""), ": " + external + "targetTcpProxies/gke"},
		"GKE, inside, two addresses": {inGoogles, gateway("gke-l7-rilb", http, ", addresses: [{value: a}, {value: b}]"),
			": " + internal + "targetHttpProxies/gke\nGateway web rule-2: " + internal + "targetHttpProxies/gke"},
		"GKE, for several clusters":   {inGoogles, gateway("gke-l7-gxlb-mc", http, ""), ": " + untold + "gke-l7-gxlb-mc gets"},
		"another's":                   {inGoogles, gateway("istio", http, ""), ": " + untold + "istio gets"},
		"GKE, with no listener":       {inGoogles, gateway("gke-l7-gxlb", "", ""), ": its manifest states no listener, and GKE makes a rule for each port of one"},
		"Azure":                       {inAzures, gateway("azure-alb-external", http, ""), azures},
		"Azure, by the controller":    {inAzures, gateway("own", http, "") + class("alb.networking.azure.io/alb-controller", ""), azures},
		"Azure, by an annotation":     {inAzures, strings.Replace(gateway("own", http, ""), "annotations: {", "annotations: {alb.networking.azure.io/alb-id: a", 1), azures},
		"Azure, of another's":         {inAzures, gateway("istio", http, ""), ": " + untold + "istio gets"},
		"AWS, with no class":          {inFrankfurt, gateway("own", http, ""), ": " + untold + "own gets"},
		"AWS, of another's":           {inFrankfurt, gateway("own", http, "") + class("example.com/own", ""), ": " + untold + "own gets"},
		"AWS":                         {inFrankfurt, gateway("own", http, "") + class("gateway.k8s.aws/alb", ""), ": " + alb + "true"},
		"AWS, a network one":          {inFrankfurt, gateway("own", http, "") + class("gateway.k8s.aws/nlb", ""), ": aws_lb load_balancer_type=network internal=true"},
		"AWS, the Gateway's settings": {inFrankfurt, gateway("own", http, ", infrastructure: {parametersRef: {kind: LoadBalancerConfiguration, name: open}}") + class("gateway.k8s.aws/alb", "") + open, ": " + alb + "false"},
		"AWS, the class's stand first": {inFrankfurt, gateway("own", http, ", infrastructure: {parametersRef: {kind: LoadBalancerConfiguration, name: open}}") +
			class("gateway.k8s.aws/alb", refers("parametersRef", "closed")) + open + closed, ": " + alb + "true"},
		"AWS, the Gateway's stand first": {inFrankfurt, gateway("own", http, ", infrastructure: {parametersRef: {kind: LoadBalancerConfiguration, name: open}}") +
			class("gateway.k8s.aws/alb", refers("parametersRef", "closed")) + open + strings.Replace(closed, "scheme:", "mergingMode: prefer-gateway, scheme:", 1), ": " + alb + "false"},
	} {
		if got := said(billedOf(t, Cluster{Region: c.region}, "", c.text)); got != "Gateway web"+c.want {
			t.Errorf("%s:\n%s\nwant\nGateway web%s", name, got, c.want)
		}
	}
	text := gateway("own", http, "") + class("gateway.k8s.aws/alb", refers("parametersRef", "closed"))
	if made := billedOf(t, Cluster{Region: inFrankfurt}, "", text); len(made) != 1 || len(made[0].Assumed) != 1 {
		t.Errorf("settings that the manifests do not hold are not said: %+v", made)
	}
}

// TestGKEMakesARuleForEachPortOfAnIngress follows Google's guide and the source
// of its controller. An Ingress of a class in its spec is another's.
func TestGKEMakesARuleForEachPortOfAnIngress(t *testing.T) {
	const (
		tls, named = "tls: [{secretName: web}]", "ingress.gcp.kubernetes.io/pre-shared-cert: web"
		internal   = ingressClass + ": gce-internal"
		closed     = `kubernetes.io/ingress.allow-http: "false"`
		global     = "google_compute_global_forwarding_rule load_balancing_scheme=EXTERNAL target=global/"
		regional   = "google_compute_forwarding_rule load_balancing_scheme=INTERNAL_MANAGED target=regions/any/"
	)
	for name, c := range map[string]struct{ spec, annotations, want string }{
		"no class":                       {"", "", "Ingress web: " + global + "targetHttpProxies/gke"},
		"the external class":             {tls, ingressClass + ": gce", "Ingress web: " + global + "targetHttpProxies/gke\nIngress web https: " + global + "targetHttpsProxies/gke"},
		"HTTPS alone":                    {"", closed + ", " + named, "Ingress web: " + global + "targetHttpsProxies/gke"},
		"HTTPS alone, by another word":   {tls, `kubernetes.io/ingress.allow-http: "False"`, "Ingress web: " + global + "targetHttpsProxies/gke"},
		"neither":                        {"", closed, "Ingress web: it allows no HTTP and names no certificate, and GKE makes no load balancer for it"},
		"inside":                         {"", internal, "Ingress web: " + regional + "targetHttpProxies/gke"},
		"inside, both":                   {tls, internal + ", kubernetes.io/ingress.regional-static-ip-name: a", "Ingress web: " + regional + "targetHttpProxies/gke\nIngress web https: " + regional + "targetHttpsProxies/gke"},
		"inside, both, with no address":  {tls, internal, "Ingress web: it asks for HTTP and HTTPS inside the network without a static address for both, and GKE makes no load balancer for it"},
		"a class in the spec":            {"ingressClassName: gce", "", ""},
		"another class in an annotation": {"", ingressClass + ": nginx", ""},
	} {
		if got := said(billedOf(t, Cluster{Region: inGoogles}, "", routeOf("Ingress", "web", c.spec, c.annotations))); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
	}
	for text, named := range map[string]bool{
		routeOf("Ingress", "web", "ingressClassName: azure-application-gateway", ""):                                                                     true,
		routeOf("Ingress", "web", "ingressClassName: own", "") + routeOf("IngressClass", "own", "controller: azure/application-gateway", ""):             true,
		routeOf("Ingress", "web", "ingressClassName: own", `appgw.ingress.kubernetes.io/ssl-redirect: "true"`):                                           true,
		routeOf("Ingress", "web", "ingressClassName: own", ofALB+"scheme: internal"):                                                                     false,
		routeOf("Ingress", "web", "ingressClassName: azure-alb-external", "") + routeOf("IngressClass", "azure-alb-external", "controller: a.com/b", ""): false,
	} {
		if got := said(billedOf(t, Cluster{Region: inAzures}, "", text)); strings.Contains(got, "not priced yet") != named {
			t.Errorf("on Azure\n%s\nis %q, want it named %t", text, got, named)
		}
	}
}
