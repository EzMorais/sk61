package auto

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const a, d, caps, ctrl, c = 0x1E, 0x20, 0x3A, 0x1D, 0x2E

var names = map[uint16]string{a: "A", d: "D", caps: "Caps", ctrl: "Ctrl", c: "C"}

// play runs "+A" (press), "-A" (release) and "50" (wait 50 ms), and returns
// what the game sees, in order.
func play(e *Engine, script string) string {
	now := time.Unix(0, 0)
	var seen []string
	add := func(k uint16, down bool) {
		sign := "-"
		if down {
			sign = "+"
		}
		seen = append(seen, sign+names[k])
	}
	for _, s := range strings.Fields(script) {
		var ms int
		if s == "stop" {
			for _, o := range e.Release() {
				add(o.Key, o.Down)
			}
		} else if n, _ := fmt.Sscanf(s, "%d", &ms); n == 1 && s[0] != '+' && s[0] != '-' {
			now = now.Add(time.Duration(ms) * time.Millisecond)
			for _, o := range e.Tick(now) {
				add(o.Key, o.Down)
			}
		} else {
			for k, n := range names {
				if n == s[1:] {
					out, pass := e.Key(k, s[0] == '+', now)
					for _, o := range out {
						add(o.Key, o.Down)
					}
					if pass {
						add(k, s[0] == '+')
					}
				}
			}
		}
	}
	return strings.Join(seen, " ")
}

func TestEngine(t *testing.T) {
	pair := [][2]uint16{{a, d}}
	snap := func(m Mode) Rules { return Rules{Pairs: pair, Snap: m} }
	strafe := Rules{Pairs: pair, Strafe: 40 * time.Millisecond}
	both := Rules{Pairs: pair, Snap: Last, Strafe: 40 * time.Millisecond}
	hold := Rules{Hold: map[uint16]uint16{caps: ctrl}, HoldAfter: 200 * time.Millisecond}
	lock := Rules{Lock: map[uint16]bool{c: true}}
	for _, x := range []struct {
		name         string
		r            Rules
		script, want string
	}{
		{"other keys are untouched", snap(Last), "+C -C", "+C -C"},
		{"one key of a pair is untouched", snap(Last), "+A +A -A", "+A +A -A"},
		{"last wins and the first comes back", snap(Last), "+A +D -D -A", "+A -A +D -D +A -A"},
		{"last wins when the first is released", snap(Last), "+A +D -A -D", "+A -A +D -D"},
		{"first wins", snap(First), "+A +D -D -A", "+A -A"},
		{"first wins, then the second takes over", snap(First), "+A +D -A -D", "+A -A +D -D"},
		{"neutral", snap(Neutral), "+A +D -D -A", "+A -A +A -A"},
		{"held key repeats do not bring back a losing key", snap(Last), "+A +D +A +D -D -A", "+A -A +D +D -D +A -A"},
		{"strafe taps the opposite key", strafe, "+A -A 40", "+A -A +D -D"},
		{"strafe waits its time", strafe, "+A -A 39", "+A -A +D"},
		{"pressing again ends the strafe", strafe, "+A -A +A 40 -A 40", "+A -A +D -D +A -A +D -D"},
		{"pressing the tapped key keeps it down", strafe, "+A -A +D 40", "+A -A +D"},
		{"no strafe while the other key is held", both, "+A +D -D -A 40", "+A -A +D -D +A -A +D -D"},
		{"tap", hold, "+Caps 100 -Caps", "+Caps -Caps"},
		{"hold", hold, "+Caps 200 -Caps", "+Ctrl -Ctrl"},
		{"another key makes it a hold at once", hold, "+Caps +C -C -Caps", "+Ctrl +C -C -Ctrl"},
		{"lock", lock, "+C -C +C -C", "+C -C"},
		{"stop releases a locked key", lock, "+C -C stop", "+C -C"},
		{"stop releases a held key", hold, "+Caps 200 stop", "+Ctrl -Ctrl"},
		{"stop releases a strafe", strafe, "+A -A stop 40", "+A -A +D -D"},
		{"stop leaves keys the user holds", snap(Last), "+A stop", "+A"},
	} {
		if got := play(New(x.r), x.script); got != x.want {
			t.Errorf("%s: %q\n got %s\nwant %s", x.name, x.script, got, x.want)
		}
	}
}
