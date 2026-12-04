package main

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"sk61/internal/auto"
	"sk61/internal/kb"
	"sk61/internal/profile"
)

// App is what the window can call.
type App struct {
	path string
	ui   *application.App

	mu     sync.Mutex
	cfg    profile.Config
	manual int // slot in use when no game is in front
	status Status
	rules  auto.Rules
	closed bool
}

type Status struct {
	Connected bool `json:"connected"`
	Active    int  `json:"active"`
	Blocked   bool `json:"blocked"` // a protected game is open
}

type State struct {
	Config    profile.Config `json:"config"`
	Keys      []kb.Key       `json:"keys"`
	Groups    []kb.Group     `json:"groups"`
	Status    Status         `json:"status"`
	Autostart bool           `json:"autostart"`
}

func (a *App) State() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	st, _ := a.ui.Autostart.Status()
	return State{a.cfg, kb.Keys, kb.Groups, a.status, st.Enabled}
}

// Save stores the configuration on the PC. It does not touch the keyboard.
func (a *App) Save(c profile.Config) error {
	if err := c.Check(); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	c.Written = a.cfg.Written
	for i := range c.Profiles {
		for j, g := range c.Profiles[i].Games {
			c.Profiles[i].Games[j] = strings.ToLower(g)
		}
	}
	a.cfg = c
	if c.Profile(a.manual) == nil {
		a.manual = 0
	}
	if c.Profile(a.status.Active) == nil {
		a.status.Active = a.manual
	}
	a.apply()
	return c.Save(a.path)
}

// Write stores a profile in the keyboard and turns it on.
func (a *App) Write(slot int) error {
	a.mu.Lock()
	c := a.cfg
	a.mu.Unlock()
	reports, err := c.Reports(slot)
	if err != nil {
		return err
	}
	if err := kb.Write(reports); err != nil {
		return err
	}
	return a.use(slot)
}

// Restore gives a slot of the keyboard its factory keys back.
func (a *App) Restore(slot int) error {
	if slot < 0 || slot >= profile.Slots {
		return errors.New("perfil não encontrado")
	}
	return kb.Write(profile.Restore(slot))
}

func (a *App) use(slot int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.manual, a.status.Active = slot, slot
	if !slices.Contains(a.cfg.Written, slot) {
		a.cfg.Written = append(slices.Clone(a.cfg.Written), slot)
	}
	a.apply()
	a.ui.Event.Emit("status", a.status)
	return a.cfg.Save(a.path)
}

// Use turns on a profile that is already in the keyboard.
func (a *App) Use(slot int) error {
	a.mu.Lock()
	written := slices.Contains(a.cfg.Written, slot)
	a.mu.Unlock()
	if !written {
		return errors.New("grave este perfil no teclado primeiro")
	}
	if err := kb.Write(kb.SetLayer(byte(slot + 1))); err != nil {
		return err
	}
	return a.use(slot)
}

// Device identifies the keyboard. It changes nothing on it.
func (a *App) Device() (kb.Info, error) { return kb.Read() }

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

// apply puts the active profile's automations in place. The caller holds mu.
func (a *App) apply() {
	var r auto.Rules
	if p := a.cfg.Profile(a.status.Active); p != nil && !a.status.Blocked && !a.closed {
		r = p.Rules()
	}
	if r.Empty() && a.rules.Empty() || reflect.DeepEqual(r, a.rules) {
		return
	}
	if auto.Set(r) == nil {
		a.rules = r
	}
}

// target is the slot for the program in front.
func target(c *profile.Config, program string, manual int) int {
	for _, p := range c.Profiles {
		if program != "" && slices.Contains(p.Games, program) {
			return p.Slot
		}
	}
	return manual
}

func (a *App) look() {
	procs := processes()
	program := foreground(procs)
	blocked := false
	for _, n := range procs {
		blocked = blocked || profile.IsProtected(n)
	}
	connected := kb.Present()

	a.mu.Lock()
	old := a.status
	a.status.Connected, a.status.Blocked = connected, blocked
	a.apply() // first, so a protected game never waits for the keyboard
	slot := target(&a.cfg, program, a.manual)
	onKeyboard := slices.Contains(a.cfg.Written, slot)
	a.mu.Unlock()

	if slot != old.Active && onKeyboard && connected && kb.Write(kb.SetLayer(byte(slot+1))) != nil {
		slot = old.Active // busy: try again on the next look
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.status.Active == old.Active && a.cfg.Profile(slot) != nil {
		a.status.Active = slot
		a.apply()
	}
	if a.status != old && !a.closed {
		a.ui.Event.Emit("status", a.status)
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
	defer a.mu.Unlock()
	a.closed = true
	a.apply()
}
