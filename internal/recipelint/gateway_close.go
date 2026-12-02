package recipelint

import (
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// RuleGatewayCloseTimeout is a job that runs costroid gateway close and ends
// sooner than close can need.
const RuleGatewayCloseTimeout = "gateway-close-timeout"

// closeNeedsMinutes is the timeout recipes/github-gateway.yml gives its close
// job. Close can need about 5 minutes: up to 30 s for the key's count to
// settle, 150 s of sends to a ledger or Costroid Platform that answers later,
// and the last send to each that does not answer.
const closeNeedsMinutes = 10

var gatewayCloseCommand = regexp.MustCompile(`\bcostroid\s+gateway\s+close\b`)

// gatewayCloseTimeout flags each job that runs costroid gateway close with a
// timeout-minutes below closeNeedsMinutes, as a copy of the gateway recipe
// made before close sent its count again holds. A job with no timeout, or one
// an expression sets, is not judged.
func (l *linter) gatewayCloseTimeout(root *yaml.Node) {
	for _, job := range entries(field(root, "jobs")) {
		timeout := field(job.value, "timeout-minutes")
		if timeout == nil {
			continue
		}
		minutes, err := strconv.Atoi(timeout.Value)
		if err != nil || minutes >= closeNeedsMinutes {
			continue
		}
		for _, step := range sequence(field(job.value, "steps")) {
			if run := field(step, "run"); run != nil && gatewayCloseCommand.MatchString(run.Value) {
				l.flag(timeout, Medium, RuleGatewayCloseTimeout, "the job runs costroid gateway close and ends after %d minutes, and close can need about 5: up to 30 s for the key's count to settle and 150 s of sends to a ledger or Costroid Platform that answers later. A job ended sooner leaves the key blocked and the figure unsent until the close job runs again: set timeout-minutes to %d, as recipes/github-gateway.yml does", minutes, closeNeedsMinutes)
				break
			}
		}
	}
}
