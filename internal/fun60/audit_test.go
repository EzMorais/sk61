package fun60

import (
	"testing"

	"sk61/internal/kb"
	"sk61/internal/profile"
)

// These tests pin behavior the mutation audit found unguarded.

func TestMacroDelayZeroUsesLongForm(t *testing.T) {
	m := profile.Macro{ID: "z", Name: "z", Repeat: kb.RepeatTimes, Times: 1, Steps: []profile.Step{
		{Hex: "02000400", Down: true, Delay: 0}, {Hex: "02000400", Down: false, Delay: 127}, {Hex: "02000400", Down: true, Delay: 128},
	}}
	pages, err := buildMacro(m, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := pages[0][8 : 8+2+4+2+4]
	want := []byte{1, 0, 0x04, 0x80, 0, 0, 0x04, 127, 0x04, 0x80, 128, 0}
	if string(got) != string(want) {
		t.Errorf("macro bytes % x, want % x", got, want)
	}
}

func TestMacroKinds(t *testing.T) {
	for r, want := range map[kb.Repeat]byte{kb.RepeatTimes: 0, kb.RepeatToggle: 1, kb.RepeatHeld: 2} {
		if got, err := macroKind(r); err != nil || got != want {
			t.Errorf("repeat %d: kind %d (%v), want %d", r, got, err, want)
		}
	}
	if _, err := macroKind(0); err == nil {
		t.Error("repeat 0 accepted")
	}
}

func light(effect string, brightness, speed int, colors map[int]string) profile.Light {
	return profile.Light{Effect: effect, Brightness: brightness, Speed: speed, Colors: colors}
}

func TestLightModes(t *testing.T) {
	red := map[int]string{0: "#ff0000", 1: "#ff0000", 2: "#00ff00"}
	for _, x := range []struct {
		effect string
		slot   int
		want   ledParams
	}{
		{"off", 0, ledParams{Mode: 0}},
		{"breath", 0, ledParams{Mode: 2, Option: 7, R: 0xFF}},
		{"cycle", 0, ledParams{Mode: 3, Option: 8}},
		{"wave", 0, ledParams{Mode: 4, Option: 8}},
		{"static", 2, ledParams{Mode: 13, Option: 2 << 4, G: 200, B: 200}},
	} {
		got, _, err := buildLight(light(x.effect, 100, 5, red), x.slot)
		if err != nil {
			t.Fatal(err)
		}
		got.Speed, got.Brightness = 0, 0
		if got != x.want {
			t.Errorf("%s: %+v, want %+v", x.effect, got, x.want)
		}
	}
}

func TestLightBrightnessAndSpeed(t *testing.T) {
	for b, want := range map[int]byte{10: 1, 30: 1, 40: 2, 60: 2, 70: 3, 90: 4, 100: 4} {
		got, _, _ := buildLight(light("static", b, 3, nil), 0)
		if got.Brightness != want {
			t.Errorf("brightness %d%%: %d, want %d", b, got.Brightness, want)
		}
	}
	for s, want := range map[int]byte{1: 4, 3: 2, 5: 0} {
		got, _, _ := buildLight(light("wave", 100, s, nil), 0)
		if got.Speed != want {
			t.Errorf("speed %d: byte %d, want %d", s, got.Speed, want)
		}
	}
}

func TestBreathWhiteUsesOfficialQuirk(t *testing.T) {
	got, _, _ := buildLight(light("breath", 100, 3, map[int]string{0: "#ffffff"}), 0)
	if got.R != 0xFA || got.G != 0xFF || got.B != 0xFA {
		t.Errorf("white sent as %02x%02x%02x, want FAFFFA", got.R, got.G, got.B)
	}
}

func TestSlotRange(t *testing.T) {
	c := profile.Default()
	for _, slot := range []int{-1, profile.Slots} {
		if err := write(newFake(), &c, slot, t.TempDir()); err == nil {
			t.Errorf("write accepted slot %d", slot)
		}
		if err := restore(newFake(), slot, t.TempDir()); err == nil {
			t.Errorf("restore accepted slot %d", slot)
		}
	}
}

func tap(id, name, hex string) profile.Macro {
	return profile.Macro{ID: id, Name: name, Repeat: kb.RepeatTimes, Times: 1,
		Steps: []profile.Step{{Hex: hex, Down: true, Delay: 20}, {Hex: hex, Down: false, Delay: 20}}}
}

// FUN60 macros are global. A macro written for one profile must keep its
// keyboard slot when other macros are deleted or added, or the keys of
// profiles already on the keyboard would run another macro.
func TestMacroSlotsStayWithTheirMacro(t *testing.T) {
	f, dir := newFake(), t.TempDir()
	c := profile.Default()
	c.Macros = []profile.Macro{tap("a", "A", "02000400"), tap("b", "B", "02000500")}
	c.Profiles[2].Keys[29] = "macro:b"
	if err := write(f, &c, 2, dir); err != nil {
		t.Fatal(err)
	}
	slotB := int(f.matrix[matrixPos[29]][2])
	bytesB := string(f.macro[slotB])

	// The owner deletes A and creates C, then writes another profile with C.
	c.Macros = []profile.Macro{c.Macros[1], tap("c", "C", "02000600")}
	c.Profiles[0].Keys[30] = "macro:c"
	if err := write(f, &c, 0, dir); err != nil {
		t.Fatal(err)
	}
	if string(f.macro[slotB]) != bytesB {
		t.Errorf("macro C overwrote slot %d, which profile 2 uses for B", slotB)
	}
}
