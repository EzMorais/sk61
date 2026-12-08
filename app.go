package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"sk61/internal/auto"
	"sk61/internal/fun60"
	"sk61/internal/kb"
	"sk61/internal/profile"
)

const (
	sk61ID  = "sk61"
	fun60ID = "fun60pro"
)

// driver is everything that differs between the two keyboards.
type driver interface {
	id() string
	name() string
	Present() bool
	Device() (any, error)
	Write(c *profile.Config, slot int) error
	Restore(slot int) error
	SetLayer(slot int) error
	Keys() []kb.Key
	Groups() []kb.Group
	Check(c *profile.Config) error
}

// sk61Driver speaks the SK61 protocol. send is nil outside tests, where it
// replaces the reports going to the real keyboard.
type sk61Driver struct{ send func([][]byte) error }

func (d *sk61Driver) id() string                  { return sk61ID }
func (d *sk61Driver) name() string                { return "SK61" }
func (d *sk61Driver) Present() bool               { return kb.Present() }
func (d *sk61Driver) Device() (any, error)        { return kb.Read() }
func (d *sk61Driver) Keys() []kb.Key              { return kb.Keys }
func (d *sk61Driver) Groups() []kb.Group          { return kb.Groups }
func (d *sk61Driver) Check(*profile.Config) error { return nil }

func (d *sk61Driver) out(reports [][]byte) error {
	if d.send != nil {
		return d.send(reports)
	}
	return kb.Write(reports)
}

func (d *sk61Driver) Write(c *profile.Config, slot int) error {
	reports, err := c.Reports(slot)
	if err != nil {
		return err
	}
	return d.out(reports)
}

func (d *sk61Driver) Restore(slot int) error  { return d.out(profile.Restore(slot)) }
func (d *sk61Driver) SetLayer(slot int) error { return d.out(kb.SetLayer(byte(slot + 1))) }

// hallDriver is what only a keyboard with Hall-effect keys offers: the FUN60
// Pro. The SK61 does not implement it, which is what the app checks for.
type hallDriver interface {
	ReadMagnet(slot int) (profile.Magnet, error)
	ReadOptions() (fun60.Options, error)
	WriteOptions(o fun60.Options) error
	Calibrate(step string, start bool) error
	StartMonitor(depth func(keyID int, mm float64)) error
	StopMonitor() error
}

// fun60Driver speaks the FUN60 Pro protocol. dir keeps its backups.
type fun60Driver struct {
	dir string

	mu   sync.Mutex
	stop context.CancelFunc
	done chan struct{}
}

func (d *fun60Driver) id() string           { return fun60ID }
func (d *fun60Driver) name() string         { return "FUN60 Pro" }
func (d *fun60Driver) Present() bool        { return fun60.Present() }
func (d *fun60Driver) Device() (any, error) { return fun60.Read() }
func (d *fun60Driver) Keys() []kb.Key       { return fun60.Keys }
func (d *fun60Driver) Groups() []kb.Group   { return fun60.Groups }

func (d *fun60Driver) Write(c *profile.Config, slot int) error { return fun60.Write(c, slot, d.dir) }
func (d *fun60Driver) Restore(slot int) error                  { return fun60.Restore(slot, d.dir) }
func (d *fun60Driver) SetLayer(slot int) error                 { return fun60.SetProfile(slot) }
func (d *fun60Driver) Check(c *profile.Config) error           { return fun60.Check(c) }

func (d *fun60Driver) ReadMagnet(slot int) (profile.Magnet, error) { return fun60.ReadMagnet(slot) }
func (d *fun60Driver) ReadOptions() (fun60.Options, error)         { return fun60.ReadOptions() }
func (d *fun60Driver) WriteOptions(o fun60.Options) error          { return fun60.WriteOptions(o) }

func (d *fun60Driver) Calibrate(step string, start bool) error {
	switch step {
	case "min":
		return fun60.CalibrateMin(start)
	case "max":
		return fun60.CalibrateMax(start)
	}
	return fmt.Errorf("passo %q inválido: use min ou max", step)
}

// StartMonitor runs the depth reports until StopMonitor is called. It only
// claims success when the keyboard is plugged in, so the app never reports a
// monitor that will not start.
func (d *fun60Driver) StartMonitor(depth func(keyID int, mm float64)) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stop != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	ready := make(chan error, 1)
	go func() {
		defer close(done)
		_ = fun60.MonitorReady(ctx, depth, func(err error) { ready <- err })
	}()
	// Wait for the keyboard to confirm the reports are on, so the window never
	// shows a live test that never started.
	select {
	case err := <-ready:
		if err != nil {
			cancel()
			<-done
			return err
		}
		d.stop, d.done = cancel, done
		return nil
	case <-time.After(2 * time.Second):
		cancel()
		return errors.New("o teste ao vivo não ligou em 2 segundos")
	}
}

// StopMonitor cancels the reports and waits until the keyboard has turned them
// off, so 0x1B is never left on.
func (d *fun60Driver) StopMonitor() error {
	d.mu.Lock()
	stop, done := d.stop, d.done
	d.stop, d.done = nil, nil
	d.mu.Unlock()
	if stop == nil {
		return nil
	}
	stop()
	<-done
	return nil
}

// board is the state of one keyboard.
type board struct {
	drv    driver
	path   string
	cfg    profile.Config
	manual int // slot in use when no game is in front
	status Status
	layer  byte // what the keyboard is on, as SetLayer takes it; 0 is unknown
}

// App is what the window can call.
type App struct {
	ui *application.App

	mu     sync.Mutex
	boards map[string]*board
	order  []string // every board, in menu order
	cur    string   // the board the window shows
	rules  auto.Rules
	closed bool

	onChange func()                 // runs after the status or the profiles change
	setRules func(auto.Rules) error // nil installs the keyboard hook; tests record instead
	onBoards func([]BoardInfo)      // test hook: runs after the keyboard list changes
}

// notify runs onChange on its own goroutine, so the caller may hold mu.
func (a *App) notify() {
	if a.onChange != nil {
		go a.onChange()
	}
}

// emit tells the window and the tray about the status. The caller holds mu.
// The window only ever hears about the board it is showing.
func (a *App) emit() {
	if b := a.boards[a.cur]; b != nil && a.ui != nil && !a.closed {
		a.ui.Event.Emit("status", b.status)
	}
	a.notify()
}

// emitBoards tells the window that the keyboard list changed. It takes no
// lock: the caller passes what it read while holding mu, so the window call
// never waits on the mutex.
func (a *App) emitBoards(boards []BoardInfo) {
	if a.ui != nil && !a.closed {
		a.ui.Event.Emit("boards", boards)
	}
	if a.onBoards != nil {
		a.onBoards(boards)
	}
}

// trayItem is a title or a profile the tray menu can turn on.
type trayItem struct {
	Section string // board ID the item belongs to
	Title   bool   // a disabled heading for the board
	Slot    int
	Name    string
	Active  bool
}

// tray lists one section per connected keyboard, by slot, and the tooltip.
func (a *App) tray() ([]trayItem, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var items []trayItem
	var parts []string
	anyConnected := false
	for _, id := range a.order {
		b := a.boards[id]
		if !b.status.Connected {
			parts = append(parts, b.drv.name()+": desconectado")
			continue
		}
		anyConnected = true
		items = append(items, trayItem{Section: id, Title: true, Name: b.drv.name()})
		for s := range profile.Slots {
			if p := b.cfg.Profile(s); p != nil && slices.Contains(b.cfg.Written, s) {
				items = append(items, trayItem{Section: id, Slot: s, Name: p.Name, Active: s == b.status.Active})
			}
		}
		part := b.drv.name() + ": "
		if p := b.cfg.Profile(b.status.Active); p != nil {
			part += p.Name
		} else {
			part += "desconectado"
		}
		if b.status.Blocked {
			part += ", automações desligadas no Valorant"
		}
		parts = append(parts, part)
	}
	tip := "SK61: teclado desconectado"
	if anyConnected {
		tip = strings.Join(parts, " · ")
	}
	return items, tip
}

type Status struct {
	Connected bool `json:"connected"`
	Active    int  `json:"active"`
	Blocked   bool `json:"blocked"` // a protected game is open
}

// BoardInfo is what the window needs to offer the keyboard selector.
type BoardInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
}

type State struct {
	Config    profile.Config `json:"config"`
	Keys      []kb.Key       `json:"keys"`
	Groups    []kb.Group     `json:"groups"`
	Status    Status         `json:"status"`
	Autostart bool           `json:"autostart"`
	Board     string         `json:"board"`
	Boards    []BoardInfo    `json:"boards"`
}

// boardsLocked lists the keyboards the window selector offers. The caller holds mu.
func (a *App) boardsLocked() []BoardInfo {
	var out []BoardInfo
	for _, id := range a.order {
		x := a.boards[id]
		out = append(out, BoardInfo{ID: x.drv.id(), Name: x.drv.name(), Connected: x.status.Connected})
	}
	return out
}

// stateLocked reads the window state of the current board. The caller holds mu.
func (a *App) stateLocked() State {
	b := a.boards[a.cur]
	st := State{Config: b.cfg, Keys: b.drv.Keys(), Groups: b.drv.Groups(), Status: b.status, Board: b.drv.id(), Boards: a.boardsLocked()}
	if a.ui != nil {
		s, _ := a.ui.Autostart.Status()
		st.Autostart = s.Enabled
	}
	return st
}

func (a *App) State() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stateLocked()
}

// SelectBoard changes the board the window shows.
func (a *App) SelectBoard(id string) (State, error) {
	a.mu.Lock()
	if a.boards[id] == nil {
		a.mu.Unlock()
		return State{}, errors.New("teclado desconhecido")
	}
	prev := a.cur
	a.cur = id
	st := a.stateLocked()
	a.emit()
	a.mu.Unlock()
	// The monitor belongs to the keyboard on screen; leaving it stops it.
	if prev != id {
		if b := a.boards[prev]; b != nil {
			if h, ok := b.drv.(hallDriver); ok {
				_ = h.StopMonitor()
			}
		}
	}
	return st, nil
}

// lookup finds a board by ID. It never reads or changes the board the window
// shows.
func (a *App) lookup(id string) (*board, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b := a.boards[id]
	if b == nil {
		return nil, errors.New("teclado desconhecido")
	}
	return b, nil
}

// Save stores a keyboard's configuration on the PC. It does not touch the
// keyboard.
func (a *App) Save(id string, c profile.Config) error {
	b, err := a.lookup(id)
	if err != nil {
		return err
	}
	if err := c.Check(); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := b.drv.Check(&c); err != nil {
		return err
	}
	c.Written = b.cfg.Written
	c.MacroSlots = b.cfg.MacroSlots
	for i := range c.Profiles {
		for j, g := range c.Profiles[i].Games {
			c.Profiles[i].Games[j] = strings.ToLower(g)
		}
	}
	b.cfg = c
	if c.Profile(b.manual) == nil {
		b.manual = 0
	}
	if c.Profile(b.status.Active) == nil {
		b.status.Active = b.manual
	}
	a.apply()
	a.notify()
	return c.Save(b.path)
}

// SetLook applies the window theme and the animation switch to every keyboard
// and saves each file, so the next start opens the same way whichever board
// the window shows. Theme and animations belong to the app, not to a keyboard.
func (a *App) SetLook(dark, still bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, id := range a.order {
		b := a.boards[id]
		b.cfg.Dark, b.cfg.Still = dark, still
		if err := b.cfg.Save(b.path); err != nil {
			return err
		}
	}
	return nil
}

// Write stores a profile in the named keyboard and turns it on.
func (a *App) Write(id string, slot int) error {
	b, err := a.lookup(id)
	if err != nil {
		return err
	}
	a.mu.Lock()
	c := b.cfg
	a.mu.Unlock()
	if err := b.drv.Write(&c, slot); err != nil {
		return err
	}
	a.mu.Lock()
	b.cfg.MacroSlots = c.MacroSlots
	a.mu.Unlock()
	return a.use(b, slot)
}

// Restore gives a slot of the named keyboard its factory keys back.
func (a *App) Restore(id string, slot int) error {
	b, err := a.lookup(id)
	if err != nil {
		return err
	}
	if slot < 0 || slot >= profile.Slots {
		return errors.New("perfil não encontrado")
	}
	if err := b.drv.Restore(slot); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	b.layer = byte(slot + 1)
	// The slot no longer holds this app's profile, so it must not switch to it.
	b.cfg.Written = slices.DeleteFunc(slices.Clone(b.cfg.Written), func(s int) bool { return s == slot })
	a.notify()
	return b.cfg.Save(b.path)
}

func (a *App) use(b *board, slot int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	b.manual, b.status.Active, b.layer = slot, slot, byte(slot+1)
	if !slices.Contains(b.cfg.Written, slot) {
		b.cfg.Written = append(slices.Clone(b.cfg.Written), slot)
	}
	a.apply()
	a.emit()
	return b.cfg.Save(b.path)
}

// Use turns on a profile that is already in the named keyboard.
func (a *App) Use(id string, slot int) error {
	b, err := a.lookup(id)
	if err != nil {
		return err
	}
	a.mu.Lock()
	written := slices.Contains(b.cfg.Written, slot)
	a.mu.Unlock()
	if !written {
		return errors.New("grave este perfil no teclado primeiro")
	}
	if err := b.drv.SetLayer(slot); err != nil {
		return err
	}
	return a.use(b, slot)
}

// Device identifies the named keyboard. It changes nothing on it.
func (a *App) Device(id string) (any, error) {
	b, err := a.lookup(id)
	if err != nil {
		return nil, err
	}
	return b.drv.Device()
}

// hall returns the Hall-effect driver of a board, or the message the SK61
// deserves for a FUN60-only call.
func hall(b *board) (hallDriver, error) {
	if h, ok := b.drv.(hallDriver); ok {
		return h, nil
	}
	return nil, errors.New("função só disponível no FUN60 Pro")
}

// ReadMagnet reads the magnetic settings of a profile from the keyboard.
func (a *App) ReadMagnet(id string, slot int) (profile.Magnet, error) {
	b, err := a.lookup(id)
	if err != nil {
		return profile.Magnet{}, err
	}
	h, err := hall(b)
	if err != nil {
		return profile.Magnet{}, err
	}
	return h.ReadMagnet(slot)
}

// ReadOptions reads polling, debounce and the keyboard-wide options.
func (a *App) ReadOptions(id string) (fun60.Options, error) {
	b, err := a.lookup(id)
	if err != nil {
		return fun60.Options{}, err
	}
	h, err := hall(b)
	if err != nil {
		return fun60.Options{}, err
	}
	return h.ReadOptions()
}

// WriteOptions applies the keyboard-wide options at once.
func (a *App) WriteOptions(id string, o fun60.Options) error {
	b, err := a.lookup(id)
	if err != nil {
		return err
	}
	h, err := hall(b)
	if err != nil {
		return err
	}
	return h.WriteOptions(o)
}

// Calibrate starts or stops one calibration step: "min" with the keys released
// or "max" with the keys pressed to the bottom.
func (a *App) Calibrate(id, step string, start bool) error {
	if step != "min" && step != "max" {
		return errors.New(`passo inválido: use "min" ou "max"`)
	}
	b, err := a.lookup(id)
	if err != nil {
		return err
	}
	h, err := hall(b)
	if err != nil {
		return err
	}
	return h.Calibrate(step, start)
}

// DepthEvent is one key's live travel, for the key test on screen.
type DepthEvent struct {
	Key int     `json:"key"`
	MM  float64 `json:"mm"`
}

// StartMonitor follows the key depth of the named keyboard and emits "depth"
// events. Each key emits at most 60 times per second.
func (a *App) StartMonitor(id string) error {
	b, err := a.lookup(id)
	if err != nil {
		return err
	}
	h, err := hall(b)
	if err != nil {
		return err
	}
	last := map[int]time.Time{}
	var mu sync.Mutex
	return h.StartMonitor(func(key int, mm float64) {
		now := time.Now()
		mu.Lock()
		if t, ok := last[key]; ok && now.Sub(t) < time.Second/60 {
			mu.Unlock()
			return
		}
		last[key] = now
		mu.Unlock()

		a.mu.Lock()
		ui := a.ui
		live := ui != nil && !a.closed
		a.mu.Unlock()
		if live {
			ui.Event.Emit("depth", DepthEvent{Key: key, MM: mm})
		}
	})
}

// StopMonitor stops the depth reports and leaves 0x1B off.
func (a *App) StopMonitor(id string) error {
	b, err := a.lookup(id)
	if err != nil {
		return err
	}
	h, err := hall(b)
	if err != nil {
		return err
	}
	return h.StopMonitor()
}

// profileFile is an exported profile plus the macros it uses, so it can be
// imported on another machine.
type profileFile struct {
	Profile profile.Profile `json:"profile"`
	Macros  []profile.Macro `json:"macros"`
}

// usedMacros lists the macros a profile references, in ID order so the same
// profile always exports the same bytes.
func usedMacros(c *profile.Config, p *profile.Profile) []profile.Macro {
	seen := map[string]bool{}
	var ids []string
	collect := func(keys map[int]string) {
		for _, a := range keys {
			if id, ok := strings.CutPrefix(a, "macro:"); ok && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	collect(p.Keys)
	collect(p.Fn)
	slices.Sort(ids)
	var out []profile.Macro
	for _, id := range ids {
		if i := slices.IndexFunc(c.Macros, func(m profile.Macro) bool { return m.ID == id }); i >= 0 {
			out = append(out, c.Macros[i])
		}
	}
	return out
}

// buildExport returns the JSON document of one profile and its macros.
func buildExport(c *profile.Config, slot int) ([]byte, error) {
	p := c.Profile(slot)
	if p == nil {
		return nil, errors.New("perfil não encontrado")
	}
	return json.MarshalIndent(profileFile{Profile: *p, Macros: usedMacros(c, p)}, "", "  ")
}

// mergeImport builds the configuration that results from importing raw into a
// slot. It keeps the slot, gives colliding macros new IDs and validates the
// result with the app's rules and the keyboard's.
func mergeImport(base profile.Config, slot int, raw []byte, check func(*profile.Config) error) (profile.Config, error) {
	var doc struct {
		Profile *profile.Profile `json:"profile"`
		Macros  []profile.Macro  `json:"macros"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Profile == nil {
		return base, errors.New("arquivo de perfil inválido")
	}
	p := *doc.Profile
	p.Slot = slot

	ids := map[string]bool{}
	for _, m := range base.Macros {
		ids[m.ID] = true
	}
	rename := map[string]string{}
	var add []profile.Macro
	for _, m := range doc.Macros {
		id := m.ID
		if ids[id] {
			for n := 2; ; n++ {
				cand := fmt.Sprintf("%s-%d", m.ID, n)
				if !ids[cand] {
					id = cand
					break
				}
			}
		}
		ids[id] = true
		if id != m.ID {
			rename[m.ID] = id
		}
		m.ID = id
		add = append(add, m)
	}
	rewrite := func(keys map[int]string) map[int]string {
		out := make(map[int]string, len(keys))
		for k, v := range keys {
			if mid, ok := strings.CutPrefix(v, "macro:"); ok {
				if newID, ok := rename[mid]; ok {
					v = "macro:" + newID
				}
			}
			out[k] = v
		}
		return out
	}
	p.Keys = rewrite(p.Keys)
	p.Fn = rewrite(p.Fn)

	out := base
	out.Profiles = slices.Clone(base.Profiles)
	replaced := false
	for i := range out.Profiles {
		if out.Profiles[i].Slot == slot {
			out.Profiles[i] = p
			replaced = true
		}
	}
	if !replaced {
		out.Profiles = append(out.Profiles, p)
	}
	out.Macros = append(slices.Clone(base.Macros), add...)
	if err := out.Check(); err != nil {
		return base, err
	}
	if check != nil {
		if err := check(&out); err != nil {
			return base, err
		}
	}
	return out, nil
}

// ExportProfile asks for a file, writes the profile there and returns the
// path. The macros the profile uses go with it.
func (a *App) ExportProfile(id string, slot int) (string, error) {
	b, err := a.lookup(id)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	c := b.cfg
	a.mu.Unlock()
	raw, err := buildExport(&c, slot)
	if err != nil {
		return "", err
	}
	name := "perfil.json"
	if p := c.Profile(slot); p != nil && p.Name != "" {
		name = p.Name + ".json"
	}
	path, err := a.ui.Dialog.SaveFile().AddFilter("Perfis", "*.json").SetFilename(name).PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// ImportProfile asks for a file, validates it and puts it in the slot, keeping
// the slot number and merging the macros.
func (a *App) ImportProfile(id string, slot int) error {
	b, err := a.lookup(id)
	if err != nil {
		return err
	}
	path, err := a.ui.Dialog.OpenFile().CanChooseFiles(true).AddFilter("Perfis", "*.json").PromptForSingleSelection()
	if err != nil || path == "" {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	a.mu.Lock()
	c := b.cfg
	a.mu.Unlock()
	c, err = mergeImport(c, slot, raw, b.drv.Check)
	if err != nil {
		return err
	}
	a.mu.Lock()
	b.cfg = c
	a.mu.Unlock()
	if err := c.Save(b.path); err != nil {
		return err
	}
	a.notify()
	return nil
}

func (a *App) Programs() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return openPrograms()
}

func (a *App) PickProgram() (string, error) {
	p, err := a.ui.Dialog.OpenFile().CanChooseFiles(true).AddFilter("Programas", "*.exe").PromptForSingleSelection()
	if err != nil || p == "" {
		return "", err
	}
	return strings.ToLower(filepath.Base(p)), nil
}

func (a *App) SetAutostart(on bool) error {
	if on {
		return a.ui.Autostart.EnableWithOptions(application.AutostartOptions{Arguments: []string{hiddenFlag}})
	}
	return a.ui.Autostart.Disable()
}

// leader is the keyboard whose active profile drives the automations: the
// SK61 when it is plugged in, else the FUN60, else the SK61. The caller holds mu.
func (a *App) leader() *board {
	sk := a.boards[sk61ID]
	if sk != nil && sk.status.Connected {
		return sk
	}
	if fn := a.boards[fun60ID]; fn != nil && fn.status.Connected {
		return fn
	}
	return sk
}

// apply puts the leader's active profile automations in place. The caller holds mu.
func (a *App) apply() {
	var r auto.Rules
	if b := a.leader(); b != nil {
		if p := b.cfg.Profile(b.status.Active); p != nil && !b.status.Blocked && !a.closed {
			r = p.Rules()
		}
	}
	if r.Empty() && a.rules.Empty() || reflect.DeepEqual(r, a.rules) {
		return
	}
	set := auto.Set
	if a.setRules != nil {
		set = a.setRules
	}
	if set(r) == nil {
		a.rules = r
	}
}

// target is the slot for the program in front. Only profiles this app has
// written to the keyboard take over by themselves.
func target(c *profile.Config, program string, manual int) int {
	for _, p := range c.Profiles {
		if program != "" && slices.Contains(p.Games, program) && slices.Contains(c.Written, p.Slot) {
			return p.Slot
		}
	}
	return manual
}

func (a *App) look() {
	procs := processes()
	blocked := false
	for _, n := range procs {
		blocked = blocked || profile.IsProtected(n)
	}
	program := foreground(procs)
	for _, id := range a.order {
		b := a.boards[id]
		a.step(b, program, blocked, b.drv.Present())
	}
}

// step brings one board's profile and layer in line with the program in front.
func (a *App) step(b *board, program string, blocked, connected bool) {
	a.mu.Lock()
	old := b.status
	b.status.Connected, b.status.Blocked = connected, blocked
	if !connected {
		b.layer = 0 // it may come back on any layer
	}
	a.apply() // first, so a protected game never waits for the keyboard
	slot := target(&b.cfg, program, b.manual)
	layer := byte(slot + 1)
	sync := connected && layer != b.layer && slices.Contains(b.cfg.Written, slot)
	a.mu.Unlock()

	if sync {
		if b.drv.SetLayer(slot) != nil {
			slot = old.Active // busy: try again on the next look
		} else {
			a.mu.Lock()
			b.layer = layer
			a.mu.Unlock()
		}
	}

	a.mu.Lock()
	if b.status.Active == old.Active && b.cfg.Profile(slot) != nil {
		b.status.Active = slot
		a.apply()
	}
	changed, connectedChanged := b.status != old, b.status.Connected != old.Connected
	if changed {
		if b.drv.id() == a.cur {
			a.emit()
		} else {
			a.notify()
		}
	}
	var boards []BoardInfo
	if connectedChanged {
		boards = a.boardsLocked()
	}
	a.mu.Unlock()

	// A keyboard plugged or unplugged, on screen or not, changes the selector.
	if connectedChanged {
		a.emitBoards(boards)
	}
}

func (a *App) watch() {
	for {
		a.look()
		time.Sleep(time.Second)
	}
}

func (a *App) shutdown() {
	a.mu.Lock()
	ids := slices.Clone(a.order)
	a.mu.Unlock()
	// Stop the hardware without holding the lock, so a slow keyboard never
	// blocks the window.
	for _, id := range ids {
		if b := a.boards[id]; b != nil {
			if h, ok := b.drv.(hallDriver); ok {
				_ = h.StopMonitor()
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.apply()
}
