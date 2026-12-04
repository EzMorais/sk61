package kb

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

// testdata/gk6x.json holds the reports the GK6X project sends for the same
// commands. It was recorded by running GK6X against a fake HID stream.
func reference(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile("testdata/gk6x.json")
	if err != nil {
		t.Fatal(err)
	}
	var ref map[string][]string
	if err := json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	return ref
}

func TestReportsMatchGK6X(t *testing.T) {
	keys := map[int]uint32{62: 0x02000001, 5: 0x02000000}
	macros := []Macro{
		{Repeat: RepeatTimes, Times: 1, Steps: []Step{
			{Mod: 1, Down: true, Delay: 20}, {Key: 6, Down: true, Delay: 20},
			{Key: 6, Delay: 300}, {Mod: 1, Delay: 20},
		}},
		{Repeat: RepeatHeld, Times: 1, Steps: []Step{
			{Key: 1, Mouse: true, Down: true, Delay: 30}, {Key: 1, Mouse: true, Delay: 30},
		}},
	}
	static := Light{Colors: map[int]RGB{15: {0xFF, 0x4D, 0x5E}, 62: {3, 2, 1}}}
	dynamic := Light{
		Frames: []Frame{{Count: 1, Keys: []int{0, 15}}, {Count: 2, Keys: []int{62}}},
		Params: []Param{
			{Kind: Breathing, Color: RGB{0x40, 0x80, 0xFF}, Speed: 5, Stay: 7, Keys: []int{0, 15}},
			{Kind: Spectrum, Color: RGB{0x33, 0x22, 0x11}, Speed: 9, Keys: []int{62}},
		},
	}
	cases := map[string][][]byte{
		"setLayer3":    SetLayer(3),
		"keys":         SetKeys(4, keys, false),
		"fnKeys":       SetKeys(4, keys, true),
		"noMacros":     SetMacros(2, nil),
		"macros":       SetMacros(2, macros),
		"light":        SetLight(2, static),
		"lightDynamic": SetLight(2, dynamic),
	}
	ref := reference(t)
	for name, got := range cases {
		want := ref[name]
		if len(want) == 0 {
			t.Fatalf("%s: no reference", name)
		}
		if len(got) != len(want) {
			t.Errorf("%s: %d reports, want %d", name, len(got), len(want))
			continue
		}
		for i := range got {
			if h := hex.EncodeToString(got[i]); h != want[i] {
				t.Errorf("%s report %d:\n got %s\nwant %s", name, i, h, want[i])
				break
			}
		}
	}
}

func TestParseActionOnlyAcceptsKnownValues(t *testing.T) {
	ok := []string{"02002900", "02000601", "0200000f", "02000000", "01010001", "030000e9", "0a020002"}
	for _, s := range ok {
		if _, err := ParseAction(s); err != nil {
			t.Errorf("%s rejected: %v", s, err)
		}
	}
	// 0a0700xx can lock the keyboard until it is replugged.
	for _, s := range []string{"0a070002", "0a010001", "ffffffff", "", "xyz", "0202002900", "0200ff00"} {
		if _, err := ParseAction(s); err == nil {
			t.Errorf("%s accepted", s)
		}
	}
}

func TestKeyTableIsConsistent(t *testing.T) {
	ids, logic, scans := map[int]bool{}, map[int]bool{}, map[uint16]bool{}
	for _, k := range Keys {
		if ids[k.ID] || logic[k.Logic] || (k.Scan != 0 && scans[k.Scan]) {
			t.Errorf("duplicate: %+v", k)
		}
		ids[k.ID], logic[k.Logic], scans[k.Scan] = true, true, true
		if k.Logic < 0 || k.Logic >= LogicCodes {
			t.Errorf("%s: logic code %d out of range", k.Name, k.Logic)
		}
	}
	if len(Keys) != 61 {
		t.Errorf("%d keys, want 61", len(Keys))
	}
}
