package policy

import "testing"

// TestAModelNameWithAnAtSignIsHeldToTheAllowlist holds the allowlist to a
// cloud's id with an @ version, which a run's rows now carry as the agent
// reported it. Off the list it fails the rule, as any model off the list does,
// and the verdict does not name it, since the result object names a model
// only in the characters the comment prints. A prefix entry that covers it
// leaves the rule where agent counts leave any model on the list.
func TestAModelNameWithAnAtSignIsHeldToTheAllowlist(t *testing.T) {
	rows := []line{modelLine("USD", "1", "claude-opus-5-5@20261101")}
	off := result(t, evaluate(t, Request{Usage: usageOf(t, rows...), Trust: TokenVerified, Config: config("policy:\n  models: [\"claude-haiku-*\"]\n  enforce: true\n")}), RuleModelAllowlist)
	if off.Outcome != Fail || off.Reason != ReasonOutsideAllowlist || len(off.Models) != 0 {
		t.Errorf("off the list: %+v", off)
	}
	on := result(t, evaluate(t, Request{Usage: usageOf(t, rows...), Trust: TokenVerified, Config: config("policy:\n  models: [\"claude-opus-5-5*\"]\n  enforce: true\n")}), RuleModelAllowlist)
	if on.Outcome == Fail || on.Reason == ReasonUnreadableModel {
		t.Errorf("on the list: %+v", on)
	}
}
