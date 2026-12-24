package manifests

import (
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
		"a class of another's with them":          {routeOf("IngressClass", "own", "controller: example.com/own", "") + routeOf("Ingress", "web", "ingressClassName: own", shop), ""},
		"alb of another's":                        {routeOf("IngressClass", "alb", "controller: example.com/own", "") + alone("web", ""), ""},
	} {
		if got := said(billedOf(t, Cluster{Region: inFrankfurt}, "", c.text)); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
	}
	// A class that the manifests do not hold may put its Ingresses in a group.
	for text, assumed := range map[string]int{alone("web", ""): 1, alone("web", shop): 0, class(lbc, "") + alone("web", ""): 0} {
		if made := billedOf(t, Cluster{Region: inFrankfurt}, "", text); len(made) != 1 || len(made[0].Assumed) != assumed {
			t.Errorf("%s\nmakes %+v, want %d assumed", text, made, assumed)
		}
	}
	// The group keeps its load balancer when one of its Ingresses goes.
	d := Compare("", read(t, alone("web", shop)+alone("api", shop)), read(t, alone("web", shop)+alone("api", "")))
	if d.LoadBalancers.Before != 1 || d.LoadBalancers.After != 2 {
		t.Errorf("a group of two that loses one goes from %d load balancers to %d", d.LoadBalancers.Before, d.LoadBalancers.After)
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
