package fun60

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"sk61/internal/kb"
	"sk61/internal/profile"
)

// Check finds configurations the FUN60 cannot store safely.
func Check(c *profile.Config) error {
	if c == nil {
		return errors.New("configuração vazia")
	}
	if len(c.Macros) > macroIndexMax {
		return fmt.Errorf("o FUN60 aceita no máximo %d macros, e há %d", macroIndexMax, len(c.Macros))
	}
	for i := range c.Profiles {
		p := &c.Profiles[i]
		if err := checkKeys(c, p, p.Keys); err != nil {
			return err
		}
		if err := checkKeys(c, p, p.Fn); err != nil {
			return err
		}
	}
	for i := range c.Macros {
		m := &c.Macros[i]
		if len(m.Steps) > kb.MaxSteps {
			return fmt.Errorf("%s: o limite é de %d ações", m.Name, kb.MaxSteps)
		}
		for _, s := range m.Steps {
			if _, err := macroKey(s.Hex); err != nil {
				return fmt.Errorf("%s: %w", m.Name, err)
			}
		}
	}
	return nil
}

func checkKeys(c *profile.Config, p *profile.Profile, keys map[int]string) error {
	for _, k := range Keys {
		a, ok := keys[k.ID]
		if !ok || a == "" {
			continue
		}
		if id, ok := strings.CutPrefix(a, "macro:"); ok {
			if findMacro(c, id) < 0 {
				return fmt.Errorf("%s: macro apagada em uso", p.Name)
			}
			continue
		}
		if _, err := ParseAction(a); err != nil {
			return fmt.Errorf("%s: %w", p.Name, err)
		}
	}
	return nil
}

func findMacro(c *profile.Config, id string) int {
	for i := range c.Macros {
		if c.Macros[i].ID == id {
			return i
		}
	}
	return -1
}

// macroSlot is the FUN60 space of a macro. write fills MacroSlots first, so
// the fallback only matters when a caller builds a plan directly.
func macroSlot(c *profile.Config, id string) int {
	if slot, ok := c.MacroSlots[id]; ok {
		return slot
	}
	return findMacro(c, id)
}

// assignMacroSlots pins every macro to its keyboard space. Macros that already
// have one keep it; the others take the lowest free space, so deleting a macro
// never moves the ones already stored in profiles on the keyboard.
func assignMacroSlots(c *profile.Config) {
	live := map[string]bool{}
	for _, m := range c.Macros {
		live[m.ID] = true
	}
	if c.MacroSlots == nil {
		c.MacroSlots = map[string]int{}
	}
	for id := range c.MacroSlots {
		if !live[id] {
			delete(c.MacroSlots, id)
		}
	}
	used := map[int]bool{}
	for _, slot := range c.MacroSlots {
		used[slot] = true
	}
	for _, m := range c.Macros {
		if _, ok := c.MacroSlots[m.ID]; ok {
			continue
		}
		slot := 0
		for used[slot] {
			slot++
		}
		c.MacroSlots[m.ID], used[slot] = slot, true
	}
}

// macroKey turns one macro step into a FUN60 key code. Only plain keys,
// single modifiers and the five mouse buttons are accepted.
func macroKey(s string) (byte, error) {
	v, err := ParseAction(s)
	if err != nil {
		return 0, err
	}
	switch v >> 16 {
	case 0x0200:
		kk, mm := byte(v>>8), byte(v)
		switch {
		case kk == 0 && mm == 0:
			return 0, errors.New("tecla desativada dentro da macro")
		case kk != 0 && mm != 0:
			return 0, errors.New("atalhos não são aceitos dentro de macros")
		case kk == 0:
			return byte(0xE0 + bits.TrailingZeros8(mm)), nil
		default:
			return kk, nil
		}
	case 0x0101:
		if n, ok := mouseButtons[byte(v)]; ok {
			return n, nil
		}
	}
	return 0, errors.New("macros só aceitam teclas e botões do mouse")
}

func macroKind(r kb.Repeat) (byte, error) {
	switch r {
	case kb.RepeatTimes:
		return 0, nil
	case kb.RepeatToggle:
		return 1, nil
	case kb.RepeatHeld:
		return 2, nil
	}
	return 0, errors.New("repetição inválida")
}

// buildMacro returns the pages of one macro. Every page is 56 bytes, and only
// the pages that hold data are sent.
func buildMacro(m profile.Macro, index int) ([][]byte, error) {
	if index < 0 || index >= macroIndexMax {
		return nil, fmt.Errorf("macro %d fora do limite de 0 a %d", index, macroIndexMax-1)
	}
	repeat := 1
	if m.Repeat == kb.RepeatTimes {
		repeat = min(max(m.Times, 1), 65535)
	}
	data := binary.LittleEndian.AppendUint16(nil, uint16(repeat))
	for _, s := range m.Steps {
		key, err := macroKey(s.Hex)
		if err != nil {
			return nil, err
		}
		delay := min(max(s.Delay, 0), 65535)
		down := byte(0)
		if s.Down {
			down = 0x80
		}
		if delay >= 1 && delay <= 127 {
			data = append(data, key, down|byte(delay))
		} else {
			data = append(data, key, down, byte(delay), byte(delay>>8))
		}
	}
	if len(data) > macroBuffer {
		return nil, errors.New("a macro é grande demais para o FUN60")
	}
	pages := (len(data) + pageSize - 1) / pageSize
	if pages == 0 {
		pages = 1
	}
	if pages > macroPagesMax {
		return nil, fmt.Errorf("a macro ocupa %d páginas: o máximo é %d", pages, macroPagesMax)
	}
	out := make([][]byte, 0, pages)
	for i := 0; i < pages; i++ {
		chunk := make([]byte, pageSize)
		copy(chunk, data[i*pageSize:])
		out = append(out, macroCmd(byte(index), byte(i), i == pages-1, chunk))
	}
	return out, nil
}

func rgb(s string) ([3]byte, error) {
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 24)
	if err != nil || len(s) != 7 {
		return [3]byte{}, fmt.Errorf("cor inválida: %q", s)
	}
	return [3]byte{byte(v >> 16), byte(v >> 8), byte(v)}, nil
}

// nativeEffects maps the native FUN60 effect names to their mode numbers, the
// same list as the official driver.
var nativeEffects = map[string]byte{
	"off": 0, "desligada": 0,
	"constante": 1, "constant": 1,
	"respiracao": 2, "breath": 2, "breathing": 2,
	"neon":   3,
	"onda":   4,
	"ripple": 5, "ondulacao": 5,
	"gotas": 6, "raindrop": 6, "raindrops": 6,
	"cobra": 7, "snake": 7,
	"ao toque": 8, "reactive": 8,
	"convergir": 9, "converge": 9,
	"senoide": 10, "sine": 10, "sine wave": 10,
	"caleidoscopio": 11, "kaleidoscope": 11,
	"linhas": 12, "lines": 12, "line wave": 12,
	"imagem": 13, "image": 13, "user picture": 13,
	"laser":    14,
	"circulos": 15, "circles": 15, "circle wave": 15,
	"arco-iris": 16, "rainbow": 16,
	"chuva": 17, "rain": 17, "rain down": 17,
	"meteoro": 18, "meteor": 18,
	"ao toque apagando": 19, "reactive off": 19,
	"musica 3": 20, "music 3": 20, "music patterns": 20,
	"tela": 21, "screen": 21, "screen sync": 21,
	"musica 2": 22, "music 2": 22, "music bars": 22,
	"trem": 23, "train": 23,
	"fogos": 24, "fireworks": 24,
}

var accentFolder = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c",
)

// nativeEffect finds a native effect by its name or by its mode number.
func nativeEffect(effect string) (byte, bool) {
	name := accentFolder.Replace(strings.ToLower(strings.TrimSpace(effect)))
	if name == "" {
		return 0, false
	}
	if v, err := strconv.Atoi(name); err == nil {
		if v >= 0 && v <= 24 {
			return byte(v), true
		}
		return 0, false
	}
	mode, ok := nativeEffects[name]
	return mode, ok
}

// buildLight turns the profile light into SET_LEDPARAM parameters and the
// per-key colors sent with SET_USERPIC.
func buildLight(l profile.Light, slot int) (ledParams, [][3]byte, error) {
	colors := make([][3]byte, matrixPositions)
	for _, k := range Keys {
		s, ok := l.Colors[k.ID]
		if !ok || s == "" {
			continue
		}
		c, err := rgb(s)
		if err != nil {
			return ledParams{}, nil, fmt.Errorf("cor inválida na tecla %d", k.ID)
		}
		colors[k.Logic] = c
	}
	lp := ledParams{
		Speed:      byte(4 - (min(max(l.Speed, 1), 5) - 1)),
		Brightness: byte(max(1, (min(max(l.Brightness, 0), 100)*4+50)/100)),
	}
	mode, native := nativeEffect(l.Effect)
	switch {
	case l.Effect == "off" || (native && mode == 0):
		lp.Mode = 0
	case l.Effect == "breath":
		lp.Mode, lp.Option = 2, 7
		c := frequentColor(l.Colors)
		lp.R, lp.G, lp.B = c[0], c[1], c[2]
	case l.Effect == "cycle":
		lp.Mode, lp.Option = 3, 8
	case l.Effect == "wave":
		lp.Mode, lp.Option = 4, 8
	case native && mode == 13:
		lp.Mode, lp.Option = 13, byte(slot<<4)
		lp.R, lp.G, lp.B = 0, 200, 200
	case native:
		lp.Mode = mode
		lp.Option = byte(min(max(l.Direction, 0), 3) << 4)
		if l.Dazzle {
			lp.Option |= 8
		} else {
			lp.Option |= 7
		}
		c := frequentColor(l.Colors)
		if l.Color != "" {
			got, err := rgb(l.Color)
			if err != nil {
				return ledParams{}, nil, fmt.Errorf("cor inválida: %q", l.Color)
			}
			c = got
		}
		lp.R, lp.G, lp.B = c[0], c[1], c[2]
	default:
		lp.Mode, lp.Option = 13, byte(slot<<4)
		lp.R, lp.G, lp.B = 0, 200, 200
	}
	if lp.R == 0xFF && lp.G == 0xFF && lp.B == 0xFF {
		lp.R, lp.G, lp.B = 0xFA, 0xFF, 0xFA
	}
	return lp, colors, nil
}

// frequentColor picks the color used by the most keys, which is what the
// breathing effect follows.
func frequentColor(colors map[int]string) [3]byte {
	count := map[[3]byte]int{}
	var best [3]byte
	most := 0
	for _, k := range Keys {
		s, ok := colors[k.ID]
		if !ok || s == "" {
			continue
		}
		c, err := rgb(s)
		if err != nil {
			continue
		}
		count[c]++
		if count[c] > most {
			most, best = count[c], c
		}
	}
	if most == 0 {
		return [3]byte{0xFF, 0xFF, 0xFF}
	}
	return best
}

type plan struct {
	matrix [][4]byte
	fn     [][4]byte
	macros [][][]byte
	light  ledParams
	colors [][3]byte
}

// desired is the full state the profile wants on the keyboard: the factory
// tables plus the profile's changes.
func desired(c *profile.Config, p *profile.Profile, slot int) (*plan, error) {
	pl := &plan{
		matrix: append([][4]byte(nil), factoryMatrix[:]...),
		fn:     append([][4]byte(nil), factoryFn[slot][:]...),
	}
	used := map[string]bool{}
	var order []string
	apply := func(keys map[int]string, dst [][4]byte) error {
		for _, k := range Keys {
			a, ok := keys[k.ID]
			if !ok || a == "" || k.Hex == "" {
				continue
			}
			v, err := actionValue(c, a, used, &order)
			if err != nil {
				return fmt.Errorf("%s: %w", k.Name, err)
			}
			dst[k.Logic] = v
		}
		return nil
	}
	if err := apply(p.Keys, pl.matrix); err != nil {
		return nil, err
	}
	if err := apply(p.Fn, pl.fn); err != nil {
		return nil, err
	}
	for _, id := range order {
		index := findMacro(c, id)
		pages, err := buildMacro(c.Macros[index], macroSlot(c, id))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", c.Macros[index].Name, err)
		}
		pl.macros = append(pl.macros, pages)
	}
	light, colors, err := buildLight(p.Light, slot)
	if err != nil {
		return nil, err
	}
	pl.light, pl.colors = light, colors
	return pl, nil
}

func actionValue(c *profile.Config, a string, used map[string]bool, order *[]string) ([4]byte, error) {
	if id, ok := strings.CutPrefix(a, "macro:"); ok {
		index := findMacro(c, id)
		if index < 0 {
			return [4]byte{}, errors.New("macro apagada em uso")
		}
		kind, err := macroKind(c.Macros[index].Repeat)
		if err != nil {
			return [4]byte{}, err
		}
		if !used[id] {
			used[id] = true
			*order = append(*order, id)
		}
		return [4]byte{9, kind, byte(macroSlot(c, id)), 0}, nil
	}
	v, err := ParseAction(a)
	if err != nil {
		return [4]byte{}, err
	}
	return encodeAction(v)
}

func userpicPages(space byte, colors [][3]byte) [][]byte {
	data := make([]byte, 0, colorsBytes)
	for _, c := range colors {
		data = append(data, c[0], c[1], c[2])
	}
	out := make([][]byte, 0, 7)
	for page := 0; page < 7; page++ {
		size := pageSize
		if page == 6 {
			size = colorsBytes - 6*pageSize
		}
		chunk := make([]byte, pageSize)
		off := page * pageSize
		if off < len(data) {
			copy(chunk, data[off:min(off+size, len(data))])
		}
		out = append(out, userpicCmd(space, byte(page), byte(size), page == 6, chunk))
	}
	return out
}

type backup struct {
	Slot   int       `json:"slot"`
	Model  uint32    `json:"model"`
	Matrix [][4]byte `json:"matrix"`
	Fn     [][4]byte `json:"fn"`
	Light  ledParams `json:"light"`
	Colors [][3]byte `json:"colors"`
}

func backupPath(dir string, slot int) string {
	return filepath.Join(dir, fmt.Sprintf("fun60pro-backup-p%d.json", slot))
}

func saveBackup(path string, b backup) error {
	raw, err := json.MarshalIndent(b, "", "  ")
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

func loadBackup(path string) (backup, error) {
	var b backup
	raw, err := os.ReadFile(path)
	if err != nil {
		return b, err
	}
	err = json.Unmarshal(raw, &b)
	return b, err
}

// write stores a profile in the keyboard. It only opens the transport through
// p, so it can be tested with an in-memory keyboard. The profile's magnetic
// settings (including the native Snap Tap pairs) are stored when it has them.
// The variadic magnet is for callers that build a plan directly; the profile
// field wins when both are present.
func write(p port, c *profile.Config, slot int, backupDir string, mags ...Magnet) error {
	if slot < 0 || slot >= profile.Slots {
		return fmt.Errorf("espaço %d inválido: use de 0 a %d", slot, profile.Slots-1)
	}
	pr := c.Profile(slot)
	if pr == nil {
		return fmt.Errorf("perfil %d não encontrado", slot)
	}
	var magnet *Magnet
	if pr.Magnet != nil {
		magnet = pr.Magnet
	} else if len(mags) > 0 {
		magnet = &mags[0]
	}
	if magnet != nil {
		if err := checkSnapTap(pr, *magnet); err != nil {
			return err
		}
	}
	info, err := readInfo(p)
	if err != nil {
		return err
	}
	curMatrix, err := readMatrix(p, byte(slot))
	if err != nil {
		return err
	}
	curFn, err := readFn(p, byte(slot))
	if err != nil {
		return err
	}

	path := backupPath(backupDir, slot)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		light, err := readLight(p)
		if err != nil {
			return err
		}
		colors, err := readColors(p, byte(slot))
		if err != nil {
			return err
		}
		b := backup{Slot: slot, Model: info.Model, Matrix: curMatrix, Fn: curFn, Light: light, Colors: colors}
		if err := saveBackup(path, b); err != nil {
			return fmt.Errorf("não foi possível salvar a cópia: %w", err)
		}
	} else if err != nil {
		return err
	}

	if err := Check(c); err != nil {
		return err
	}
	if err := c.Check(); err != nil {
		return err
	}
	assignMacroSlots(c)
	pl, err := desired(c, pr, slot)
	if err != nil {
		return err
	}

	if err := p.set(setProfileCmd(byte(slot))); err != nil {
		return err
	}
	pause()

	for _, k := range Keys {
		if k.Hex == "" || k.Logic == fnPosition {
			continue
		}
		if pl.matrix[k.Logic] == curMatrix[k.Logic] {
			continue
		}
		if err := p.set(keyCmd(byte(slot), byte(k.Logic), pl.matrix[k.Logic])); err != nil {
			return fmt.Errorf("%s: %w", k.Name, err)
		}
		pause()
	}
	for _, k := range Keys {
		if k.Hex == "" || k.Logic == fnPosition {
			continue
		}
		if pl.fn[k.Logic] == curFn[k.Logic] {
			continue
		}
		if err := p.set(fnCmd(byte(slot), byte(k.Logic), pl.fn[k.Logic])); err != nil {
			return fmt.Errorf("%s: %w", k.Name, err)
		}
		pause()
	}
	for _, pages := range pl.macros {
		for i, page := range pages {
			if err := p.set(page); err != nil {
				return err
			}
			if i == len(pages)-1 {
				pause()
			}
		}
	}
	for i, page := range userpicPages(byte(slot), pl.colors) {
		if err := p.set(page); err != nil {
			return err
		}
		if i == 6 {
			pause()
		}
	}
	if err := p.set(ledCmd(pl.light)); err != nil {
		return err
	}
	pause()

	// The magnet goes last, in the same session, with its own read-back.
	if magnet != nil {
		if err := writeMagnet(p, slot, *magnet); err != nil {
			return err
		}
	}

	gotMatrix, err := readMatrix(p, byte(slot))
	if err != nil {
		return err
	}
	gotFn, err := readFn(p, byte(slot))
	if err != nil {
		return err
	}
	for _, k := range Keys {
		if k.Hex == "" || k.Logic == fnPosition {
			continue
		}
		if pl.matrix[k.Logic] != gotMatrix[k.Logic] {
			return fmt.Errorf("%s: o teclado não confirmou a tecla da matriz (posição %d)", k.Name, k.Logic)
		}
		if pl.fn[k.Logic] != gotFn[k.Logic] {
			return fmt.Errorf("%s: o teclado não confirmou a tecla da Fn (posição %d)", k.Name, k.Logic)
		}
	}
	return nil
}

// restore puts back what the backup holds, or the factory state when there is
// no backup.
func restore(p port, slot int, backupDir string) error {
	if slot < 0 || slot >= profile.Slots {
		return fmt.Errorf("espaço %d inválido: use de 0 a %d", slot, profile.Slots-1)
	}
	b, err := loadBackup(backupPath(backupDir, slot))
	switch {
	case err == nil:
		return writeBackup(p, slot, b)
	case errors.Is(err, fs.ErrNotExist):
		return writeFactory(p, slot)
	default:
		return err
	}
}

func writeBackup(p port, slot int, b backup) error {
	if err := p.set(setProfileCmd(byte(slot))); err != nil {
		return err
	}
	pause()
	for _, k := range Keys {
		if k.Hex == "" || k.Logic == fnPosition {
			continue
		}
		if err := p.set(keyCmd(byte(slot), byte(k.Logic), at4(b.Matrix, k.Logic))); err != nil {
			return fmt.Errorf("%s: %w", k.Name, err)
		}
		pause()
	}
	for _, k := range Keys {
		if k.Hex == "" || k.Logic == fnPosition {
			continue
		}
		if err := p.set(fnCmd(byte(slot), byte(k.Logic), at4(b.Fn, k.Logic))); err != nil {
			return fmt.Errorf("%s: %w", k.Name, err)
		}
		pause()
	}
	for i, page := range userpicPages(byte(slot), b.Colors) {
		if err := p.set(page); err != nil {
			return err
		}
		if i == 6 {
			pause()
		}
	}
	if err := p.set(ledCmd(b.Light)); err != nil {
		return err
	}
	pause()
	return nil
}

func writeFactory(p port, slot int) error {
	if err := p.set(setProfileCmd(byte(slot))); err != nil {
		return err
	}
	pause()
	for _, k := range Keys {
		if k.Hex == "" || k.Logic == fnPosition {
			continue
		}
		if err := p.set(keyCmd(byte(slot), byte(k.Logic), factoryMatrix[k.Logic])); err != nil {
			return fmt.Errorf("%s: %w", k.Name, err)
		}
		pause()
	}
	for _, k := range Keys {
		if k.Hex == "" || k.Logic == fnPosition {
			continue
		}
		if err := p.set(fnCmd(byte(slot), byte(k.Logic), factoryFn[slot][k.Logic])); err != nil {
			return fmt.Errorf("%s: %w", k.Name, err)
		}
		pause()
	}
	white := ledParams{Mode: 1, Brightness: 4, R: 0xFA, G: 0xFF, B: 0xFA}
	if err := p.set(ledCmd(white)); err != nil {
		return err
	}
	pause()
	return nil
}

func at4(table [][4]byte, pos int) [4]byte {
	if pos < 0 || pos >= len(table) {
		return [4]byte{}
	}
	return table[pos]
}
