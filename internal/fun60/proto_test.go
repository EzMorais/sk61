package fun60

import (
	"encoding/binary"
	"fmt"
	"testing"

	"sk61/internal/kb"
	"sk61/internal/profile"
)

func hexPrefix(r []byte, n int) string {
	return fmt.Sprintf("%x", r[:n])
}

func TestChecksumVectors(t *testing.T) {
	for _, tc := range []struct {
		cmd  byte
		want byte
	}{{0xF7, 0x08}, {0x8F, 0x70}} {
		r := command()
		r[0] = tc.cmd
		finish7(r)
		if r[7] != tc.want {
			t.Errorf("0x%02X: checksum 0x%02X, want 0x%02X", tc.cmd, r[7], tc.want)
		}
	}
}

func TestSetProfileBytes(t *testing.T) {
	got := hexPrefix(setProfileCmd(2), 8)
	if want := "04020000000000f9"; got != want {
		t.Errorf("SET_PROFILE: %s, want %s", got, want)
	}
}

func TestKeyBytes(t *testing.T) {
	got := hexPrefix(keyCmd(1, 5, [4]byte{0, 0, 0x04, 0}), 12)
	if want := "0a010500000100ee00000400"; got != want {
		t.Errorf("matrix key: %s, want %s", got, want)
	}
}

func TestFnBytes(t *testing.T) {
	got := hexPrefix(fnCmd(2, 71, [4]byte{0, 0, 0x29, 0}), 12)
	if want := "10000247000000a600002900"; got != want {
		t.Errorf("Fn key: %s, want %s", got, want)
	}
}

func TestMacroBytes(t *testing.T) {
	m := profile.Macro{Repeat: kb.RepeatTimes, Times: 2, Steps: []profile.Step{
		{Hex: "02000400", Down: true, Delay: 20},
		{Hex: "02000500", Down: true, Delay: 300},
	}}
	pages, err := buildMacro(m, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 {
		t.Fatalf("%d pages, want 1", len(pages))
	}
	got := hexPrefix(pages[0], 16)
	// header, repetitions 2, short event 0x04 with a 20 ms wait, long event
	// 0x05 with a 300 ms wait.
	if want := "0b000038010000bb0200049405802c01"; got != want {
		t.Errorf("macro: %s, want %s", got, want)
	}
}

func TestMacroLongPages(t *testing.T) {
	var steps []profile.Step
	for range 63 {
		steps = append(steps, profile.Step{Hex: "02000400", Down: true, Delay: 200})
	}
	m := profile.Macro{Repeat: kb.RepeatHeld, Times: 1, Steps: steps}
	pages, err := buildMacro(m, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 5 {
		t.Fatalf("%d pages, want 5", len(pages))
	}
	if pages[3][4] != 0 || pages[4][4] != 1 {
		t.Errorf("last flags: page 3 %d, page 4 %d", pages[3][4], pages[4][4])
	}
	for i, page := range pages {
		if page[1] != 3 || page[2] != byte(i) || page[3] != 56 || len(page) != 64 {
			t.Errorf("page %d: % x", i, page[:8])
		}
	}
	if !profileConfigCheck(t, m) {
		return
	}
}

// profileConfigCheck makes sure a macro with 63 steps still passes Check.
func profileConfigCheck(t *testing.T, m profile.Macro) bool {
	t.Helper()
	c := profile.Default()
	c.Macros = []profile.Macro{m}
	if err := Check(&c); err != nil {
		t.Errorf("Check rejected a 63-step macro: %v", err)
		return false
	}
	return true
}

func TestLedParamBytes(t *testing.T) {
	l := ledParams{Mode: 13, Speed: 1, Brightness: 4, Option: 0x10, R: 0, G: 200, B: 200}
	got := hexPrefix(ledCmd(l), 9)
	if want := "070d01041000c8c846"; got != want {
		t.Errorf("SET_LEDPARAM: %s, want %s", got, want)
	}
}

func TestUserpicPages(t *testing.T) {
	colors := make([][3]byte, matrixPositions)
	colors[0] = [3]byte{1, 2, 3}
	pages := userpicPages(1, colors)
	if len(pages) != 7 {
		t.Fatalf("%d pages, want 7", len(pages))
	}
	for i, page := range pages {
		if len(page) != 64 || page[3] != byte(i) {
			t.Errorf("page %d: % x", i, page[:8])
		}
		if i < 6 && (page[4] != 56 || page[5] != 0) {
			t.Errorf("page %d size %d last %d, want 56 and 0", i, page[4], page[5])
		}
	}
	last := pages[6]
	if last[4] != 42 || last[5] != 1 {
		t.Errorf("last page size %d last %d, want 42 and 1", last[4], last[5])
	}
	if got := hexPrefix(pages[0], 9); got != "0c01ff00380000bb01" {
		t.Errorf("first page: %s", got)
	}
	if got := hexPrefix(last, 9); got != "0c01ff062a0100c200" {
		t.Errorf("last page: %s", got)
	}
}

func TestActionTranslation(t *testing.T) {
	cases := []struct {
		in   string
		want [4]byte
	}{
		{"02002900", [4]byte{0, 0, 0x29, 0}},       // key
		{"02000603", [4]byte{0, 0xE0, 0xE1, 0x06}}, // Ctrl+Shift+C
		{"02000004", [4]byte{0, 0, 0xE2, 0}},       // Alt alone
		{"02000000", [4]byte{0, 0, 0, 0}},          // disabled
		{"01010001", [4]byte{1, 0, 240, 0}},        // left click
		{"01010010", [4]byte{1, 0, 244, 0}},        // forward
		{"030000e9", [4]byte{3, 0, 0xE9, 0}},       // volume up
		{"03000183", [4]byte{3, 0, 0x83, 0x01}},    // media player
	}
	for _, tc := range cases {
		v, err := ParseAction(tc.in)
		if err != nil {
			t.Errorf("%s rejected: %v", tc.in, err)
			continue
		}
		got, err := encodeAction(v)
		if err != nil {
			t.Errorf("%s: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: % x, want % x", tc.in, got, tc.want)
		}
	}
	// Three modifier bits plus a key is four usages.
	for _, s := range []string{"02000607", "0200000f"} {
		if _, err := ParseAction(s); err == nil {
			t.Errorf("%s accepted, want an error", s)
		}
	}
	// Actions that belong to other keyboards.
	for _, s := range []string{"0a020002", "03000224", "03000225", "03000227", "0300022a", "0a060002"} {
		if _, err := ParseAction(s); err == nil {
			t.Errorf("%s accepted, want an error", s)
		}
	}
}

func TestGroupsAreAccepted(t *testing.T) {
	for _, g := range Groups {
		for _, a := range g.Actions {
			if _, err := ParseAction(a.Hex); err != nil {
				t.Errorf("%s/%s: %v", g.Name, a.Hex, err)
			}
		}
	}
}

func TestKeysTable(t *testing.T) {
	if len(Keys) != 61 {
		t.Errorf("%d keys, want 61", len(Keys))
	}
	ids, pos := map[int]bool{}, map[int]bool{}
	for _, k := range Keys {
		if ids[k.ID] {
			t.Errorf("duplicate ID %d", k.ID)
		}
		ids[k.ID] = true
		if k.Logic < 0 || k.Logic >= matrixPositions || pos[k.Logic] {
			t.Errorf("%s: position %d invalid or repeated", k.Name, k.Logic)
		}
		pos[k.Logic] = true
		if k.ID >= 1 && k.ID <= 12 {
			if k.Sub != fmt.Sprintf("F%d", k.ID) {
				t.Errorf("%s: sub %q", k.Name, k.Sub)
			}
		} else if k.Sub != subLabels[k.ID] {
			t.Errorf("%s: sub %q, want %q", k.Name, k.Sub, subLabels[k.ID])
		}
	}
	for id, x := range map[int]int{59: 578, 62: 651, 60: 724, 61: 797} {
		k := KeyByID(id)
		if k == nil || k.X != x || k.W != 69 || k.Y != 232 {
			t.Errorf("bottom row key %d: %+v", id, k)
		}
	}
	if KeyByID(9999) != nil {
		t.Error("KeyByID found an unknown key")
	}
}

func TestFactoryData(t *testing.T) {
	if factoryMatrix[fnPosition] != [4]byte{0x0A, 0x01, 0, 0} {
		t.Errorf("Fn position: % x", factoryMatrix[fnPosition])
	}
	if factoryFn[0] != factoryFn[1] {
		t.Error("Fn profiles 0 and 1 differ")
	}
	if factoryFn[0] == factoryFn[2] || factoryFn[2] != factoryFn[3] {
		t.Error("Fn profiles 2 and 3 do not follow the dump")
	}
}

func TestVersionPayloadDecoding(t *testing.T) {
	d := make([]byte, 64)
	d[0] = opGetVersion
	binary.LittleEndian.PutUint32(d[1:], 2464)
	binary.LittleEndian.PutUint16(d[7:], 0x0402)
	f := newFake()
	f.version = d
	i, err := readInfo(f)
	if err != nil {
		t.Fatal(err)
	}
	if i.Model != 2464 || i.Firmware != "4.02" {
		t.Errorf("%+v", i)
	}
}
