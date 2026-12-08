package fun60

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"sk61/internal/profile"
)

// Magnetic settings and keyboard options of the FUN60 Pro.
//
// Magnetic values follow the active profile: SET_PROFILE must be sent before
// reading or writing another profile. Distances are in millimetres and the
// raw values are in the firmware's precision units.

const (
	maxTravelMM = 3.3
	// magnet16Pages is how many pages a 16-bit sub-command spans (32 positions
	// per page), and magnet8Pages the pages of an 8-bit one (64 per page).
	magnet16Pages = 4
	magnet8Pages  = 2
)

const (
	opSetMagnet       = 0x65
	opGetMagnet       = 0xE5
	opSetPolling      = 0x03
	opGetPolling      = 0x83
	opSetDebounce     = 0x06
	opGetDebounce     = 0x86
	opSetOptions      = 0x09
	opGetOptions      = 0x89
	opSetMagnetReport = 0x1B
	opCalibMin        = 0x1C
	opCalibMax        = 0x1E
	opGetFeatureList  = 0xE6
)

// 16-bit magnetic sub-commands (LE, 32 positions per page) and the 8-bit ones.
var (
	magnetSubs16 = []byte{0, 1, 2, 3, 6}
	magnetSubs8  = []byte{7, 9, 0xFB}
)

// The magnetic types live in the profile package, where a profile keeps them.
// The aliases keep this package's API unchanged.
type KeyMagnet = profile.KeyMagnet

type Magnet = profile.Magnet

// Precision is the number of magnetic units per millimetre, following the
// official driver's rule.
func Precision(version uint16, featureList []byte) int {
	if len(featureList) >= 3 && featureList[1] == 0xAA {
		switch featureList[2] {
		case 1:
			return 200
		case 2:
			return 1000
		}
		return 100
	}
	switch {
	case version >= 1280:
		return 200
	case version >= 768:
		return 100
	}
	return 10
}

func precisionOf(p port) (int, error) {
	d, err := p.get(opGetVersion)
	if err != nil {
		return 0, err
	}
	if len(d) < 9 || d[0] != opGetVersion {
		return 0, errors.New("resposta inesperada do teclado")
	}
	version := binary.LittleEndian.Uint16(d[7:9])
	features, err := p.get(opGetFeatureList)
	if err != nil {
		features = nil
	}
	return Precision(version, features), nil
}

func currentProfile(p port) (byte, error) {
	d, err := p.get(opGetProfile)
	if err != nil {
		return 0, err
	}
	if len(d) < 2 || d[0] != opGetProfile {
		return 0, errors.New("resposta inesperada do teclado")
	}
	return d[1], nil
}

// readTable reads every page of a magnetic sub-command.
func readTable(p port, sub byte, cell, pages int) ([]byte, error) {
	size := matrixPositions * cell
	data := make([]byte, 0, size)
	var prev []byte
	for page := 0; page < pages && len(data) < size; page++ {
		chunk, err := readFresh(p, opGetMagnet, []byte{sub, 1, byte(page)}, prev, len(data) > 0)
		if err != nil {
			return nil, err
		}
		data = append(data, chunk...)
		prev = chunk
	}
	if len(data) < size {
		return nil, errors.New("leitura magnética incompleta do teclado")
	}
	return data[:size], nil
}

// logicToKey maps a matrix position to an app key ID.
var logicToKey = func() map[int]int {
	m := make(map[int]int, len(Keys))
	for _, k := range Keys {
		m[k.Logic] = k.ID
	}
	return m
}()

// fnKeyID is the app ID of the Fn key, the one the firmware owns.
var fnKeyID = func() int {
	for _, k := range Keys {
		if k.Logic == fnPosition {
			return k.ID
		}
	}
	return -1
}()

// readMagnetActive reads the magnetic tables of the active profile.
func readMagnetActive(p port) (Magnet, error) {
	precision, err := precisionOf(p)
	if err != nil {
		return Magnet{}, err
	}
	tables := map[byte][]byte{}
	for _, sub := range magnetSubs16 {
		t, err := readTable(p, sub, 2, magnet16Pages)
		if err != nil {
			return Magnet{}, err
		}
		tables[sub] = t
	}
	for _, sub := range magnetSubs8 {
		t, err := readTable(p, sub, 1, magnet8Pages)
		if err != nil {
			return Magnet{}, err
		}
		tables[sub] = t
	}
	u16 := func(sub byte, pos int) uint16 {
		return binary.LittleEndian.Uint16(tables[sub][pos*2:])
	}
	mm := func(sub byte, pos int) float64 {
		return float64(u16(sub, pos)) / float64(precision)
	}
	m := Magnet{Keys: make(map[int]KeyMagnet, len(Keys))}
	for _, k := range Keys {
		pos := k.Logic
		mode := tables[7][pos]
		partner := -1
		if raw := tables[9][pos]; raw != 0xFF {
			if id, ok := logicToKey[int(raw)]; ok {
				partner = id
			}
		}
		m.Keys[k.ID] = KeyMagnet{
			Press:      mm(0, pos),
			Release:    mm(1, pos),
			RTPress:    mm(2, pos),
			RTRelease:  mm(3, pos),
			BottomDead: mm(6, pos),
			TopDead:    float64(tables[0xFB][pos]) / float64(precision),
			RT:         mode&0x80 != 0,
			Mode:       mode & 7,
			Partner:    partner,
		}
	}
	return m, nil
}

// readMagnet reads a profile's magnetic settings and puts the previously
// active profile back at the end.
func readMagnet(p port, slot int) (Magnet, error) {
	if slot < 0 || slot >= profile.Slots {
		return Magnet{}, fmt.Errorf("espaço %d inválido: use de 0 a %d", slot, profile.Slots-1)
	}
	prev, err := currentProfile(p)
	if err != nil {
		return Magnet{}, err
	}
	if err := p.set(setProfileCmd(byte(slot))); err != nil {
		return Magnet{}, err
	}
	pause()
	m, err := readMagnetActive(p)
	if restoreErr := p.set(setProfileCmd(prev)); restoreErr != nil && err == nil {
		err = restoreErr
	}
	pause()
	return m, err
}

// mmToUnits converts millimetres to precision units, rounding and clamping to
// the 0..3.3 mm travel.
func mmToUnits(mm float64, precision int) uint16 {
	u := int(math.Round(mm * float64(precision)))
	limit := int(math.Round(maxTravelMM * float64(precision)))
	u = min(max(u, 0), limit)
	return uint16(u)
}

func partnerPosition(id int) (byte, error) {
	if id < 0 {
		return 0xFF, nil
	}
	k := KeyByID(id)
	if k == nil {
		return 0, fmt.Errorf("tecla parceira %d desconhecida", id)
	}
	return byte(k.Logic), nil
}

// magnetCmd is one SET_MULTI_MAGNETISM: [0x65, sub, 0, pos, commit, 0, 0, chk, value].
func magnetCmd(sub, pos byte, value uint16, wide bool, commit bool) []byte {
	r := command()
	r[0], r[1], r[3] = opSetMagnet, sub, pos
	if commit {
		r[4] = 1
	}
	finish7(r)
	if wide {
		binary.LittleEndian.PutUint16(r[8:], value)
	} else {
		r[8] = byte(value)
	}
	return r
}

// checkSnapTap refuses native Snap Tap in a Valorant profile.
func checkSnapTap(p *profile.Profile, m Magnet) error {
	if !p.Protected() {
		return nil
	}
	for _, k := range m.Keys {
		if k.Mode == 7 && k.Partner >= 0 {
			return errors.New("Snap Tap no teclado não é permitido em perfis do Valorant")
		}
	}
	return nil
}

// withPairs makes both sides of every Snap Tap pair point at each other, as
// the keyboard expects. A key that leaves a pair also frees its old partner,
// unless the caller set that partner explicitly to something else, so the
// keyboard never keeps half a pair.
func withPairs(want, cur Magnet) (map[int]KeyMagnet, error) {
	out := make(map[int]KeyMagnet, len(want.Keys))
	for id, k := range want.Keys {
		out[id] = k
	}
	for id, w := range want.Keys {
		c, ok := cur.Keys[id]
		if !ok || c.Mode != 7 || c.Partner < 0 {
			continue
		}
		if w.Mode == 7 && w.Partner == c.Partner {
			continue
		}
		old := c.Partner
		if wp, set := want.Keys[old]; set && !(wp.Mode == 7 && wp.Partner == id) {
			continue
		}
		freed, ok := out[old]
		if !ok {
			if freed, ok = cur.Keys[old]; !ok {
				continue
			}
		}
		freed.Mode, freed.Partner = 0, -1
		out[old] = freed
	}
	for id, k := range want.Keys {
		if k.Mode != 7 || k.Partner < 0 {
			continue
		}
		if KeyByID(id) == nil || KeyByID(k.Partner) == nil {
			return nil, fmt.Errorf("Snap Tap com parceiro inválido na tecla %d", id)
		}
		partner, ok := out[k.Partner]
		if !ok {
			partner, ok = cur.Keys[k.Partner]
			if !ok {
				return nil, fmt.Errorf("tecla parceira %d desconhecida", k.Partner)
			}
		}
		partner.Mode = 7
		partner.Partner = id
		out[k.Partner] = partner
	}
	return out, nil
}

// writeMagnet stores the magnetic settings of a profile, writing only what
// changed and checking the read-back.
func writeMagnet(p port, slot int, want Magnet) error {
	if slot < 0 || slot >= profile.Slots {
		return fmt.Errorf("espaço %d inválido: use de 0 a %d", slot, profile.Slots-1)
	}
	if err := p.set(setProfileCmd(byte(slot))); err != nil {
		return err
	}
	pause()
	precision, err := precisionOf(p)
	if err != nil {
		return err
	}
	cur, err := readMagnetActive(p)
	if err != nil {
		return err
	}
	desired, err := withPairs(want, cur)
	if err != nil {
		return err
	}

	var cmds [][]byte
	for _, k := range Keys {
		if k.Logic == fnPosition {
			continue
		}
		w, ok := desired[k.ID]
		if !ok {
			continue
		}
		if w.Mode > 7 {
			return fmt.Errorf("modo %d inválido na tecla %s: use de 0 a 7", w.Mode, k.Name)
		}
		partner, err := partnerPosition(w.Partner)
		if err != nil {
			return fmt.Errorf("%s: %w", k.Name, err)
		}
		c := cur.Keys[k.ID]
		curPartner, _ := partnerPosition(c.Partner)
		mode := w.Mode
		if w.RT {
			mode |= 0x80
		}
		curMode := c.Mode
		if c.RT {
			curMode |= 0x80
		}
		fields := []struct {
			sub        byte
			value, old uint16
			wide       bool
		}{
			{0, mmToUnits(w.Press, precision), mmToUnits(c.Press, precision), true},
			{1, mmToUnits(w.Release, precision), mmToUnits(c.Release, precision), true},
			{2, mmToUnits(w.RTPress, precision), mmToUnits(c.RTPress, precision), true},
			{3, mmToUnits(w.RTRelease, precision), mmToUnits(c.RTRelease, precision), true},
			{6, mmToUnits(w.BottomDead, precision), mmToUnits(c.BottomDead, precision), true},
			{0xFB, mmToUnits(w.TopDead, precision), mmToUnits(c.TopDead, precision), false},
			{7, uint16(mode), uint16(curMode), false},
			{9, uint16(partner), uint16(curPartner), false},
		}
		for _, f := range fields {
			if !f.wide && f.value > 0xFF {
				return fmt.Errorf("%s: zona morta de cima grande demais para o teclado (máximo %.2f mm)",
					k.Name, float64(0xFF)/float64(precision))
			}
			if f.value == f.old {
				continue
			}
			cmds = append(cmds, magnetCmd(f.sub, byte(k.Logic), f.value, f.wide, false))
		}
	}
	if len(cmds) > 0 {
		cmds[len(cmds)-1][4] = 1
		for _, c := range cmds {
			if err := p.set(c); err != nil {
				return err
			}
			pause()
		}
	}

	got, err := readMagnetActive(p)
	if err != nil {
		return err
	}
	for id, w := range desired {
		if id == fnKeyID {
			continue
		}
		k, ok := got.Keys[id]
		if !ok {
			continue
		}
		if mmToUnits(w.Press, precision) != mmToUnits(k.Press, precision) ||
			mmToUnits(w.Release, precision) != mmToUnits(k.Release, precision) ||
			mmToUnits(w.RTPress, precision) != mmToUnits(k.RTPress, precision) ||
			mmToUnits(w.RTRelease, precision) != mmToUnits(k.RTRelease, precision) ||
			mmToUnits(w.BottomDead, precision) != mmToUnits(k.BottomDead, precision) ||
			mmToUnits(w.TopDead, precision) != mmToUnits(k.TopDead, precision) ||
			w.Mode != k.Mode || w.RT != k.RT || w.Partner != k.Partner {
			name := fmt.Sprintf("%d", id)
			if key := KeyByID(id); key != nil {
				name = key.Name
			}
			return fmt.Errorf("o teclado não confirmou os valores magnéticos da tecla %s", name)
		}
	}
	return nil
}

// --- Keyboard options --------------------------------------------------------

// Options are the keyboard-wide settings the driver exposes.
type Options struct {
	Polling      int
	Debounce     int
	AntiMistouch bool
	RTStab       int
	WASDSwap     bool
}

var pollingRates = []int{8000, 4000, 2000, 1000, 500, 250, 125}

func pollingCode(rate int) (byte, error) {
	for code, r := range pollingRates {
		if r == rate {
			return byte(code), nil
		}
	}
	return 0, fmt.Errorf("polling %d inválido: use 8000, 4000, 2000, 1000, 500, 250 ou 125 Hz", rate)
}

func pollingRate(code int) (int, error) {
	if code < 0 || code >= len(pollingRates) {
		return 0, fmt.Errorf("o teclado devolveu o polling %d, que o app não conhece", code)
	}
	return pollingRates[code], nil
}

func readOptionsRaw(p port) (Options, []byte, error) {
	d, err := p.get(opGetPolling)
	if err != nil {
		return Options{}, nil, err
	}
	if len(d) < 2 || d[0] != opGetPolling {
		return Options{}, nil, errors.New("resposta inesperada do polling")
	}
	rate, err := pollingRate(int(d[1]))
	if err != nil {
		return Options{}, nil, err
	}
	d, err = p.get(opGetDebounce)
	if err != nil {
		return Options{}, nil, err
	}
	if len(d) < 2 || d[0] != opGetDebounce {
		return Options{}, nil, errors.New("resposta inesperada do debounce")
	}
	debounce := int(d[1])
	raw, err := p.get(opGetOptions)
	if err != nil {
		return Options{}, nil, err
	}
	if len(raw) < 6 || raw[0] != opGetOptions {
		return Options{}, nil, errors.New("resposta inesperada das opções")
	}
	o := Options{
		Polling:      rate,
		Debounce:     debounce,
		AntiMistouch: raw[3] != 0,
		RTStab:       int(raw[4]),
		WASDSwap:     raw[5] != 0,
	}
	return o, raw, nil
}

// readOptions reads polling, debounce and the option bytes.
func readOptions(p port) (Options, error) {
	o, _, err := readOptionsRaw(p)
	return o, err
}

func setOneByte(op, value byte) []byte {
	r := command()
	r[0], r[1] = op, value
	return finish7(r)
}

// writeOptions reads the current settings, changes them and stores them back,
// then reads again to confirm.
func writeOptions(p port, o Options) error {
	code, err := pollingCode(o.Polling)
	if err != nil {
		return err
	}
	if o.RTStab < 0 || o.RTStab > 5 {
		return errors.New("RT Stab deve ficar entre 0 e 5")
	}
	if o.Debounce < 0 || o.Debounce > 255 {
		return errors.New("debounce deve ficar entre 0 e 255")
	}
	_, raw, err := readOptionsRaw(p)
	if err != nil {
		return err
	}
	if err := p.set(setOneByte(opSetPolling, code)); err != nil {
		return err
	}
	pause()
	if err := p.set(setOneByte(opSetDebounce, byte(o.Debounce))); err != nil {
		return err
	}
	pause()
	r := command()
	r[0] = opSetOptions
	r[1], r[2] = raw[1], raw[2] // keep SO and the Fn layer
	if o.AntiMistouch {
		r[3] = 1
	}
	r[4] = byte(o.RTStab)
	if o.WASDSwap {
		r[5] = 1
	}
	finish7(r)
	if err := p.set(r); err != nil {
		return err
	}
	pause()
	got, err := readOptions(p)
	if err != nil {
		return err
	}
	if got != o {
		return errors.New("o teclado não confirmou os ajustes do polling, debounce e opções")
	}
	return nil
}

// --- Calibration and live depth ----------------------------------------------

func calibrate(p port, op byte, start bool) error {
	r := command()
	r[0] = op
	if start {
		r[1] = 1
	}
	finish7(r)
	if err := p.set(r); err != nil {
		return err
	}
	pause()
	return nil
}

func depthReportCmd(on bool) []byte {
	r := command()
	r[0] = opSetMagnetReport
	if on {
		r[1] = 1
	}
	return finish7(r)
}

// parseDepth decodes one input report: `05 1B lo hi posição`. It returns the
// app key ID and the depth in precision units.
func parseDepth(r []byte) (keyID, units int, ok bool) {
	if len(r) < 5 || r[1] != opSetMagnetReport {
		return 0, 0, false
	}
	id, found := logicToKey[int(r[4])]
	if !found {
		return 0, 0, false
	}
	return id, int(r[2]) | int(r[3])<<8, true
}

// reportReader is the input collection's read side, so Monitor can be tested
// without a keyboard.
type reportReader interface {
	read([]byte) (int, error)
	close() error
}

// lockedPort serialises the commands of a live test with the other keyboard
// calls, but only while a command is in flight: the wait for the reports uses
// another handle and must not hold the lock.
type lockedPort struct{ port }

func (l lockedPort) set(r []byte) error {
	mu.Lock()
	defer mu.Unlock()
	return l.port.set(r)
}

func (l lockedPort) get(cmd byte, args ...byte) ([]byte, error) {
	mu.Lock()
	defer mu.Unlock()
	return l.port.get(cmd, args...)
}

// monitorWith turns the depth reports on, hands them to depth and always turns
// them off again.
func monitorWith(p port, ctx context.Context, depth func(keyID int, mm float64), open func() (reportReader, error)) error {
	return monitorReady(p, ctx, depth, nil, open)
}

// monitorReady is monitorWith with a ready callback: it reports once whether
// the reports really started, before waiting for them. The callback may fire
// with an error and then monitorReady returns.
func monitorReady(p port, ctx context.Context, depth func(keyID int, mm float64), ready func(error), open func() (reportReader, error)) error {
	report := func(err error) {
		if ready != nil {
			ready(err)
		}
	}
	precision, err := precisionOf(p)
	if err != nil {
		report(err)
		return err
	}
	if err := p.set(depthReportCmd(true)); err != nil {
		report(err)
		return err
	}
	off := func() error {
		err := p.set(depthReportCmd(false))
		pause()
		return err
	}
	r, err := open()
	if err != nil {
		_ = off()
		report(err)
		return err
	}
	report(nil)
	if r == nil {
		return off()
	}
	defer r.close()
	done := make(chan error, 1)
	go func() {
		buf := make([]byte, 64)
		for {
			n, err := r.read(buf)
			if err != nil {
				done <- err
				return
			}
			if id, units, ok := parseDepth(buf[:n]); ok {
				depth(id, float64(units)/float64(precision))
			}
		}
	}()
	select {
	case <-ctx.Done():
		offErr := off()
		r.close()
		return offErr
	case readErr := <-done:
		offErr := off()
		r.close()
		if offErr != nil {
			return offErr
		}
		return readErr
	}
}
