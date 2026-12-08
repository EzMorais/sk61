package fun60

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"sk61/internal/profile"
)

func TestMain(m *testing.M) {
	pauseDelay = 0
	os.Exit(m.Run())
}

// fake is an in-memory FUN60. It speaks the same port interface as the real
// device and keeps the state writeBackup expects.
type fake struct {
	matrix  [][4]byte
	fn      [][4]byte
	colors  [][3]byte
	light   ledParams
	profile int
	version []byte
	macro   map[int][]byte
	userpic []byte
	order   []string
	bend    bool // makes the matrix read back different from what was written

	// Magnetic tables and keyboard options are per profile: they follow the
	// active profile, like the real keyboard.
	magnets  []map[byte][]byte
	polling  int
	debounce int
	opts     [5]byte
	raw      map[byte][]byte // exact replies, when a test loads real answers
	commits  []byte          // commit byte of each SET_MULTI_MAGNETISM
	probes   []byte          // commands sent by the calibration and monitor steps
	reports  []byte          // enable byte of each SET_MAGNETISM_REPORT
	bendMag  byte            // when set, this sub reads back changed by one
}

func newFake() *fake { return newFakeFor(0) }

func newFakeFor(slot int) *fake {
	f := &fake{
		matrix:  make([][4]byte, matrixPositions),
		fn:      make([][4]byte, matrixPositions),
		colors:  make([][3]byte, matrixPositions),
		macro:   map[int][]byte{},
		magnets: newMagnetTables(),
		bendMag: 0xEE,
	}
	copy(f.matrix, factoryMatrix[:])
	copy(f.fn, factoryFn[slot][:])
	f.profile = slot
	return f
}

func (f *fake) getVersion() []byte {
	if f.version != nil {
		return f.version
	}
	d := make([]byte, 64)
	d[0] = opGetVersion
	binary.LittleEndian.PutUint32(d[1:], 2600)
	binary.LittleEndian.PutUint16(d[7:], 0x0402)
	return d
}

func (f *fake) set(r []byte) error {
	switch r[0] {
	case opSetProfile:
		f.profile = int(r[1])
		f.order = append(f.order, "profile")
	case opSetMatrix:
		f.matrix[r[2]] = [4]byte{r[8], r[9], r[10], r[11]}
		f.order = append(f.order, "key")
	case opSetFn:
		f.fn[r[3]] = [4]byte{r[8], r[9], r[10], r[11]}
		f.order = append(f.order, "fn")
	case opSetMacro:
		f.order = append(f.order, "macro")
		id, page := int(r[1]), int(r[2])
		buf := f.macro[id]
		if len(buf) < (page+1)*pageSize {
			buf = append(buf, make([]byte, (page+1)*pageSize-len(buf))...)
		}
		copy(buf[page*pageSize:], r[8:64])
		f.macro[id] = buf
	case opSetUserpic:
		f.order = append(f.order, "colors")
		page := int(r[3])
		if len(f.userpic) < (page+1)*pageSize {
			f.userpic = append(f.userpic, make([]byte, (page+1)*pageSize-len(f.userpic))...)
		}
		copy(f.userpic[page*pageSize:], r[8:8+int(r[4])])
		if r[5] == 1 {
			for i := range f.colors {
				copy(f.colors[i][:], f.userpic[i*3:i*3+3])
			}
		}
	case opSetLED:
		f.light = ledParams{Mode: r[1], Speed: r[2], Brightness: r[3], Option: r[4], R: r[5], G: r[6], B: r[7]}
		f.order = append(f.order, "light")
	case opSetMagnet:
		f.setMagnet(r[1], int(r[3]), r[8:])
		f.order = append(f.order, "magnet")
		f.commits = append(f.commits, r[4])
	case opSetPolling:
		f.polling = int(r[1])
		f.order = append(f.order, "polling")
	case opSetDebounce:
		f.debounce = int(r[1])
		f.order = append(f.order, "debounce")
	case opSetOptions:
		copy(f.opts[:], r[1:6])
		f.order = append(f.order, "options")
	case opSetMagnetReport, opCalibMin, opCalibMax:
		f.probes = append(f.probes, r[0])
		if r[0] == opSetMagnetReport {
			f.reports = append(f.reports, r[1])
		}
		f.order = append(f.order, "probe")
	default:
		return errors.New("comando inesperado")
	}
	return nil
}

func (f *fake) get(cmd byte, args ...byte) ([]byte, error) {
	if f.raw != nil {
		if d, ok := f.raw[cmd]; ok {
			return d, nil
		}
	}
	switch cmd {
	case opGetVersion:
		return f.getVersion(), nil
	case opGetProfile:
		d := make([]byte, 64)
		d[0], d[1] = opGetProfile, byte(f.profile)
		return d, nil
	case opGetMagnet:
		return f.magnetPage(args[0], int(args[2])), nil
	case opGetPolling:
		d := make([]byte, 64)
		d[0], d[1] = opGetPolling, byte(f.polling)
		return d, nil
	case opGetDebounce:
		d := make([]byte, 64)
		d[0], d[1] = opGetDebounce, byte(f.debounce)
		return d, nil
	case opGetOptions:
		d := make([]byte, 64)
		d[0] = opGetOptions
		copy(d[1:], f.opts[:])
		return d, nil
	case opGetFeatureList:
		d := make([]byte, 64)
		d[0] = opGetFeatureList
		return d, nil
	case opGetMatrix:
		page := int(args[2])
		return f.tableBytes(f.matrix, page, f.bend && page == 0), nil
	case opGetFn:
		page := int(args[3])
		return f.tableBytes(f.fn, page, false), nil
	case opGetLED:
		l := f.light
		d := make([]byte, 64)
		d[0] = opGetLED
		copy(d[1:], []byte{l.Mode, l.Speed, l.Brightness, l.Option, l.R, l.G, l.B})
		return d, nil
	case opGetUserpic:
		block := int(args[2])
		return f.colorBytes(block), nil
	}
	return nil, errors.New("comando inesperado")
}

// tableBytes answers GET_KEYMATRIX and GET_FN: 64 raw bytes, no echo.
func (f *fake) tableBytes(table [][4]byte, page int, bend bool) []byte {
	out := make([]byte, 64)
	start := page * 64
	for i := range out {
		at := start + i
		if pos := at / 4; pos < matrixPositions {
			out[i] = table[pos][at%4]
		}
	}
	if bend {
		out[4] ^= 0x01 // the type byte of matrix position 1, the Esc key
	}
	return out
}

func (f *fake) colorBytes(block int) []byte {
	out := make([]byte, 64)
	start := block * 64
	for i := range out {
		at := start + i
		if pos := at / 3; pos < matrixPositions {
			out[i] = f.colors[pos][at%3]
		}
	}
	return out
}

func (f *fake) count(kind string) int {
	n := 0
	for _, s := range f.order {
		if s == kind {
			n++
		}
	}
	return n
}

func TestWriteCreatesBackupOnceAndOnlyChangedKeys(t *testing.T) {
	dir := t.TempDir()
	f := newFake()
	c := profile.Default()

	// The default profile 1 silences the Windows key (ID 54) and leaves every
	// other key at its factory value.
	if err := write(f, &c, 1, dir); err != nil {
		t.Fatal(err)
	}
	if f.count("key") != 1 {
		t.Errorf("%d key writes, want 1", f.count("key"))
	}
	path := backupPath(dir, 1)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := loadBackup(path)
	if err != nil {
		t.Fatal(err)
	}
	if b.Slot != 1 || len(b.Matrix) != matrixPositions || len(b.Colors) != matrixPositions {
		t.Errorf("backup shape: %+v", b)
	}
	if b.Matrix[8] != f.matrix[8] {
		t.Error("backup does not hold what the keyboard had")
	}

	// A second write must not replace the backup.
	c.Profiles[1].Keys[15] = "02000600"
	if err := write(f, &c, 1, dir); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Error("the backup was rewritten")
	}
}

func TestWriteOrder(t *testing.T) {
	dir := t.TempDir()
	f := newFake()
	c := profile.Default()
	c.Profiles[2].Keys[15] = "02000600"
	c.Profiles[2].Keys[16] = "macro:copiar"
	if err := write(f, &c, 2, dir); err != nil {
		t.Fatal(err)
	}
	first := func(kind string) int {
		for i, s := range f.order {
			if s == kind {
				return i
			}
		}
		return -1
	}
	p, key, macro, colors, light := first("profile"), first("key"), first("macro"), first("colors"), first("light")
	if p < 0 || key < 0 || macro < 0 || colors < 0 || light < 0 {
		t.Fatalf("missing step: %v", f.order)
	}
	if !(p < key && key < macro && macro < colors && colors < light) {
		t.Errorf("order: %v", f.order)
	}
	if _, ok := f.macro[0]; !ok {
		t.Error("the used macro was not written")
	}
}

func TestWriteFailsWhenReadBackDiffers(t *testing.T) {
	dir := t.TempDir()
	f := newFake()
	f.bend = true
	c := profile.Default()
	if err := write(f, &c, 1, dir); err == nil {
		t.Fatal("write succeeded with a wrong read-back")
	}
}

func TestRestoreUsesBackup(t *testing.T) {
	dir := t.TempDir()
	f := newFake()
	c := profile.Default()
	c.Profiles[1].Keys[15] = "02000600"
	if err := write(f, &c, 1, dir); err != nil {
		t.Fatal(err)
	}
	b, err := loadBackup(backupPath(dir, 1))
	if err != nil {
		t.Fatal(err)
	}
	// Wreck a key after writing, then restore.
	f.matrix[8] = [4]byte{9, 9, 9, 9}
	if err := restore(f, 1, dir); err != nil {
		t.Fatal(err)
	}
	if f.matrix[8] != b.Matrix[8] {
		t.Errorf("restored % x, want % x", f.matrix[8], b.Matrix[8])
	}
	if f.light != b.Light {
		t.Errorf("restored light %+v, want %+v", f.light, b.Light)
	}
}

func TestRestoreWithoutBackupWritesFactory(t *testing.T) {
	dir := t.TempDir()
	f := newFakeFor(2)
	f.matrix[8] = [4]byte{9, 9, 9, 9}
	f.fn[7] = [4]byte{9, 9, 9, 9}
	if err := restore(f, 2, dir); err != nil {
		t.Fatal(err)
	}
	q := KeyByID(15)
	if f.matrix[q.Logic] != factoryMatrix[q.Logic] {
		t.Errorf("key %s: % x, want factory % x", q.Name, f.matrix[q.Logic], factoryMatrix[q.Logic])
	}
	for _, k := range Keys {
		if k.Hex == "" || k.Logic == fnPosition {
			continue
		}
		if f.fn[k.Logic] != factoryFn[2][k.Logic] {
			t.Errorf("Fn at %s: % x, want factory % x", k.Name, f.fn[k.Logic], factoryFn[2][k.Logic])
		}
	}
	if f.light.Mode != 1 {
		t.Errorf("light mode %d, want 1", f.light.Mode)
	}
}

func TestWriteWithoutChangesSendsNoKeys(t *testing.T) {
	dir := t.TempDir()
	f := newFakeFor(2)
	c := profile.Default()
	c.Profiles[2].Keys = map[int]string{}
	c.Profiles[2].Fn = map[int]string{}
	if err := write(f, &c, 2, dir); err != nil {
		t.Fatal(err)
	}
	if n := f.count("key"); n != 0 {
		t.Errorf("%d matrix keys written, want 0", n)
	}
	if n := f.count("fn"); n != 0 {
		t.Errorf("%d Fn keys written, want 0", n)
	}
	if f.fn[7] != factoryFn[2][7] {
		t.Errorf("Fn changed to % x", f.fn[7])
	}
}

func TestWriteDefaultProfileSendsNoKeys(t *testing.T) {
	dir := t.TempDir()
	f := newFakeFor(0)
	c := profile.Default()
	if err := write(f, &c, 0, dir); err != nil {
		t.Fatal(err)
	}
	if n := f.count("key"); n != 0 {
		t.Errorf("%d matrix keys written, want 0", n)
	}
	if n := f.count("fn"); n != 0 {
		t.Errorf("%d Fn keys written, want 0", n)
	}
	if f.count("profile") != 1 || f.count("colors") != 7 || f.count("light") != 1 {
		t.Errorf("profile/colors/light counts: %v", f.order)
	}
}

func TestWriteSendsOnlyTheChangedKey(t *testing.T) {
	dir := t.TempDir()
	f := newFakeFor(2)
	c := profile.Default()
	c.Profiles[2].Keys = map[int]string{29: "02000600"} // A becomes C
	c.Profiles[2].Fn = map[int]string{}
	if err := write(f, &c, 2, dir); err != nil {
		t.Fatal(err)
	}
	if n := f.count("key"); n != 1 {
		t.Errorf("%d matrix keys written, want 1", n)
	}
	if n := f.count("fn"); n != 0 {
		t.Errorf("%d Fn keys written, want 0", n)
	}
	if f.matrix[9] != [4]byte{0, 0, 6, 0} {
		t.Errorf("A is % x", f.matrix[9])
	}
}

func TestWriteRestoresFactoryFnForProfile(t *testing.T) {
	dir := t.TempDir()
	f := newFakeFor(2)
	c := profile.Default()
	c.Profiles[2].Keys = map[int]string{}
	// First the app changes F1 on the Fn layer, then it removes the change.
	c.Profiles[2].Fn = map[int]string{1: "02000600"}
	if err := write(f, &c, 2, dir); err != nil {
		t.Fatal(err)
	}
	if f.fn[7] != [4]byte{0, 0, 6, 0} {
		t.Fatalf("Fn at F1 is % x, want the app change", f.fn[7])
	}
	c.Profiles[2].Fn = map[int]string{}
	if err := write(f, &c, 2, dir); err != nil {
		t.Fatal(err)
	}
	if n := f.count("fn"); n != 2 {
		t.Errorf("%d Fn keys written, want 2", n)
	}
	if f.fn[7] != factoryFn[2][7] {
		t.Errorf("Fn at F1: % x, want factory % x", f.fn[7], factoryFn[2][7])
	}
}

func TestMacroSlotKeptOnSecondWrite(t *testing.T) {
	f, dir := newFake(), t.TempDir()
	c := profile.Default()
	c.Macros = []profile.Macro{tap("a", "A", "02000400"), tap("b", "B", "02000500")}
	c.Profiles[2].Keys[29] = "macro:b"
	if err := write(f, &c, 2, dir); err != nil {
		t.Fatal(err)
	}
	slotB, ok := c.MacroSlots["b"]
	if !ok {
		t.Fatal("macro B has no slot after the first write")
	}
	if err := write(f, &c, 2, dir); err != nil {
		t.Fatal(err)
	}
	if got := c.MacroSlots["b"]; got != slotB {
		t.Errorf("macro B moved from slot %d to %d on a second write", slotB, got)
	}
}

func TestCheckRules(t *testing.T) {
	base := profile.Default()
	if err := Check(&base); err != nil {
		t.Fatalf("default rejected: %v", err)
	}
	c := profile.Default()
	c.Macros = append(c.Macros, make([]profile.Macro, 16)...)
	if err := Check(&c); err == nil {
		t.Error("17 macros accepted")
	}
	c = profile.Default()
	c.Profiles[1].Keys[15] = "02000607" // three modifiers plus a key: four usages
	if err := Check(&c); err == nil {
		t.Error("shortcut with many usages accepted")
	}
	c = profile.Default()
	c.Profiles[1].Keys[15] = "030000e9" // media is not a valid key action? it is
	if err := Check(&c); err != nil {
		t.Errorf("media action rejected: %v", err)
	}
	c = profile.Default()
	c.Macros[0].Steps = []profile.Step{{Hex: "030000e9"}}
	if err := Check(&c); err == nil {
		t.Error("media step accepted in a macro")
	}
}

func fileExists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	return err == nil
}

func backupFile(t *testing.T, dir string, slot int) string {
	t.Helper()
	return filepath.Join(dir, "fun60pro-backup-p"+string(rune('0'+slot))+".json")
}
