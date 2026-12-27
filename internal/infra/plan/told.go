package plan

import (
	"regexp"
	"slices"
	"strings"
)

// A plan file holds no local value and nothing of the environment, so it does
// not say the region of a provider block that reads local.region or
// AWS_REGION. What the plan read or made through the provider can say it.

var (
	// zoneOfAWS is the name of a zone, as eu-central-1a, or of a Local Zone, as
	// eu-central-1-ist-1a, after the region it is in.
	zoneOfAWS = regexp.MustCompile(`^([a-z]{2}(?:-[a-z]+)+-[0-9]+)(?:-[a-z]+-[0-9]+)?[a-z]$`)
	regionAWS = regexp.MustCompile(`^[a-z]{2}(?:-[a-z]+)+-[0-9]+$`)
)

// providerData are the data sources that answer the region of their provider,
// unless the configuration gives them one of the arguments: the attributes that
// hold it, the first that is set.
var providerData = map[string]struct{ attributes, unless []string }{
	"aws_region":             {[]string{"region", "name"}, []string{"region", "name", "endpoint"}},
	"aws_availability_zones": {[]string{"region", "id"}, []string{"region"}},
	"google_client_config":   {[]string{"region"}, nil},
}

// tell fills told with the region of each provider configuration, by its key,
// where all that the plan read or made through it names one region. A block with
// a for_each stands for several configurations under one key, so one that reads
// its region from each entry is told none.
func (p *Plan) tell() {
	differ := map[string]bool{}
	say := func(key, region string) {
		switch {
		case key == "" || region == "" || differ[key] || p.providers[key].forEachRegion():
		case p.told[key] == "" || p.told[key] == region:
			p.told[key] = region
		default:
			delete(p.told, key)
			differ[key] = true
		}
	}
	for _, data := range p.read {
		source, known := providerData[data.kind]
		address := BlockAddress(data.address)
		if !known || p.setsAny(address, source.unless) {
			continue
		}
		for _, name := range source.attributes {
			region := text(data.values, name)
			if strings.HasPrefix(data.kind, "aws_") && !regionAWS.MatchString(region) {
				continue
			}
			if region != "" {
				say(p.configured[address], region)
				break
			}
		}
	}
	for _, r := range p.Resources {
		if r.Provider != "hashicorp/aws" || p.setsAny(r.configAddress, []string{"region"}) {
			continue
		}
		for _, side := range []Object{r.Before, r.After} {
			if zone := zoneOfAWS.FindStringSubmatch(side.knownText("availability_zone")); zone != nil {
				say(p.configured[r.configAddress], zone[1])
			}
			if arn := strings.SplitN(side.knownText("arn"), ":", 6); len(arn) == 6 && regionAWS.MatchString(arn[3]) {
				say(p.configured[r.configAddress], arn[3])
			}
		}
	}
}

// forEachRegion says the region differs between the entries of the provider
// block's for_each.
func (c provider) forEachRegion() bool {
	return c.region != nil && slices.ContainsFunc(c.region.References, func(ref string) bool { return strings.HasPrefix(ref, "each.") })
}

// setsAny says the configuration sets one of the attributes of the resource or
// the data source at address.
func (p *Plan) setsAny(address string, names []string) bool {
	for _, name := range names {
		if p.set[address][name] {
			return true
		}
	}
	return false
}

// knownText reads an attribute that is a known text; empty where it is none.
func (o Object) knownText(path string) string {
	value, err := o.Get(path)
	if err != nil || value.State != Known {
		return ""
	}
	text, _ := value.Raw.(string)
	return text
}
