//go:build race

package estimate

// raceSlowdown divides the tries of a long test under the race detector,
// whose instrumentation makes the estimate about ten times slower.
const raceSlowdown = 3
