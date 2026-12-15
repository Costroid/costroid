package mapping

// SetCostLimit makes the programs that load from now on with the limit
// given, and answers what puts the limit back.
func SetCostLimit(limit uint64) func() {
	before := costLimit
	costLimit = limit
	return func() { costLimit = before }
}
