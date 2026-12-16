//go:build race

package estimate

// raceSlowdown is how many times longer a timed test may take under the race
// detector, whose instrumentation makes the estimate about ten times slower.
const raceSlowdown = 3
