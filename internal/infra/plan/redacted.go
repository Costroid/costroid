package plan

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Costroid/costroid/internal/infra/tffiles"
)

// leftOut ends a clause on a value or a variable that the redacted plan of HCP
// Terraform does not tell. HCP Terraform gives that plan to a token that may
// read a run and no more. It holds the resources that change, with each
// sensitive value taken out, and neither the configuration, nor the values of
// the variables, nor what the data sources read.
//
// What a data source read is asked for two things. One is the zone of a subnet.
// A zone that is not told has the price of the region, and the estimate says so
// where the region has Local Zones: that holds for any plan.
//
// The other is the machine image of an AWS instance. An image that is not told
// is one like any that a plan names and did not read: the instance runs Linux
// until the usage file states operating_system, which its quality says, and its
// root volume waits for the usage file.
const leftOut = "which HCP Terraform leaves out of the plan"

// gaps are what a redacted plan does not tell and the whole plan does. A
// reader that meets one answers what it answers for a plan that does not tell,
// and the gap is noted here, so that Missed can say of any reading whether the
// whole plan might have given another. It is nil for a whole plan.
//
// A plan of what stood before a change has them too, for a reference that
// nothing proves.
type gaps struct {
	// redacted says the plan is a redacted one.
	redacted bool
	// files says why a module's .tf files were not read, by its prefix.
	files map[string]string
	// met is the first gap met since Missed asked.
	met string
	// answers holds the gap met while each question was answered.
	answers map[question]string
}

// Missed runs read, which asks the plan and its resources, and answers what a
// redacted plan left out of what it asked. It is empty for any other plan, but
// for one of what stood before a change, which can leave out what a resource
// referred to.
func (p *Plan) Missed(read func()) string {
	if p.gaps == nil {
		read()
		return ""
	}
	before := p.gaps.met
	p.gaps.met = ""
	read()
	met := p.gaps.met
	p.gaps.met = cmp.Or(before, met)
	return met
}

// Miss notes a gap that a reader met and kept the answer of, for Missed. It
// does nothing for a whole plan.
func (p *Plan) Miss(why string) { p.gaps.meet(why) }

func (g *gaps) isRedacted() bool { return g != nil && g.redacted }

// redactedGaps are the gaps that the sensitive values of a redacted plan are
// noted in, nil for any other plan.
func (p *Plan) redactedGaps() *gaps {
	if !p.gaps.isRedacted() {
		return nil
	}
	return p.gaps
}

func (g *gaps) meet(why string) {
	if g != nil {
		g.met = cmp.Or(g.met, why)
	}
}

// read takes the configuration from the .tf files in directory, and opens none
// outside within where that is set.
func (g *gaps) read(directory, within string, into *configuration) error {
	if directory == "" {
		return errors.New("it is the redacted plan of HCP Terraform, which holds no configuration, and is read from a file that lies beside the .tf files")
	}
	files, err := tffiles.ReadWithin(directory, within)
	if errors.Is(err, tffiles.ErrNone) {
		return errors.New("it is the redacted plan of HCP Terraform, which holds no configuration: write it into the directory of the .tf files it was made of")
	} else if err != nil {
		return err
	}
	if err := json.Unmarshal(files.JSON, into); err != nil {
		return fmt.Errorf("the configuration in the .tf files: %w", err)
	}
	g.files = files.Unread
	return nil
}

// unread says why the .tf files of the module at prefix, or those of a module
// it is in, were not all read, and is empty where they were.
func (g *gaps) unread(prefix string) string {
	if g == nil {
		return ""
	}
	for at := prefix; ; at = callerOf(at) {
		if why := g.files[at]; why != "" {
			return why
		}
		if at == "" {
			return ""
		}
	}
}

// unreadFor says why the configuration of r was not found, and notes it. It is
// empty where it was, and for a resource the change deletes, whose block is no
// longer in files that were all read.
func (p *Plan) unreadFor(r Resource) string {
	if l := p.links[r.n]; !p.gaps.isRedacted() || l != nil && l.whole {
		return ""
	}
	if _, found := p.configured[r.configAddress]; found {
		return ""
	}
	why := p.gaps.unread(strings.TrimSuffix(r.configAddress, configName(r.configAddress)))
	if why == "" && !r.Deletes() {
		why = "its block is not in the .tf files beside the plan"
	}
	p.gaps.meet(why)
	return why
}

// referencesFrom answers what each attribute of r refers to.
func (p *Plan) referencesFrom(r Resource) map[string][]string {
	p.unreadFor(r)
	return p.references[r.configAddress]
}

// output answers what the configuration gives an output of the module at
// prefix.
func (p *Plan) output(prefix, name string) (stated, bool) {
	s, ok := p.outputs[prefix][name]
	if !ok {
		p.gaps.meet(p.gaps.unread(prefix))
	}
	return s, ok
}

// withhold says of a resource of a redacted plan that it is untold when its
// configuration was not read, or when the body it states for the azapi
// provider holds a sensitive value: the body is read as a whole.
func (p *Plan) withhold(r *Resource, azapi bool) {
	if !p.gaps.isRedacted() {
		return
	}
	r.Untold = p.unreadFor(*r)
	body := step{key: "body"}
	if azapi && (marked(descend(r.Before.sensitive, body)) || marked(descend(r.After.sensitive, body))) {
		r.Untold = cmp.Or(r.Untold, "its body holds a sensitive value, "+leftOut)
	}
}
