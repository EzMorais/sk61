package fun60

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"sk61/internal/profile"
)

// readOnlyPort is a real port whose set only accepts GET commands, so a test
// can prove it never writes to the keyboard.
type readOnlyPort struct{ port }

func (r readOnlyPort) set(cmd []byte) error {
	switch cmd[0] {
	case opGetVersion, opGetProfile, opGetLED, opGetMatrix, opGetUserpic, opGetFn:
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
