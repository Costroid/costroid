package plan

// calledBy are the types of AWS that others name by a word a person writes, and
// the attribute it is written in. AWS keeps each word for one resource of the
// type in an account and Region. The provider gives it as the id, or takes it in
// the id's place, and a plan that makes the resource does not know the id yet.
var calledBy = map[string]string{
	"aws_cloudwatch_log_delivery_source":   "name",
	"aws_db_instance":                      "identifier",
	"aws_db_proxy":                         "name",
	"aws_db_subnet_group":                  "name",
	"aws_docdb_cluster":                    "cluster_identifier",
	"aws_dynamodb_table":                   "name",
	"aws_elasticache_replication_group":    "replication_group_id",
	"aws_lambda_function":                  "function_name",
	"aws_launch_configuration":             "name",
	"aws_launch_template":                  "name",
	"aws_memorydb_cluster":                 "name",
	"aws_neptune_cluster":                  "cluster_identifier",
	"aws_rds_cluster":                      "cluster_identifier",
	"aws_redshift_cluster":                 "cluster_identifier",
	"aws_sagemaker_endpoint_configuration": "name",
}

// called answers the resource of resourceType whose own name is the value of
// the attribute at path of r, where the configuration writes the name out and
// refers to nothing: cluster_identifier = "orders". It has to be the only one
// of that name, and to stand where r does.
func (p *Plan) called(r Resource, path, resourceType string) (found Resource, ok bool) {
	attribute, named := calledBy[resourceType]
	if !named {
		return Resource{}, false
	}
	value, set := oneAt(r.After, path)
	name, isText := value.Raw.(string)
	if !set || value.State != Known || !isText || name == "" {
		return Resource{}, false
	}
	for _, other := range p.holding(resourceType, attribute, name) {
		own, err := other.After.Get(attribute)
		if err != nil || own.State != Known || own.Raw != name || !p.beside(r, other) {
			continue
		}
		if ok {
			return Resource{}, false
		}
		found, ok = other, true
	}
	return found, ok
}

// beside says two resources are made with one configuration of their provider
// and in one Region, as far as the plan tells.
func (p *Plan) beside(r, other Resource) bool {
	if p.configured[r.configAddress] != p.configured[other.configAddress] {
		return false
	}
	return p.regionOf(r) == p.regionOf(other)
}

// regionOf is the Region a resource states for itself, or else that of its
// provider, and empty when neither is known.
func (p *Plan) regionOf(r Resource) string {
	if own, err := r.After.Get("region"); err == nil && own.State == Known {
		if region, _ := own.Raw.(string); region != "" {
			return region
		}
	}
	region, _ := p.Region(r)
	return region
}
