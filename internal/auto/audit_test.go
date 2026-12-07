package auto

import (
	"testing"
	"time"
)

// A counter-strafe tap due later must not hide a hold timer due sooner.
func TestNextIsTheSoonestTimer(t *testing.T) {
	now := time.Unix(1000, 0)
	e := New(Rules{Pairs: [][2]uint16{{0x11, 0x1F}}, Strafe: 300 * time.Millisecond,
		Hold: map[uint16]uint16{0x1E: 0x2A}, HoldAfter: 200 * time.Millisecond})
	e.Key(0x11, true, now)
	e.Key(0x11, false, now.Add(time.Millisecond))  // strafe tap until +301 ms
	e.Key(0x1E, true, now.Add(2*time.Millisecond)) // hold due at +202 ms
	if got, want := e.Next(), now.Add(202*time.Millisecond); !got.Equal(want) {
		t.Errorf("Next = %v, want %v", got, want)
	}
}
