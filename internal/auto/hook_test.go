package auto

import (
	"testing"
	"unsafe"
)

func TestInputSize(t *testing.T) {
	// SendInput ignores the call when the size is not the one Windows expects.
	if s := unsafe.Sizeof(input{}); s != 40 {
		t.Fatalf("input is %d bytes, want 40", s)
	}
}

func TestHookStartsAndStops(t *testing.T) {
	for range 3 {
		if err := Set(Rules{Lock: map[uint16]bool{0x7E: true}}); err != nil {
			t.Fatal(err)
		}
		if err := Set(Rules{}); err != nil {
			t.Fatal(err)
		}
		if done != nil || running != nil {
			t.Fatal("hook still installed")
		}
	}
}
