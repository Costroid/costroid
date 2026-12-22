package pulumi

import (
	"regexp"
	"slices"
	"testing"
)

// TestNameFollowsPulumisRule gives names Pulumi's own schemas have.
func TestNameFollowsPulumisRule(t *testing.T) {
	for _, c := range []struct {
		attribute string
		many      bool
		want      string
	}{
		{"instance_type", false, "instanceType"},
		{"ami", false, "ami"},
		{"iam_role_arn", false, "iamRoleArn"},
		{"ebs_block_device", true, "ebsBlockDevices"},
		{"vpc_security_group_ids", true, "vpcSecurityGroupIds"},
		{"access_policy", true, "accessPolicies"},
		{"ip_address", true, "ipAddresses"},
		{"dns_prefix", true, "dnsPrefixes"},
		{"gateway", true, "gateways"},
		{"ipv4_address_count", false, "ipv4AddressCount"},
	} {
		if got := Name(c.attribute, c.many); got != c.want {
			t.Errorf("%s is %s, want %s", c.attribute, got, c.want)
		}
	}
}

// TestNativeNameFollowsPulumisRule gives names aws-native's schema has.
func TestNativeNameFollowsPulumisRule(t *testing.T) {
	for property, want := range map[string]string{
		"InstanceType": "instanceType", "DBInstanceClass": "dbInstanceClass", "MultiAZ": "multiAz", "KMSKeyId": "kmsKeyId",
		"SSESpecification": "sseSpecification", "VPCSecurityGroups": "vpcSecurityGroups", "SubnetIds": "subnetIds",
		"EBSOptions": "ebsOptions", "IPv6AddressCount": "iPv6AddressCount", "": "",
	} {
		if got := NativeName(property); got != want {
			t.Errorf("%s is %s, want %s", property, got, want)
		}
	}
}

func TestShortLeavesOutTheFileOfAType(t *testing.T) {
	for token, want := range map[string]string{
		"aws:ec2/instance:Instance":             "aws:ec2:Instance",
		"aws:ec2:Instance":                      "aws:ec2:Instance",
		"aws:ec2/instance:Instance::web/a:b":    "aws:ec2:Instance::web/a:b",
		"azure-native:web:AppServicePlan":       "azure-native:web:AppServicePlan",
		"random:index/randomPet:RandomPet":      "random:index:RandomPet",
		"azure-native:compute/v20240701:Disk":   "azure-native:compute:Disk",
		"my:web:Service$aws:ec2/instance:Other": "my:web:Service$aws:ec2/instance:Other",
	} {
		if got := Short(token); got != want {
			t.Errorf("%s is %s in short, want %s", token, got, want)
		}
	}
}

// TestTheTablesAreWhole reads the table of each provider: each type names what
// it makes, and no two spell one type.
func TestTheTablesAreWhole(t *testing.T) {
	token := regexp.MustCompile(`^[a-z][a-z-]*:[A-Za-z0-9]+(?:/[A-Za-z0-9]+)?:[A-Za-z0-9]+$`)
	made := map[string]string{"aws": `^aws_`, "azure": `^azurerm_`, "gcp": `^google_`, "azure-native": `^Microsoft\.[A-Za-z]+/`, "aws-native": `^AWS::`}
	for name, want := range made {
		table, err := Read(name)
		if err != nil {
			t.Fatal(err)
		}
		if table.Package != name || table.Version == "" || table.Of == "" || len(table.Types) < 250 {
			t.Errorf("%s: package %q, version %q, of %q, %d types", name, table.Package, table.Version, table.Of, len(table.Types))
		}
		short := map[string]string{}
		for of, is := range table.Types {
			if !token.MatchString(of) || !regexp.MustCompile(want).MatchString(is.As) {
				t.Errorf("%s: %s makes %s", name, of, is.As)
			}
			if other, twice := short[Short(of)]; twice {
				t.Errorf("%s: %s and %s are one in short", name, of, other)
			}
			short[Short(of)] = of
			if slices.Contains(table.Missing, is.As) {
				t.Errorf("%s: %s is missing, and %s makes it", name, is.As, of)
			}
		}
		for was, now := range table.Before {
			if _, ok := table.Types[now]; !ok {
				t.Errorf("%s: %s was %s, which the table lacks", name, now, was)
			}
		}
	}
	if _, err := Read("none"); err == nil {
		t.Error("a provider with no table is read")
	}
}
