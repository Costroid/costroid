//go:build !race

package estimate

// raceSlowdown is 1 without the race detector: a timed test keeps its bound.
const raceSlowdown = 1
