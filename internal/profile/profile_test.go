package profile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"sk61/internal/auto"
	"sk61/internal/kb"
)

func TestDefaultsAreValidAndRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x", "config.json")
	c, err := Load(path) // no file yet
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil || !reflect.DeepEqual(c, again) {
		t.Fatalf("changed on disk: %v\n%+v\n%+v", err, c, again)
	}
	for _, p := range c.Profiles {
		if _, err := c.Reports(p.Slot); err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
	}
}

func TestDamagedFileIsKeptAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte("{nope"), 0o600)
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path + ".danificado"); string(b) != "{nope" {
		t.Error("damaged file was lost")
	}
}

func TestCheckRejects(t *testing.T) {
	for name, f := range map[string]func(*Config){
		"sem perfil":        func(c *Config) { c.Profiles = nil },
		"mesmo espaço":      func(c *Config) { c.Profiles[1].Slot = 0 },
		"espaço inválido":   func(c *Config) { c.Profiles[1].Slot = 4 },
		"função perigosa":   func(c *Config) { c.Profiles[1].Keys = map[int]string{15: "0a070002"} },
		"Fn não muda":       func(c *Config) { c.Profiles[1].Keys = map[int]string{kb.FnID: "02002900"} },
		"Fn no perfil 0":    func(c *Config) { c.Profiles[0].Fn = map[int]string{15: "02002900"} },
		"macro inexistente": func(c *Config) { c.Profiles[2].Keys = map[int]string{15: "macro:zzz"} },
		"cor inválida":      func(c *Config) { c.Profiles[1].Light.Colors = map[int]string{15: "red"} },
		"macro no Valorant": func(c *Config) {
			c.Profiles[1].Keys = map[int]string{15: "macro:" + c.Macros[0].ID}
		},
	} {
		c := Default()
		f(&c)
		if c.Check() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCheckRejectsNativeSnapTapInValorant(t *testing.T) {
	c := Default()
	c.Profiles[1].Magnet = &Magnet{Keys: map[int]KeyMagnet{29: {Mode: 7, Partner: 31}}}
	err := c.Check()
	if err == nil {
		t.Fatal("Valorant profile accepted native Snap Tap")
	}
	if err.Error() != "Snap Tap no teclado não é permitido em perfis do Valorant" {
		t.Errorf("error %q", err)
	}

	c.Profiles[1].Magnet = nil
	c.Profiles[2].Magnet = &Magnet{Keys: map[int]KeyMagnet{29: {Mode: 7, Partner: 31}}}
	if err := c.Check(); err != nil {
		t.Errorf("a profile outside Valorant refused Snap Tap: %v", err)
	}
}

func TestMagnetIsOmittedWhenNil(t *testing.T) {
	c := Default()
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "magnet") {
		t.Error("a profile without a magnet wrote one to the JSON")
	}
	c.Profiles[2].Magnet = &Magnet{Keys: map[int]KeyMagnet{29: {Press: 0.5, Partner: -1}}}
	raw, err = json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "magnet") {
		t.Error("a profile with a magnet did not store it")
	}
}

func TestReportsOnlyTouchTheirLayer(t *testing.T) {
	c := Default()
	c.Profiles[2].Keys = map[int]string{15: "macro:" + c.Macros[0].ID}
	r, err := c.Reports(2)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range r {
		if x[2] != 3 {
			t.Fatalf("report for layer %d: % x", x[2], x[:9])
		}
	}
	base, _ := c.Reports(0)
	for _, x := range base {
		if x[1] == 0x31 {
			t.Fatal("wrote Fn keys on the base layer")
		}
	}
}

func TestValorantHasNoRules(t *testing.T) {
	c := Default()
	p := &c.Profiles[1]
	p.Auto.Snap, p.Auto.Lock = auto.Last, []int{15}
	if !p.Protected() || !p.Rules().Empty() {
		t.Errorf("protected=%v rules=%+v", p.Protected(), p.Rules())
	}
	if !IsProtected("VALORANT-Win64-Shipping.exe") || IsProtected("cs2.exe") {
		t.Error("wrong protected games")
	}
}

func TestRules(t *testing.T) {
	c := Default()
	p := &c.Profiles[2]
	p.Auto = Auto{Snap: auto.Last, Pairs: [][2]int{{29, 31}}, Hold: map[int]int{28: 53}, HoldMs: 200, Lock: []int{44, 15}}
	p.Keys = map[int]string{15: "02002900"} // a changed key sends another code
	want := auto.Rules{Pairs: [][2]uint16{{0x1E, 0x20}}, Snap: auto.Last, Hold: map[uint16]uint16{0x3A: 0x1D},
		HoldAfter: 200e6, Lock: map[uint16]bool{0x2E: true}}
	if got := p.Rules(); !reflect.DeepEqual(got, want) {
		t.Errorf("\n got %+v\nwant %+v", got, want)
	}
}

func TestLight(t *testing.T) {
	l := Light{Effect: "static", Brightness: 50, Colors: map[int]string{15: "#ff8000"}}
	if c := l.build().Colors[15]; c != (kb.RGB{R: 127, G: 64}) {
		t.Errorf("half brightness: %+v", c)
	}
	many := Light{Effect: "breath", Brightness: 100, Speed: 3, Colors: map[int]string{}}
	for i, k := range kb.Keys {
		many.Colors[k.ID] = "#0000" + strings.Repeat(string("0123456789abcdef"[i%16]), 1) + string("0123456789abcdef"[i/16])
	}
	if n := len(many.build().Params); n > maxParams {
		t.Errorf("%d groups", n)
	}
}
