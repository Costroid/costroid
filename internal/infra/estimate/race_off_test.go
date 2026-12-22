//go:build !race

package estimate

// raceSlowdown is 1 without the race detector: a long test makes every try.
const raceSlowdown = 1
