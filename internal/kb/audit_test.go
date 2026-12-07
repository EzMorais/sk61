package kb

import "testing"

func TestCheckReplyCatchesCorruption(t *testing.T) {
	r := SetLayer(2)[0]
	if err := checkReply(r); err != nil {
		t.Fatalf("sealed reply refused: %v", err)
	}
	r[20] ^= 0xFF
	if err := checkReply(r); err == nil {
		t.Error("corrupted reply accepted")
	}
}

func TestMacroKey(t *testing.T) {
	if got := MacroKey(3); got != 0x0A010003 {
		t.Errorf("MacroKey(3) = %08x, want 0a010003", got)
	}
}
