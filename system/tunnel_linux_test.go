//go:build linux && !android

package system

import "testing"

// B6, C, D2, E2, F2, G4, G5, K1, K4, L.
func TestLinux(t *testing.T) { InHome(t, "^TestHome") }

func TestHomeWays(t *testing.T)   { HomeWays(t, open, nil) }
func TestHomeKilled(t *testing.T) { HomeKilled(t, open, "victim") }
func TestHomeSpeed(t *testing.T)  { HomeSpeed(t, open) }
func TestHomeMoves(t *testing.T)  { HomeMoves(t, open) }
