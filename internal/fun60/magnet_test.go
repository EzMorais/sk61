package fun60

import (
	"context"
	"encoding/binary"
	"math"
	"strconv"
	"strings"
	"testing"

	"sk61/internal/profile"
)

// --- fake keyboard helpers ---------------------------------------------------

// magnetCell is how many bytes one position takes for a magnetic sub-command.
func magnetCell(sub byte) int {
	switch sub {
	case 0, 1, 2, 3, 6:
		return 2
	}
	return 1
}

// newMagnetTables builds plausible per-profile magnetic tables: the press
// travel differs by profile, as on the real keyboard, and profile 0 carries the
// owner's pair A/Snap Tap (matrix position 9) with D (position 21).
func newMagnetTables() []map[byte][]byte {
	out := make([]map[byte][]byte, profile.Slots)
	for slot := range out {
		press := uint16(50)
		if slot == 0 {
			press = 10
		} else if slot == 1 {
			press = 200
		}
		t := map[byte][]byte{}
		for _, sub := range []byte{0, 1, 2, 3, 6} {
			buf := make([]byte, matrixPositions*2)
			for pos := 0; pos < matrixPositions; pos++ {
				binary.LittleEndian.PutUint16(buf[pos*2:], press)
			}
			t[sub] = buf
		}
		top := make([]byte, matrixPositions)
		mode := make([]byte, matrixPositions)
		partner := make([]byte, matrixPositions)
		for pos := range mode {
			top[pos], mode[pos], partner[pos] = 10, 0x80, 0xFF
		}
		t[7], t[9], t[0xFB] = mode, partner, top
		out[slot] = t
	}
	setMagnetValue(out[0], 7, 9, 0x87)
	setMagnetValue(out[0], 7, 21, 0x87)
	setMagnetValue(out[0], 9, 9, 21)
	setMagnetValue(out[0], 9, 21, 9)
	return out
}

func setMagnetValue(table map[byte][]byte, sub byte, pos, value int) {
	buf := table[sub]
	if magnetCell(sub) == 2 {
		binary.LittleEndian.PutUint16(buf[pos*2:], uint16(value))
		return
	}
	buf[pos] = byte(value)
}

func magnetValue(table map[byte][]byte, sub byte, pos int) int {
	buf := table[sub]
	if magnetCell(sub) == 2 {
		return int(binary.LittleEndian.Uint16(buf[pos*2:]))
	}
	return int(buf[pos])
}

// activeTable is the magnetic table of the active profile.
func (f *fake) activeTable() map[byte][]byte { return f.magnets[f.profile] }

func (f *fake) setMagnet(sub byte, pos int, value []byte) {
	t := f.activeTable()[sub]
	if magnetCell(sub) == 2 {
		copy(t[pos*2:], value[:2])
		return
	}
	t[pos] = value[0]
}

// magnetPage answers GET_MULTI_MAGNETISM: 64 raw bytes, no echo.
func (f *fake) magnetPage(sub byte, page int) []byte {
	out := make([]byte, 64)
	t := f.activeTable()[sub]
	start := page * 64
	for i := range out {
		at := start + i
		if at < len(t) {
			out[i] = t[at]
		}
	}
	if f.bendMag == sub && page == 0 && len(t) > 2 {
		out[2] ^= 0x01 // the low byte of position 1, the Esc key
	}
	return out
}

func fromHex(t *testing.T, s string) []byte {
	t.Helper()
	out := make([]byte, 0, len(s)/3+1)
	for _, part := range strings.Fields(s) {
		v, err := strconv.ParseUint(part, 16, 8)
		if err != nil {
			t.Fatalf("hex %q: %v", part, err)
		}
		out = append(out, byte(v))
	}
	return out
}

// --- Precision ---------------------------------------------------------------

func TestPrecision(t *testing.T) {
	if got := Precision(0x0402, nil); got != 100 {
		t.Errorf("0x0402 without a list: %d, want 100", got)
	}
	list := make([]byte, 8)
	list[0], list[1], list[2] = 0xE6, 0xAA, 1
	if got := Precision(0x0402, list); got != 200 {
		t.Errorf("list byte2 1: %d, want 200", got)
	}
	list[2] = 2
	if got := Precision(0x0402, list); got != 1000 {
		t.Errorf("list byte2 2: %d, want 1000", got)
	}
	list[2] = 0
	if got := Precision(0x0402, list); got != 100 {
		t.Errorf("list byte2 0: %d, want 100", got)
	}
	if got := Precision(0x02FF, nil); got != 10 {
		t.Errorf("old firmware: %d, want 10", got)
	}
	if got := Precision(0x0500, nil); got != 200 {
		t.Errorf("new firmware: %d, want 200", got)
	}
}

// --- ReadMagnet --------------------------------------------------------------

func TestReadMagnetFollowsActiveProfile(t *testing.T) {
	f := newFakeFor(0)
	f.magnets[0][0][8] = 0 // keep explicit: Esc is position 1
	setMagnetValue(f.magnets[0], 0, 1, 10)
	setMagnetValue(f.magnets[1], 0, 1, 200)

	m, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	esc := m.Keys[0]
	if math.Abs(esc.Press-0.10) > 1e-9 {
		t.Errorf("profile 0 Esc press %v, want 0.10 mm", esc.Press)
	}
	if !esc.RT {
		t.Error("profile 0 Esc should have Rapid Trigger on")
	}
	a := m.Keys[29]
	if a.Mode != 7 || a.Partner != 31 {
		t.Errorf("A mode %d partner %d, want 7 and 31", a.Mode, a.Partner)
	}

	m, err = readMagnet(f, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Keys[0].Press; math.Abs(got-2.00) > 1e-9 {
		t.Errorf("profile 1 Esc press %v, want 2.00 mm", got)
	}
}

func TestReadMagnetRestoresActiveProfile(t *testing.T) {
	f := newFakeFor(2)
	if _, err := readMagnet(f, 1); err != nil {
		t.Fatal(err)
	}
	if f.profile != 2 {
		t.Errorf("active profile is %d, want 2", f.profile)
	}
}

func TestReadMagnetReadsEverySub(t *testing.T) {
	f := newFakeFor(0)
	setMagnetValue(f.magnets[0], 0, 1, 10)
	setMagnetValue(f.magnets[0], 1, 1, 20)
	setMagnetValue(f.magnets[0], 2, 1, 30)
	setMagnetValue(f.magnets[0], 3, 1, 40)
	setMagnetValue(f.magnets[0], 6, 1, 50)
	setMagnetValue(f.magnets[0], 0xFB, 1, 60)
	m, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	k := m.Keys[0]
	if math.Abs(k.Press-0.10) > 1e-9 || math.Abs(k.Release-0.20) > 1e-9 ||
		math.Abs(k.RTPress-0.30) > 1e-9 || math.Abs(k.RTRelease-0.40) > 1e-9 ||
		math.Abs(k.BottomDead-0.50) > 1e-9 || math.Abs(k.TopDead-0.60) > 1e-9 {
		t.Errorf("Esc values %+v", k)
	}
}

// --- WriteMagnet -------------------------------------------------------------

func TestWriteMagnetSendsOnlyChangesAndCommitsLast(t *testing.T) {
	f := newFakeFor(0)
	cur, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	k := cur.Keys[0]
	k.Press = 0.20
	m := Magnet{Keys: map[int]KeyMagnet{0: k}}

	if err := writeMagnet(f, 0, m); err != nil {
		t.Fatal(err)
	}
	if n := f.count("magnet"); n != 1 {
		t.Errorf("%d magnet writes, want 1: %v", n, f.order)
	}
	if len(f.commits) != 1 || f.commits[0] != 1 {
		t.Errorf("commit bytes %v, want [1]", f.commits)
	}
	if got := magnetValue(f.activeTable(), 0, 1); got != 20 {
		t.Errorf("press travel %d, want 20", got)
	}
}

func TestWriteMagnetRoundTripKeepsPairs(t *testing.T) {
	f := newFakeFor(0)
	cur, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	cur.Keys[0] = KeyMagnet{Press: 0.15, Release: 0.05, RTPress: 0.05, RTRelease: 0.05, BottomDead: 0.1, TopDead: 0.1, RT: true, Mode: 0, Partner: -1}
	if err := writeMagnet(f, 0, cur); err != nil {
		t.Fatal(err)
	}
	got, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.Keys[0].Press-0.15) > 1e-9 {
		t.Errorf("press %v, want 0.15", got.Keys[0].Press)
	}
	if got.Keys[29].Partner != 31 || got.Keys[31].Partner != 29 {
		t.Errorf("pair lost: A %d, D %d", got.Keys[29].Partner, got.Keys[31].Partner)
	}
}

func TestWriteMagnetClampsAndRounds(t *testing.T) {
	f := newFakeFor(0)
	cur, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	k := cur.Keys[0]
	k.Press, k.Release = 5, -1
	k.RTPress, k.RTRelease = 0.105, 0.104
	cur.Keys[0] = k
	if err := writeMagnet(f, 0, cur); err != nil {
		t.Fatal(err)
	}
	tbl := f.activeTable()
	if got := magnetValue(tbl, 0, 1); got != 330 {
		t.Errorf("press clamped to %d, want 330", got)
	}
	if got := magnetValue(tbl, 1, 1); got != 0 {
		t.Errorf("release clamped to %d, want 0", got)
	}
	if got := magnetValue(tbl, 2, 1); got != 11 {
		t.Errorf("RT press %d, want 11 (round)", got)
	}
	if got := magnetValue(tbl, 3, 1); got != 10 {
		t.Errorf("RT release %d, want 10 (round)", got)
	}
}

func TestWriteMagnetNeverWritesFn(t *testing.T) {
	f := newFakeFor(0)
	cur, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	fn := cur.Keys[62]
	fn.Press = 0.50
	cur.Keys[62] = fn
	before := magnetValue(f.activeTable(), 0, fnPosition)
	if err := writeMagnet(f, 0, cur); err != nil {
		t.Fatal(err)
	}
	if got := magnetValue(f.activeTable(), 0, fnPosition); got != before {
		t.Errorf("Fn position changed from %d to %d", before, got)
	}
}

func TestWriteMagnetReadBackMismatch(t *testing.T) {
	f := newFakeFor(0)
	cur, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	k := cur.Keys[0]
	k.Press = 0.20
	cur.Keys[0] = k
	f.bendMag = 0
	if err := writeMagnet(f, 0, cur); err == nil {
		t.Fatal("write succeeded with a wrong read-back")
	} else if !strings.Contains(err.Error(), "magnétic") {
		t.Errorf("error is not in Portuguese about magnets: %v", err)
	}
}

func TestWriteMagnetCompletesSnapTapPair(t *testing.T) {
	f := newFakeFor(0)
	setMagnetValue(f.magnets[0], 7, 21, 0x80) // D: no pair, no mode
	setMagnetValue(f.magnets[0], 9, 21, 0xFF)
	cur, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	k := cur.Keys[29] // A
	k.Mode, k.Partner, k.RT = 7, 31, true
	cur.Keys[29] = k
	if err := writeMagnet(f, 0, Magnet{Keys: map[int]KeyMagnet{29: k}}); err != nil {
		t.Fatal(err)
	}
	tbl := f.activeTable()
	if got := magnetValue(tbl, 9, 9); got != 21 {
		t.Errorf("A partner %d, want 21", got)
	}
	if got := magnetValue(tbl, 9, 21); got != 9 {
		t.Errorf("D partner %d, want 9", got)
	}
}

// --- Options -----------------------------------------------------------------

func TestReadOptionsFromRealAnswers(t *testing.T) {
	f := newFake()
	f.raw = map[byte][]byte{
		opGetPolling:     fromHex(t, "83 00 00 00 00 00 00 7c"),
		opGetDebounce:    fromHex(t, "86 00 00 00 00 00 00 79"),
		opGetOptions:     fromHex(t, "89 00 01 01 00 00 00 76"),
		opGetFeatureList: fromHex(t, "e6 00 00 00 00 00 00 19"),
	}
	o, err := readOptions(f)
	if err != nil {
		t.Fatal(err)
	}
	if o.Polling != 8000 || o.Debounce != 0 || !o.AntiMistouch || o.RTStab != 0 || o.WASDSwap {
		t.Errorf("%+v", o)
	}
}

func TestWriteOptionsReadsChangesWritesBackAndChecks(t *testing.T) {
	f := newFake()
	f.opts = [5]byte{0, 1, 1, 0, 0}
	if err := writeOptions(f, Options{Polling: 1000, Debounce: 5, AntiMistouch: false, RTStab: 3, WASDSwap: true}); err != nil {
		t.Fatal(err)
	}
	if f.polling != 3 || f.debounce != 5 {
		t.Errorf("polling %d debounce %d", f.polling, f.debounce)
	}
	if f.opts != [5]byte{0, 1, 0, 3, 1} {
		t.Errorf("options % x", f.opts)
	}
	// SO and the Fn layer must be preserved.
	if f.opts[0] != 0 || f.opts[1] != 1 {
		t.Errorf("preserved bytes changed: % x", f.opts)
	}
}

func TestWriteOptionsRejectsBadValues(t *testing.T) {
	f := newFake()
	if err := writeOptions(f, Options{Polling: 1234}); err == nil {
		t.Error("bad polling accepted")
	}
	if err := writeOptions(f, Options{Polling: 1000, RTStab: 6}); err == nil {
		t.Error("bad RT Stab accepted")
	}
	if f.count("polling") != 0 {
		t.Error("a rejected option wrote to the keyboard")
	}
}

// --- Calibration -------------------------------------------------------------

func TestCalibrationSendsStartAndStop(t *testing.T) {
	f := newFake()
	for _, x := range []struct {
		fn   func() error
		code byte
	}{{func() error { return calibrate(f, opCalibMin, true) }, opCalibMin},
		{func() error { return calibrate(f, opCalibMin, false) }, opCalibMin},
		{func() error { return calibrate(f, opCalibMax, true) }, opCalibMax},
		{func() error { return calibrate(f, opCalibMax, false) }, opCalibMax}} {
		if err := x.fn(); err != nil {
			t.Fatal(err)
		}
		_ = x.code
	}
	if got := string(f.probes); got != string([]byte{opCalibMin, opCalibMin, opCalibMax, opCalibMax}) {
		t.Errorf("calibration commands % x", f.probes)
	}
}

// --- Depth reports -----------------------------------------------------------

func TestParseDepth(t *testing.T) {
	id, units, ok := parseDepth([]byte{0x05, 0x1B, 0x69, 0x01, 0x29})
	if !ok {
		t.Fatal("report not decoded")
	}
	if units != 361 {
		t.Errorf("depth %d, want 361", units)
	}
	if id != 57 {
		t.Errorf("key %d, want 57 (Space)", id)
	}
	if _, _, ok := parseDepth([]byte{0x05, 0x1B, 0x00}); ok {
		t.Error("a short report was decoded")
	}
	if _, _, ok := parseDepth([]byte{0x05, 0x1C, 0x69, 0x01, 0x29}); ok {
		t.Error("a report for another command was decoded")
	}
}

// Monitor turns the depth reports off when the context ends. The fake has no
// input collection, so only the command path is exercised through a port that
// records SET_MULTI_MAGNETISM_REPORT.
func TestMonitorTurnsReportsOff(t *testing.T) {
	f := newFakeFor(0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := monitorWith(f, ctx, func(int, float64) {}, func() (reportReader, error) { return nil, nil }); err != nil {
		t.Fatal(err)
	}
	if len(f.probes) == 0 || f.probes[len(f.probes)-1] != opSetMagnetReport {
		t.Errorf("probes % x", f.probes)
	}
	if len(f.reports) < 2 || f.reports[0] != 1 || f.reports[len(f.reports)-1] != 0 {
		t.Errorf("report states %v, want on then off", f.reports)
	}
}

// --- Native light effects ----------------------------------------------------

func TestNativeLightEffects(t *testing.T) {
	cases := []struct {
		effect string
		slot   int
		mode   byte
		opt    byte
	}{
		{"constante", 0, 1, 7},
		{"neon", 0, 3, 7},
		{"ripple", 0, 5, 7},
		{"gotas", 0, 6, 7},
		{"cobra", 0, 7, 7},
		{"ao toque", 0, 8, 7},
		{"convergir", 0, 9, 7},
		{"senoide", 0, 10, 7},
		{"caleidoscopio", 0, 11, 7},
		{"linhas", 0, 12, 7},
		{"imagem", 1, 13, 1 << 4},
		{"laser", 0, 14, 7},
		{"circulos", 0, 15, 7},
		{"arco-iris", 0, 16, 7},
		{"chuva", 0, 17, 7},
		{"meteoro", 0, 18, 7},
		{"ao toque apagando", 0, 19, 7},
		{"musica 3", 0, 20, 7},
		{"tela", 0, 21, 7},
		{"musica 2", 0, 22, 7},
		{"trem", 0, 23, 7},
		{"fogos", 0, 24, 7},
		{"14", 0, 14, 7},
	}
	for _, x := range cases {
		l := profile.Light{Effect: x.effect, Brightness: 100, Speed: 3, Color: "#ff0000"}
		got, _, err := buildLight(l, x.slot)
		if err != nil {
			t.Errorf("%s: %v", x.effect, err)
			continue
		}
		if got.Mode != x.mode || got.Option != x.opt {
			t.Errorf("%s: mode %d option %d, want %d and %d", x.effect, got.Mode, got.Option, x.mode, x.opt)
		}
		if x.mode != 13 && got.R != 0xFF {
			t.Errorf("%s: color %02x%02x%02x, want the single color", x.effect, got.R, got.G, got.B)
		}
	}
}

func TestNativeLightDirectionAndDazzle(t *testing.T) {
	l := profile.Light{Effect: "ripple", Brightness: 100, Speed: 3, Color: "#00ff00", Direction: 2, Dazzle: true}
	got, _, err := buildLight(l, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Option != 2<<4|8 {
		t.Errorf("option %#x, want %#x", got.Option, 2<<4|8)
	}
	l.Direction, l.Dazzle = 9, false
	got, _, err = buildLight(l, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Option != 3<<4|7 {
		t.Errorf("direction clamped: option %#x", got.Option)
	}
}

// --- Snap Tap on the profile write -------------------------------------------

func TestWriteRefusesSnapTapInValorant(t *testing.T) {
	c := profile.Default()
	f := newFakeFor(1)
	m := Magnet{Keys: map[int]KeyMagnet{
		29: {Mode: 7, Partner: 31, RT: true},
		31: {Mode: 7, Partner: 29, RT: true},
	}}
	err := write(f, &c, 1, t.TempDir(), m)
	if err == nil {
		t.Fatal("Valorant profile accepted Snap Tap")
	}
	if err.Error() != "Snap Tap no teclado não é permitido em perfis do Valorant" {
		t.Errorf("error %q", err)
	}
}

func TestWriteSendsSnapTapPair(t *testing.T) {
	c := profile.Default()
	f := newFakeFor(2)
	m := Magnet{Keys: map[int]KeyMagnet{
		29: {Press: 0.5, Release: 0.5, RTPress: 0.1, RTRelease: 0.1, BottomDead: 0.1, TopDead: 0.1, Mode: 7, Partner: 31, RT: true},
	}}
	if err := write(f, &c, 2, t.TempDir(), m); err != nil {
		t.Fatal(err)
	}
	tbl := f.activeTable()
	if got := magnetValue(tbl, 9, 9); got != 21 {
		t.Errorf("A partner %d, want 21", got)
	}
	if got := magnetValue(tbl, 9, 21); got != 9 {
		t.Errorf("D partner %d, want 9", got)
	}
	if got := magnetValue(tbl, 7, 21) & 7; got != 7 {
		t.Errorf("D base mode %d, want 7", got)
	}
}

func TestWriteMagnetRefusesTopDeadOverByte(t *testing.T) {
	f := newFakeFor(0)
	cur, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	k := cur.Keys[0]
	k.TopDead = 3.0 // 300 units at 0.01 mm: does not fit the 8-bit field
	cur.Keys[0] = k
	if err := writeMagnet(f, 0, cur); err == nil {
		t.Fatal("wrote a top dead zone that wraps around in one byte")
	}
	if len(f.commits) != 0 {
		t.Fatalf("sent %d magnet commands before refusing", len(f.commits))
	}
}

func TestWriteMagnetBreaksBothSidesOfAPair(t *testing.T) {
	f := newFakeFor(0) // profile 0: A (pos 9) <-> D (pos 21)
	cur, err := readMagnet(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	a := cur.Keys[29]
	a.Mode, a.Partner = 0, -1
	if err := writeMagnet(f, 0, Magnet{Keys: map[int]KeyMagnet{29: a}}); err != nil {
		t.Fatal(err)
	}
	tbl := f.activeTable()
	if got := magnetValue(tbl, 9, 21); got != 0xFF {
		t.Errorf("D still points at %d after A left the pair", got)
	}
	if got := magnetValue(tbl, 7, 21); got&7 != 0 || got&0x80 == 0 {
		t.Errorf("D mode %#x, want normal key with RT kept (0x80)", got)
	}
}
