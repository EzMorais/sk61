package fun60

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"sk61/internal/profile"
)

// readOnlyPort is a real port whose set only accepts GET commands and
// SET_PROFILE, so a test can prove it never writes the keyboard settings.
type readOnlyPort struct{ port }

func (r readOnlyPort) set(cmd []byte) error {
	switch cmd[0] {
	case opGetVersion, opGetProfile, opGetLED, opGetMatrix, opGetUserpic, opGetFn,
		opGetMagnet, opGetPolling, opGetDebounce, opGetOptions, opGetFeatureList, opSetProfile:
		return r.port.set(cmd)
	}
	return fmt.Errorf("o teste não pode enviar o comando 0x%02X", cmd[0])
}

// TestWriteKeyboard stores the owner's profile 0 in the connected keyboard,
// as the app does, and reads the result back. It writes, so it needs its own
// gate: set FUN60WRITE=1 to run it.
func TestWriteKeyboard(t *testing.T) {
	if os.Getenv("FUN60WRITE") == "" {
		t.Skip("set FUN60WRITE=1 to write the connected keyboard")
	}
	d, err := open()
	if errors.Is(err, ErrBusy) || errors.Is(err, ErrAbsent) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	roaming, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(roaming, "SK61")
	c, err := profile.Load(filepath.Join(dir, "fun60pro.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := write(d, &c, 0, dir); err != nil {
		t.Fatal(err)
	}
	rep, err := d.get(opGetProfile)
	if err != nil {
		t.Fatal(err)
	}
	if rep[1] != 0 {
		t.Errorf("perfil ativo %d, want 0", rep[1])
	}
	light, err := readLight(d)
	if err != nil {
		t.Fatal(err)
	}
	p := c.Profile(0)
	want, _, err := buildLight(p.Light, 0)
	if err != nil {
		t.Fatal(err)
	}
	if light != want {
		t.Errorf("luz lida %+v, want %+v", light, want)
	}
}

// TestReadKeyboard reads the real keyboard and checks that the factory tables
// line up with what it reports. It writes nothing.
func TestReadKeyboard(t *testing.T) {
	if os.Getenv("FUN60") == "" {
		t.Skip("set FUN60=1 to read the connected keyboard")
	}
	d, err := open()
	if errors.Is(err, ErrBusy) || errors.Is(err, ErrAbsent) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	p := readOnlyPort{d}

	info, err := readInfo(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", info)

	matrix, err := readMatrix(p, 0)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := readFn(p, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := profile.Default()
	pl, err := desired(&c, c.Profile(0), 0)
	if err != nil {
		t.Fatal(err)
	}
	diffs := 0
	for pos := 0; pos < matrixPositions; pos++ {
		if matrix[pos] != pl.matrix[pos] {
			diffs++
			t.Logf("matriz %d: teclado % x, app % x", pos, matrix[pos], pl.matrix[pos])
		}
		if fn[pos] != pl.fn[pos] {
			diffs++
			t.Logf("Fn %d: teclado % x, app % x", pos, fn[pos], pl.fn[pos])
		}
	}
	if diffs != 0 {
		t.Errorf("%d posições diferentes: leitura ou tabelas de fábrica não batem", diffs)
	}
}

// TestReadOptionsKeyboard checks ReadOptions against the owner's keyboard
// answers. It only reads, plus SET_PROFILE, so it needs no write gate.
func TestReadOptionsKeyboard(t *testing.T) {
	if os.Getenv("FUN60") == "" {
		t.Skip("set FUN60=1 to read the connected keyboard")
	}
	d, err := open()
	if errors.Is(err, ErrBusy) || errors.Is(err, ErrAbsent) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	o, err := readOptions(readOnlyPort{d})
	if err != nil {
		t.Fatal(err)
	}
	if o.Polling != 8000 || o.Debounce != 0 || !o.AntiMistouch || o.RTStab != 0 || o.WASDSwap {
		t.Errorf("opções %+v, want polling 8000, debounce 0, antitoque ligado, RT Stab 0, WASD desligado", o)
	}
}

// TestReadMagnetKeyboard checks the magnetic read of the active profile
// against the owner's dump: Esc activates at 0.10 mm with Rapid Trigger, and A
// is Snap Tap with D. It only reads, plus SET_PROFILE.
func TestReadMagnetKeyboard(t *testing.T) {
	if os.Getenv("FUN60") == "" {
		t.Skip("set FUN60=1 to read the connected keyboard")
	}
	d, err := open()
	if errors.Is(err, ErrBusy) || errors.Is(err, ErrAbsent) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	m, err := readMagnet(readOnlyPort{d}, 0)
	if err != nil {
		t.Fatal(err)
	}
	esc := m.Keys[0]
	if math.Abs(esc.Press-0.10) > 0.005 {
		t.Errorf("Esc em %v mm, want 0,10 mm", esc.Press)
	}
	if !esc.RT {
		t.Error("Esc sem Rapid Trigger")
	}
	a := m.Keys[29]
	if a.Mode != 7 {
		t.Errorf("A no modo %d, want 7 (Snap Tap)", a.Mode)
	}
	if a.Partner != 31 {
		t.Errorf("A em par com %d, want 31 (D)", a.Partner)
	}
}
