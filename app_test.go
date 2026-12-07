package main

import (
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"sk61/internal/auto"
	"sk61/internal/fun60"
	"sk61/internal/kb"
	"sk61/internal/profile"
)

// testApp never reaches the keyboard: it records what would be sent.
func testApp(t *testing.T, written ...int) (*App, *[][]byte) {
	t.Helper()
	c := profile.Default()
	c.Written = written
	c.Profiles[2].Games = []string{"jogo.exe"}
	sent := &[][]byte{}
	a := &App{boards: map[string]*board{}, order: []string{sk61ID}, cur: sk61ID}
	a.boards[sk61ID] = &board{
		drv:  &sk61Driver{send: func(r [][]byte) error { *sent = append(*sent, r...); return nil }},
		path: filepath.Join(t.TempDir(), "config.json"),
		cfg:  c,
	}
	return a, sent
}

// fakeDriver is a keyboard that records what the app would send to it.
type fakeDriver struct {
	idv, namev string
	present    bool
	keys       []kb.Key
	groups     []kb.Group
	check      func(*profile.Config) error
	device     any
	writes     []int
	layers     []int
	restores   []int
	onWrite    func(*profile.Config)
}

func (f *fakeDriver) id() string           { return f.idv }
func (f *fakeDriver) name() string         { return f.namev }
func (f *fakeDriver) Present() bool        { return f.present }
func (f *fakeDriver) Device() (any, error) { return f.device, nil }
func (f *fakeDriver) Keys() []kb.Key       { return f.keys }
func (f *fakeDriver) Groups() []kb.Group   { return f.groups }
func (f *fakeDriver) Write(c *profile.Config, slot int) error {
	f.writes = append(f.writes, slot)
	if f.onWrite != nil {
		f.onWrite(c)
	}
	return nil
}
func (f *fakeDriver) Restore(slot int) error { f.restores = append(f.restores, slot); return nil }
func (f *fakeDriver) SetLayer(slot int) error {
	f.layers = append(f.layers, slot)
	return nil
}
func (f *fakeDriver) Check(c *profile.Config) error {
	if f.check != nil {
		return f.check(c)
	}
	return nil
}

// boardApp builds an app with both keyboards, each on its own fake driver.
func boardApp(t *testing.T, sk, fn *fakeDriver, skCfg, fnCfg profile.Config) *App {
	t.Helper()
	a := &App{boards: map[string]*board{}, order: []string{sk61ID, fun60ID}, cur: sk61ID}
	a.boards[sk61ID] = &board{drv: sk, path: filepath.Join(t.TempDir(), "config.json"), cfg: skCfg}
	a.boards[fun60ID] = &board{drv: fn, path: filepath.Join(t.TempDir(), "fun60pro.json"), cfg: fnCfg}
	return a
}

func TestTarget(t *testing.T) {
	c := profile.Default()
	c.Written = []int{0, 1}
	for _, x := range []struct {
		program      string
		manual, want int
	}{
		{"valorant-win64-shipping.exe", 0, 1}, {"notepad.exe", 2, 2}, {"", 0, 0},
	} {
		if got := target(&c, x.program, x.manual); got != x.want {
			t.Errorf("%q: %d, want %d", x.program, got, x.want)
		}
	}
}

func TestTargetSkipsProfilesNotOnTheKeyboard(t *testing.T) {
	c := profile.Default()
	c.Written = []int{0}
	if got := target(&c, "valorant-win64-shipping.exe", 0); got != 0 {
		t.Errorf("got %d, want 0: profile 1 was never written", got)
	}
}

func TestRestoreForgetsTheSlot(t *testing.T) {
	a, sent := testApp(t, 0, 2)
	if err := a.Restore(sk61ID, 2); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*sent, profile.Restore(2)) {
		t.Error("restore reports not sent")
	}
	sk := a.boards[sk61ID]
	if slices.Contains(sk.cfg.Written, 2) {
		t.Errorf("written = %v, still has 2", sk.cfg.Written)
	}
	saved, err := profile.Load(sk.path)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(saved.Written, 2) {
		t.Errorf("saved written = %v, still has 2", saved.Written)
	}
}

func TestLayerFollowsGameAfterReconnect(t *testing.T) {
	a, sent := testApp(t, 0, 2)
	sk := a.boards[sk61ID]
	a.step(sk, "jogo.exe", false, false) // the game comes up with the keyboard unplugged
	if len(*sent) != 0 {
		t.Fatalf("sent %d reports to an unplugged keyboard", len(*sent))
	}
	a.step(sk, "jogo.exe", false, true)
	if !reflect.DeepEqual(*sent, kb.SetLayer(3)) {
		t.Fatalf("after reconnect sent %x, want the layer of profile 2", *sent)
	}
	*sent = nil
	a.step(sk, "jogo.exe", false, true)
	if len(*sent) != 0 {
		t.Errorf("sent the layer again with nothing changed")
	}
}

func TestTrayOffersProfilesOnTheKeyboard(t *testing.T) {
	a, _ := testApp(t, 2, 0)
	a.boards[sk61ID].status = Status{Connected: true, Active: 2}
	items, tip := a.tray()
	want := []trayItem{
		{Section: sk61ID, Title: true, Name: "SK61"},
		{Section: sk61ID, Slot: 0, Name: "Padrão"},
		{Section: sk61ID, Slot: 2, Name: "Testes offline", Active: true},
	}
	if !reflect.DeepEqual(items, want) {
		t.Errorf("items = %v, want %v", items, want)
	}
	if tip != "SK61: Testes offline" {
		t.Errorf("tip = %q", tip)
	}
	a.boards[sk61ID].status.Connected = false
	if _, tip := a.tray(); tip != "SK61: teclado desconectado" {
		t.Errorf("unplugged tip = %q", tip)
	}
	a.boards[sk61ID].status = Status{Connected: true, Blocked: true}
	if _, tip := a.tray(); tip != "SK61: Padrão, automações desligadas no Valorant" {
		t.Errorf("blocked tip = %q", tip)
	}
}

func TestProcessesAndPrograms(t *testing.T) {
	if n := len(processes()); n < 10 {
		t.Errorf("%d processes", n)
	}
	for range 3 {
		t.Log(openPrograms())
	}
}

func TestGameSwitchesOnlyTheFun60(t *testing.T) {
	skCfg := profile.Default()
	skCfg.Written = []int{0}
	fnCfg := profile.Default()
	fnCfg.Written = []int{0, 2}
	fnCfg.Profiles[2].Games = []string{"jogo.exe"}
	sk := &fakeDriver{idv: sk61ID, namev: "SK61"}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro"}
	a := boardApp(t, sk, fn, skCfg, fnCfg)

	a.step(a.boards[sk61ID], "jogo.exe", false, true)
	a.step(a.boards[fun60ID], "jogo.exe", false, true)

	if !reflect.DeepEqual(fn.layers, []int{2}) {
		t.Errorf("FUN60 layers = %v, want only 2", fn.layers)
	}
	if slices.Contains(sk.layers, 2) {
		t.Errorf("SK61 switched to profile 2 as well: %v", sk.layers)
	}
	if got := a.boards[sk61ID].status.Active; got != 0 {
		t.Errorf("SK61 active = %d, want 0 (profile 2 is not written there)", got)
	}
	if got := a.boards[fun60ID].status.Active; got != 2 {
		t.Errorf("FUN60 active = %d, want 2", got)
	}
}

func TestAutomationLeaderFollowsTheRule(t *testing.T) {
	sk := &fakeDriver{idv: sk61ID, namev: "SK61"}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro"}
	a := boardApp(t, sk, fn, profile.Default(), profile.Default())

	skBoard, fnBoard := a.boards[sk61ID], a.boards[fun60ID]
	for _, x := range []struct {
		name   string
		sk, fn bool
		want   *board
	}{
		{"both connected", true, true, skBoard},
		{"only the SK61", true, false, skBoard},
		{"only the FUN60", false, true, fnBoard},
		{"neither connected", false, false, skBoard},
	} {
		skBoard.status.Connected, fnBoard.status.Connected = x.sk, x.fn
		if got := a.leader(); got != x.want {
			t.Errorf("%s: leader = %v, want %v", x.name, got.drv.id(), x.want.drv.id())
		}
	}
}

func TestSelectBoardChangesTheState(t *testing.T) {
	sk := &fakeDriver{idv: sk61ID, namev: "SK61", keys: kb.Keys, groups: kb.Groups}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro", keys: fun60.Keys, groups: fun60.Groups}
	a := boardApp(t, sk, fn, profile.Default(), profile.Default())

	st, err := a.SelectBoard(fun60ID)
	if err != nil {
		t.Fatal(err)
	}
	if st.Board != fun60ID {
		t.Errorf("board = %q, want %q", st.Board, fun60ID)
	}
	if len(st.Boards) != 2 || st.Boards[0].ID != sk61ID || st.Boards[1].ID != fun60ID {
		t.Errorf("boards = %+v", st.Boards)
	}
	var fnKey *kb.Key
	for i := range st.Keys {
		if st.Keys[i].ID == 62 {
			fnKey = &st.Keys[i]
		}
	}
	if fnKey == nil || fnKey.X != 651 {
		t.Errorf("Fn key = %+v, want x = 651", fnKey)
	}
}

func TestSaveFun60RejectsWhatCheckRejects(t *testing.T) {
	sk := &fakeDriver{idv: sk61ID, namev: "SK61"}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro", check: fun60.Check}
	a := boardApp(t, sk, fn, profile.Default(), profile.Default())
	a.cur = sk61ID

	c := profile.Default()
	c.Profiles[2].Keys[10] = "0a020002" // Win lock: the SK61 knows it, the FUN60 does not
	if err := a.Save(fun60ID, c); err == nil {
		t.Fatal("saved a configuration the FUN60 cannot store")
	}
	if !reflect.DeepEqual(a.boards[fun60ID].cfg, profile.Default()) {
		t.Error("the rejected configuration was kept")
	}
}

func TestTrayHasSectionsOnlyForConnectedKeyboards(t *testing.T) {
	skCfg := profile.Default()
	skCfg.Written = []int{0, 2}
	fnCfg := profile.Default()
	fnCfg.Written = []int{0}
	sk := &fakeDriver{idv: sk61ID, namev: "SK61"}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro"}
	a := boardApp(t, sk, fn, skCfg, fnCfg)
	a.boards[sk61ID].status = Status{Connected: true, Active: 0}
	a.boards[fun60ID].status = Status{Connected: false}

	items, tip := a.tray()
	for _, it := range items {
		if it.Section == fun60ID {
			t.Errorf("FUN60 section shown while disconnected: %+v", it)
		}
	}
	if !slices.ContainsFunc(items, func(it trayItem) bool { return it.Title && it.Section == sk61ID }) {
		t.Error("no SK61 section")
	}
	if tip != "SK61: Padrão · FUN60 Pro: desconectado" {
		t.Errorf("tip = %q", tip)
	}

	a.boards[sk61ID].status.Connected = false
	a.boards[fun60ID].status = Status{Connected: true, Active: 0}
	items, tip = a.tray()
	for _, it := range items {
		if it.Section == sk61ID {
			t.Errorf("SK61 section shown while disconnected: %+v", it)
		}
	}
	if !slices.ContainsFunc(items, func(it trayItem) bool { return it.Title && it.Section == fun60ID }) {
		t.Error("no FUN60 section")
	}
	if tip != "SK61: desconectado · FUN60 Pro: Padrão" {
		t.Errorf("tip = %q", tip)
	}
}

func TestUseDoesNotChangeTheCurrentBoard(t *testing.T) {
	skCfg := profile.Default()
	skCfg.Written = []int{0}
	fnCfg := profile.Default()
	fnCfg.Written = []int{0, 2}
	sk := &fakeDriver{idv: sk61ID, namev: "SK61"}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro"}
	a := boardApp(t, sk, fn, skCfg, fnCfg)

	if err := a.Use(fun60ID, 2); err != nil {
		t.Fatal(err)
	}
	if a.cur != sk61ID {
		t.Errorf("cur = %q, want the SK61 still in the window", a.cur)
	}
	if !reflect.DeepEqual(fn.layers, []int{2}) {
		t.Errorf("FUN60 layers = %v, want [2]", fn.layers)
	}
	if len(sk.layers) != 0 {
		t.Errorf("SK61 got layers %v", sk.layers)
	}
	if got := a.boards[fun60ID].status.Active; got != 2 {
		t.Errorf("FUN60 active = %d, want 2", got)
	}
}

func TestSaveTargetsTheNamedBoard(t *testing.T) {
	sk := &fakeDriver{idv: sk61ID, namev: "SK61"}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro"}
	a := boardApp(t, sk, fn, profile.Default(), profile.Default())
	a.cur = fun60ID

	c := profile.Default()
	c.Dark = true
	if err := a.Save(sk61ID, c); err != nil {
		t.Fatal(err)
	}
	if a.cur != fun60ID {
		t.Errorf("cur = %q, want the FUN60 still in the window", a.cur)
	}
	saved, err := profile.Load(a.boards[sk61ID].path)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Dark {
		t.Error("the SK61 file was not updated")
	}
	fnSaved, err := profile.Load(a.boards[fun60ID].path)
	if err != nil {
		t.Fatal(err)
	}
	if fnSaved.Dark {
		t.Error("the FUN60 file was updated instead")
	}
}

func TestSetLookSavesEveryKeyboard(t *testing.T) {
	sk := &fakeDriver{idv: sk61ID, namev: "SK61"}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro"}
	a := boardApp(t, sk, fn, profile.Default(), profile.Default())

	if err := a.SetLook(true, false); err != nil {
		t.Fatal(err)
	}
	for _, b := range []*board{a.boards[sk61ID], a.boards[fun60ID]} {
		if !b.cfg.Dark || b.cfg.Still {
			t.Errorf("%s in memory: dark=%v still=%v, want dark and animations on", b.drv.id(), b.cfg.Dark, b.cfg.Still)
		}
		saved, err := profile.Load(b.path)
		if err != nil {
			t.Fatal(err)
		}
		if !saved.Dark || saved.Still {
			t.Errorf("%s file: dark=%v still=%v, want dark and animations on", b.drv.id(), saved.Dark, saved.Still)
		}
	}
}

func TestConnectionChangeEmitsBoards(t *testing.T) {
	sk := &fakeDriver{idv: sk61ID, namev: "SK61"}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro"}
	a := boardApp(t, sk, fn, profile.Default(), profile.Default())
	a.cur = sk61ID // the window shows the SK61
	var got [][]BoardInfo
	a.onBoards = func(list []BoardInfo) { got = append(got, list) }

	a.step(a.boards[fun60ID], "", false, true) // the FUN60 is plugged in while off screen
	if len(got) != 1 {
		t.Fatalf("emitted %d times, want 1", len(got))
	}
	list := got[0]
	if len(list) != 2 || list[1].ID != fun60ID || !list[1].Connected || list[0].Connected {
		t.Errorf("boards = %+v, want the FUN60 connected and the SK61 not", list)
	}

	a.step(a.boards[fun60ID], "", false, true) // nothing changed: no new event
	if len(got) != 1 {
		t.Errorf("emitted %d times with nothing changed, want 1", len(got))
	}
}

func TestUnknownBoardIsRejected(t *testing.T) {
	sk := &fakeDriver{idv: sk61ID, namev: "SK61"}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro"}
	a := boardApp(t, sk, fn, profile.Default(), profile.Default())
	const id = "nada"
	check := func(name string, err error) {
		t.Helper()
		if err == nil || err.Error() != "teclado desconhecido" {
			t.Errorf("%s: err = %v, want teclado desconhecido", name, err)
		}
	}
	check("Save", a.Save(id, profile.Default()))
	check("Write", a.Write(id, 0))
	check("Use", a.Use(id, 0))
	check("Restore", a.Restore(id, 0))
	_, err := a.Device(id)
	check("Device", err)
	if a.cur != sk61ID {
		t.Errorf("an unknown ID changed cur to %q", a.cur)
	}
}

// rulesApp is a one-board app whose automations are recorded instead of
// installed as a real keyboard hook.
func rulesApp(t *testing.T) (*App, *[]auto.Rules) {
	t.Helper()
	c := profile.Default()
	c.Written = []int{0}
	c.Profiles[0].Auto.Snap = auto.Last
	set := &[]auto.Rules{}
	a := &App{boards: map[string]*board{}, order: []string{sk61ID}, cur: sk61ID,
		setRules: func(r auto.Rules) error { *set = append(*set, r); return nil }}
	a.boards[sk61ID] = &board{drv: &fakeDriver{idv: sk61ID, namev: "SK61"}, path: filepath.Join(t.TempDir(), "config.json"), cfg: c}
	return a, set
}

func TestValorantTurnsAutomationsOff(t *testing.T) {
	a, set := rulesApp(t)
	b := a.boards[sk61ID]
	a.step(b, "", false, true)
	if len(*set) == 0 || (*set)[len(*set)-1].Empty() {
		t.Fatalf("automations not installed: %v", *set)
	}
	a.step(b, "", true, true) // Valorant opened
	if last := (*set)[len(*set)-1]; !last.Empty() {
		t.Errorf("automations still on with Valorant open: %+v", last)
	}
}

func TestShutdownTurnsAutomationsOff(t *testing.T) {
	a, set := rulesApp(t)
	a.step(a.boards[sk61ID], "", false, true)
	a.shutdown()
	if last := (*set)[len(*set)-1]; !last.Empty() {
		t.Errorf("automations still on after shutdown: %+v", last)
	}
}

func TestReconnectSendsTheLayerAgain(t *testing.T) {
	a, sent := testApp(t, 0, 2)
	sk := a.boards[sk61ID]
	a.step(sk, "jogo.exe", false, true)
	a.step(sk, "jogo.exe", false, false) // unplugged
	*sent = nil
	a.step(sk, "jogo.exe", false, true) // back, maybe on another layer
	if !reflect.DeepEqual(*sent, kb.SetLayer(3)) {
		t.Errorf("after replug sent %x, want the layer of profile 2 again", *sent)
	}
}

func TestSaveKeepsWrittenFromTheApp(t *testing.T) {
	a, _ := testApp(t, 0, 2)
	c := profile.Default() // the window's copy, with no Written list
	if err := a.Save(sk61ID, c); err != nil {
		t.Fatal(err)
	}
	if got := a.boards[sk61ID].cfg.Written; !reflect.DeepEqual(got, []int{0, 2}) {
		t.Errorf("written = %v, want [0 2]", got)
	}
}

func TestWriteSavesMacroSlots(t *testing.T) {
	sk := &fakeDriver{idv: sk61ID, namev: "SK61"}
	fn := &fakeDriver{idv: fun60ID, namev: "FUN60 Pro"}
	fn.onWrite = func(c *profile.Config) { c.MacroSlots = map[string]int{"copiar": 5} }
	a := boardApp(t, sk, fn, profile.Default(), profile.Default())

	if err := a.Write(fun60ID, 0); err != nil {
		t.Fatal(err)
	}
	if got := a.boards[fun60ID].cfg.MacroSlots["copiar"]; got != 5 {
		t.Errorf("macro slots in memory = %v, want copiar at 5", a.boards[fun60ID].cfg.MacroSlots)
	}
	saved, err := profile.Load(a.boards[fun60ID].path)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.MacroSlots["copiar"]; got != 5 {
		t.Errorf("macro slots in the file = %v, want copiar at 5", saved.MacroSlots)
	}
}

func TestSaveKeepsMacroSlotsFromTheApp(t *testing.T) {
	a, _ := testApp(t, 0)
	a.boards[sk61ID].cfg.MacroSlots = map[string]int{"copiar": 5}
	c := profile.Default() // the window's copy, without MacroSlots
	c.Macros = append(c.Macros, profile.Macro{ID: "outra", Name: "Outra", Repeat: kb.RepeatTimes, Times: 1,
		Steps: []profile.Step{{Hex: "02000400", Down: true, Delay: 20}, {Hex: "02000400", Down: false, Delay: 20}}})
	if err := a.Save(sk61ID, c); err != nil {
		t.Fatal(err)
	}
	if got := a.boards[sk61ID].cfg.MacroSlots["copiar"]; got != 5 {
		t.Errorf("macro slots in memory = %v, want copiar at 5", a.boards[sk61ID].cfg.MacroSlots)
	}
	saved, err := profile.Load(a.boards[sk61ID].path)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.MacroSlots["copiar"]; got != 5 {
		t.Errorf("macro slots in the file = %v, want copiar at 5", saved.MacroSlots)
	}
}

func TestUseRefusesProfileNotOnTheKeyboard(t *testing.T) {
	a, sent := testApp(t, 0)
	if err := a.Use(sk61ID, 2); err == nil {
		t.Error("Use accepted a profile that was never written")
	}
	if len(*sent) != 0 {
		t.Errorf("sent %d reports for an unwritten profile", len(*sent))
	}
}
