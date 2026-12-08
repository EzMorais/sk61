// Package profile holds what the user sets up, and turns it into keyboard
// reports and automation rules.
package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"sk61/internal/auto"
	"sk61/internal/kb"
)

// Slots is how many profiles the keyboard stores. Slot 0 is the base layer.
const Slots = 4

const macroPrefix = "macro:"

type Config struct {
	Profiles []Profile `json:"profiles"`
	Macros   []Macro   `json:"macros"`
	// MacroSlots is the FUN60 keyboard space of each macro, by ID. Macros are
	// global there, so a space must not move when another macro is deleted.
	// The SK61 does not use it.
	MacroSlots map[string]int `json:"macroSlots,omitempty"`
	Dark       bool           `json:"dark"`
	Still      bool           `json:"still"` // no animations
	// Written lists the slots this app has stored in the keyboard. It only
	// switches to those by itself.
	Written []int `json:"written"`
}

// Profile maps are indexed by kb.Key.ID.
type Profile struct {
	Slot  int            `json:"slot"`
	Name  string         `json:"name"`
	Games []string       `json:"games"`
	Keys  map[int]string `json:"keys"` // a kb.Action value, or "macro:" and its ID
	Fn    map[int]string `json:"fn"`
	Light Light          `json:"light"`
	Auto  Auto           `json:"auto"`
	// Magnet holds the Hall-effect settings of a FUN60 profile. With nil the
	// app leaves the keyboard's magnetic settings alone. The SK61 ignores it.
	Magnet *Magnet `json:"magnet,omitempty"`
}

// KeyMagnet holds the Hall-effect settings of one key, in millimetres.
type KeyMagnet struct {
	Press      float64
	Release    float64
	RTPress    float64
	RTRelease  float64
	BottomDead float64
	TopDead    float64
	RT         bool
	Mode       byte
	Partner    int // app key ID of the Snap Tap partner, or -1
}

// Magnet is the magnetic state of the keys, indexed by app key ID.
type Magnet struct {
	Keys map[int]KeyMagnet
}

type Light struct {
	Effect     string         `json:"effect"` // static, breath, cycle, wave, off or a native effect name
	Colors     map[int]string `json:"colors"`
	Brightness int            `json:"brightness"`
	Speed      int            `json:"speed"` // 1 to 5
	// Color is the single colour of the native FUN60 effects.
	Color string `json:"color,omitempty"`
	// Dazzle turns on the rainbow colour cycle of the native effects.
	Dazzle bool `json:"dazzle,omitempty"`
	// Direction is the native effect direction, 0 to 3.
	Direction int `json:"direction,omitempty"`
}

type Auto struct {
	Snap     auto.Mode   `json:"snap"`
	Pairs    [][2]int    `json:"pairs"`
	StrafeMs int         `json:"strafeMs"`
	Hold     map[int]int `json:"hold"`
	HoldMs   int         `json:"holdMs"`
	Lock     []int       `json:"lock"`
}

type Macro struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Repeat kb.Repeat `json:"repeat"`
	Times  int       `json:"times"`
	Steps  []Step    `json:"steps"`
}

type Step struct {
	Hex   string `json:"hex"`
	Down  bool   `json:"down"`
	Delay int    `json:"delay"`
}

func paint(base string, over map[int]string) map[int]string {
	c := map[int]string{}
	for _, k := range kb.Keys {
		c[k.ID] = base
	}
	for id, v := range over {
		c[id] = v
	}
	return c
}

func Default() Config {
	const white, blue, red, violet, green = "#ffffff", "#2f7bff", "#ff3347", "#9a4dff", "#25e07a"
	wasd := func(c string) map[int]string { return map[int]string{16: c, 29: c, 30: c, 31: c} }
	val := wasd(white)
	for _, id := range []int{15, 17, 43, 44} {
		val[id] = red
	}
	mk := func(slot int, name, base string, over map[int]string, games ...string) Profile {
		return Profile{Slot: slot, Name: name, Games: append([]string{}, games...), Keys: map[int]string{}, Fn: map[int]string{},
			Light: Light{Effect: "static", Colors: paint(base, over), Brightness: 100, Speed: 3},
			Auto:  Auto{Pairs: [][2]int{{29, 31}}, Hold: map[int]int{}, HoldMs: 200, Lock: []int{}}}
	}
	c := Config{
		Profiles: []Profile{
			mk(0, "Padrão", white, nil),
			mk(1, "Valorant", blue, val, "valorant-win64-shipping.exe"),
			mk(2, "Testes offline", violet, wasd(green)),
		},
		Macros: []Macro{{ID: "copiar", Name: "Copiar", Repeat: kb.RepeatTimes, Times: 1, Steps: []Step{
			{"02000001", true, 20}, {"02000600", true, 20}, {"02000600", false, 20}, {"02000001", false, 20},
		}}},
	}
	c.Profiles[1].Keys[54] = "02000000"
	c.Profiles[2].Keys[54] = "02000000"
	return c
}

// Load reads the configuration. A missing file gives the defaults. A damaged
// one does too, and is kept beside the new one.
func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(raw, &c); err == nil && c.Check() == nil {
		return c, nil
	}
	return Default(), os.Rename(path, path+".danificado")
}

// Save replaces the file in one step, so a crash never leaves half of it.
func (c Config) Save(path string) error {
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// IsProtected reports whether a program belongs to a game where automations
// and macros must stay off.
func IsProtected(exe string) bool {
	return strings.HasPrefix(strings.ToLower(exe), "valorant")
}

func (p *Profile) Protected() bool { return slices.ContainsFunc(p.Games, IsProtected) }

func (c *Config) macro(action string) *Macro {
	id, ok := strings.CutPrefix(action, macroPrefix)
	for i := range c.Macros {
		if ok && c.Macros[i].ID == id {
			return &c.Macros[i]
		}
	}
	return nil
}

func (c *Config) Profile(slot int) *Profile {
	for i := range c.Profiles {
		if c.Profiles[i].Slot == slot {
			return &c.Profiles[i]
		}
	}
	return nil
}

func (c *Config) checkKeys(p *Profile, keys map[int]string) error {
	for id, a := range keys {
		if id == kb.FnID || kb.KeyByID(id) == nil {
			return fmt.Errorf("%s: a tecla %d não pode ser alterada", p.Name, id)
		}
		if strings.HasPrefix(a, macroPrefix) {
			if c.macro(a) == nil {
				return fmt.Errorf("%s: macro apagada em uso", p.Name)
			}
			if p.Protected() {
				return fmt.Errorf("%s: macros não são permitidas neste jogo", p.Name)
			}
		} else if _, err := kb.ParseAction(a); err != nil {
			return fmt.Errorf("%s: %w", p.Name, err)
		}
	}
	return nil
}

// Check finds anything that must not reach the keyboard.
func (c *Config) Check() error {
	if c.Profile(0) == nil {
		return errors.New("falta o perfil base")
	}
	used := map[int]bool{}
	for i := range c.Profiles {
		p := &c.Profiles[i]
		if p.Slot < 0 || p.Slot >= Slots || used[p.Slot] {
			return fmt.Errorf("%s: espaço %d inválido ou repetido", p.Name, p.Slot)
		}
		used[p.Slot] = true
		if p.Slot == 0 && len(p.Fn) > 0 {
			return fmt.Errorf("%s: o perfil base não permite mudar o Fn", p.Name)
		}
		if err := errors.Join(c.checkKeys(p, p.Keys), c.checkKeys(p, p.Fn)); err != nil {
			return err
		}
		if p.Protected() && p.Magnet != nil {
			for _, k := range p.Magnet.Keys {
				if k.Mode == 7 {
					return errors.New("Snap Tap no teclado não é permitido em perfis do Valorant")
				}
			}
		}
		for id, v := range p.Light.Colors {
			if _, err := rgb(v); err != nil || kb.KeyByID(id) == nil {
				return fmt.Errorf("%s: cor inválida na tecla %d", p.Name, id)
			}
		}
	}
	for _, m := range c.Macros {
		if len(m.Steps) > kb.MaxSteps {
			return fmt.Errorf("%s: o limite é de %d ações", m.Name, kb.MaxSteps)
		}
		if _, err := m.build(); err != nil {
			return fmt.Errorf("%s: %w", m.Name, err)
		}
	}
	return nil
}

func rgb(s string) (kb.RGB, error) {
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 24)
	if err != nil || len(s) != 7 {
		return kb.RGB{}, fmt.Errorf("cor inválida: %q", s)
	}
	return kb.RGB{R: byte(v >> 16), G: byte(v >> 8), B: byte(v)}, nil
}

func (m Macro) build() (kb.Macro, error) {
	out := kb.Macro{Repeat: m.Repeat, Times: byte(min(max(m.Times, 1), 255))}
	if m.Repeat < kb.RepeatTimes || m.Repeat > kb.RepeatToggle {
		return out, errors.New("repetição inválida")
	}
	for _, s := range m.Steps {
		v, err := kb.ParseAction(s.Hex)
		if err != nil {
			return out, err
		}
		step := kb.Step{Key: byte(v >> 8), Mod: byte(v), Down: s.Down, Delay: uint16(min(max(s.Delay, 0), 60000))}
		switch v >> 16 {
		case 0x0200:
		case 0x0101:
			step.Key, step.Mod, step.Mouse = byte(v), 0, true
		default:
			return out, errors.New("macros só aceitam teclas e botões do mouse")
		}
		out.Steps = append(out.Steps, step)
	}
	return out, nil
}

// maxParams is the most color groups seen in an effect that keyboards run.
const maxParams = 17

func all() []int {
	ids := make([]int, len(kb.Keys))
	for i, k := range kb.Keys {
		ids[i] = k.ID
	}
	return ids
}

func hue(deg int) kb.RGB {
	deg %= 360
	ramp := func(d int) byte {
		d = (d + 360) % 360
		switch {
		case d < 60:
			return byte(d * 255 / 60)
		case d < 180:
			return 255
		case d < 240:
			return byte((240 - d) * 255 / 60)
		}
		return 0
	}
	return kb.RGB{R: ramp(deg + 120), G: ramp(deg), B: ramp(deg - 120)}
}

func (l Light) build() kb.Light {
	dim := func(c kb.RGB) kb.RGB {
		f := func(v byte) byte { return byte(int(v) * min(max(l.Brightness, 0), 100) / 100) }
		return kb.RGB{R: f(c.R), G: f(c.G), B: f(c.B)}
	}
	colors := map[int]kb.RGB{}
	for _, k := range kb.Keys {
		if c, err := rgb(l.Colors[k.ID]); err == nil && l.Effect != "off" {
			colors[k.ID] = dim(c)
		}
	}
	// Higher counts are slower.
	speed := 120 / min(max(l.Speed, 1), 5)
	out := kb.Light{Frames: []kb.Frame{{Count: 1, Keys: all()}}}
	switch l.Effect {
	case "breath":
		groups := map[kb.RGB]int{}
		for _, k := range kb.Keys {
			c, ok := colors[k.ID]
			if !ok {
				continue
			}
			i, seen := groups[c]
			if !seen {
				if i = len(out.Params); i == maxParams {
					i--
				} else {
					out.Params = append(out.Params, kb.Param{Kind: kb.Breathing, Color: c, Speed: max(speed/3, 8), Stay: 5})
				}
				groups[c] = i
			}
			out.Params[i].Keys = append(out.Params[i].Keys, k.ID)
		}
		if len(out.Params) > 0 {
			return out
		}
	case "cycle":
		out.Params = []kb.Param{{Kind: kb.Spectrum, Color: dim(hue(0)), Speed: speed, Keys: all()}}
		return out
	case "wave":
		const columns = 12
		for i := range columns {
			out.Params = append(out.Params, kb.Param{Kind: kb.Spectrum, Color: dim(hue(i * 360 / columns)), Speed: speed})
		}
		for _, k := range kb.Keys {
			i := (k.X + k.W/2) * columns / 867
			out.Params[i].Keys = append(out.Params[i].Keys, k.ID)
		}
		return out
	}
	return kb.Light{Colors: colors}
}

// Reports are what to send to store a profile in the keyboard and turn it on.
func (c *Config) Reports(slot int) ([][]byte, error) {
	if err := c.Check(); err != nil {
		return nil, err
	}
	p := c.Profile(slot)
	if p == nil {
		return nil, errors.New("perfil não encontrado")
	}
	layer := byte(slot + 1)
	var macros []kb.Macro
	index := map[string]int{}
	values := func(keys map[int]string) (map[int]uint32, error) {
		out := map[int]uint32{}
		// In table order, so the same profile always gives the same reports.
		for _, k := range kb.Keys {
			a, ok := keys[k.ID]
			if !ok {
				continue
			}
			m := c.macro(a)
			if m == nil {
				v, err := kb.ParseAction(a)
				if err != nil {
					return nil, err
				}
				out[k.Logic] = v
				continue
			}
			if len(m.Steps) == 0 {
				return nil, fmt.Errorf("a macro %q está vazia", m.Name)
			}
			i, ok := index[m.ID]
			if !ok {
				built, err := m.build()
				if err != nil {
					return nil, err
				}
				i = len(macros)
				index[m.ID], macros = i, append(macros, built)
			}
			out[k.Logic] = kb.MacroKey(i)
		}
		return out, nil
	}
	keys, err := values(p.Keys)
	if err != nil {
		return nil, err
	}
	fn, err := values(p.Fn)
	if err != nil {
		return nil, err
	}
	out := kb.SetLight(layer, p.Light.build())
	out = append(out, kb.SetMacros(layer, macros)...)
	out = append(out, kb.SetKeys(layer, keys, false)...)
	if slot > 0 {
		out = append(out, kb.SetKeys(layer, fn, true)...)
	}
	return append(out, kb.SetLayer(layer)...), nil
}

// Restore gives a slot back its factory keys, removes its macros and turns its
// light white. With no light stored the keyboard could stay dark.
func Restore(slot int) [][]byte {
	layer := byte(slot + 1)
	white := Light{Effect: "static", Brightness: 100, Colors: paint("#ffffff", nil)}
	out := kb.SetLight(layer, white.build())
	out = append(out, kb.SetMacros(layer, nil)...)
	out = append(out, kb.SetKeys(layer, nil, false)...)
	if slot > 0 {
		out = append(out, kb.SetKeys(layer, nil, true)...)
	}
	return append(out, kb.SetLayer(layer)...)
}

// Rules are the profile's automations. Keys that were changed on the keyboard
// are left out: Windows gets another code from them.
func (p *Profile) Rules() auto.Rules {
	if p.Protected() {
		return auto.Rules{}
	}
	scan := func(id int) uint16 {
		if k := kb.KeyByID(id); k != nil && p.Keys[id] == "" {
			return k.Scan
		}
		return 0
	}
	a := p.Auto
	r := auto.Rules{Snap: a.Snap, Strafe: time.Duration(min(max(a.StrafeMs, 0), 500)) * time.Millisecond,
		HoldAfter: time.Duration(min(max(a.HoldMs, 50), 2000)) * time.Millisecond}
	if a.Snap != auto.Both || a.StrafeMs > 0 {
		for _, x := range a.Pairs {
			if one, two := scan(x[0]), scan(x[1]); one != 0 && two != 0 && one != two {
				r.Pairs = append(r.Pairs, [2]uint16{one, two})
			}
		}
	}
	for id, to := range a.Hold {
		if k := kb.KeyByID(to); scan(id) != 0 && k != nil && k.Scan != 0 {
			if r.Hold == nil {
				r.Hold = map[uint16]uint16{}
			}
			r.Hold[scan(id)] = k.Scan
		}
	}
	for _, id := range a.Lock {
		if s := scan(id); s != 0 {
			if r.Lock == nil {
				r.Lock = map[uint16]bool{}
			}
			r.Lock[s] = true
		}
	}
	return r
}
