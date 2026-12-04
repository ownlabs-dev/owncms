//go:build race

package mcp

// raceOn: the race detector slows everything down many times, so timings
// mean nothing.
const raceOn = true
