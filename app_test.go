package main

import (
	"testing"

	"sk61/internal/profile"
)

func TestTarget(t *testing.T) {
	c := profile.Default()
	for _, x := range []struct {
		program      string
		manual, want int
	}{
		{"valorant-win64-shipping.exe", 0, 1}, {"notepad.exe", 2, 2}, {"", 0, 0},
	} {
		if got := target(&c, x.program, x.manual); got != x.want {
			t.Errorf("%q: %d, want %d", x.program, got, x.want)
		}
	}
}

func TestProcessesAndPrograms(t *testing.T) {
	if n := len(processes()); n < 10 {
		t.Errorf("%d processes", n)
	}
	for range 3 {
		t.Log(openPrograms())
	}
}
