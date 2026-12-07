package fun60

import (
	"fmt"
	"math/bits"
	"strconv"
)

// acceptedUsages are the media and system HID usages the FUN60 firmware
// understands in a [3,0,lo,hi] action.
var acceptedUsages = map[uint16]bool{
	0xB5: true, 0xB6: true, 0xB7: true, 0xCD: true,
	0xE2: true, 0xE9: true, 0xEA: true,
	0x183: true, 0x18A: true, 0x192: true, 0x194: true,
	0x221: true, 0x223: true,
}

// mouseButtons maps a mouse action mask to the FUN60 button number.
var mouseButtons = map[byte]byte{1: 240, 2: 241, 4: 242, 8: 243, 16: 244}

// ParseAction reads a stored action in the SK61 hex format and checks that the
// FUN60 accepts it.
func ParseAction(s string) (uint32, error) {
	bad := fmt.Errorf("função desconhecida: %q", s)
	v64, err := strconv.ParseUint(s, 16, 32)
	if err != nil || len(s) != 8 {
		return 0, bad
	}
	v := uint32(v64)
	switch v >> 16 {
	case 0x0200:
		kk, mm := byte(v>>8), byte(v)
		switch {
		case kk == 0 && mm == 0:
			return v, nil // disabled
		case kk > 0xA4:
			return 0, bad
		case mm == 0:
			return v, nil // a plain key
		}
		// A shortcut may use at most three usages: the modifiers and the key.
		usages := bits.OnesCount8(mm)
		if kk != 0 {
			usages++
		}
		if usages > 3 {
			return 0, fmt.Errorf("atalho com %d usos: o máximo é 3", usages)
		}
		return v, nil
	case 0x0101:
		if _, ok := mouseButtons[byte(v)]; ok {
			return v, nil
		}
		return 0, bad
	case 0x0300:
		if acceptedUsages[uint16(v)] {
			return v, nil
		}
		return 0, bad
	}
	return 0, bad
}

// encodeAction turns an SK61 action value into the four bytes the FUN60
// stores in the matrix or the Fn layer.
func encodeAction(v uint32) ([4]byte, error) {
	var out [4]byte
	switch v >> 16 {
	case 0x0200:
		kk, mm := byte(v>>8), byte(v)
		if kk == 0 && mm == 0 {
			return out, nil // disabled
		}
		mods := modifierUsages(mm)
		if kk == 0 {
			if len(mods) == 1 {
				out[2] = mods[0]
			} else {
				copy(out[1:], mods)
			}
			return out, nil
		}
		if len(mods)+1 > 3 {
			return out, fmt.Errorf("atalho com %d usos: o máximo é 3", len(mods)+1)
		}
		if len(mods) == 0 {
			out[2] = kk
			return out, nil
		}
		copy(out[1:], mods)
		out[len(mods)+1] = kk
		return out, nil
	case 0x0101:
		n, ok := mouseButtons[byte(v)]
		if !ok {
			return out, fmt.Errorf("botão do mouse desconhecido: %d", v)
		}
		out = [4]byte{1, 0, n, 0}
		return out, nil
	case 0x0300:
		u := uint16(v)
		if !acceptedUsages[u] {
			return out, fmt.Errorf("função de mídia desconhecida: %04x", v)
		}
		out = [4]byte{3, 0, byte(u), byte(u >> 8)}
		return out, nil
	}
	return out, fmt.Errorf("ação desconhecida: %08x", v)
}

// modifierUsages lists the HID usages for the modifier bits of a shortcut, in
// bit order: Ctrl, Shift, Alt, Win and the right-hand variants.
func modifierUsages(mm byte) []byte {
	out := make([]byte, 0, 3)
	for bit := 0; bit < 8; bit++ {
		if mm&(1<<bit) != 0 {
			out = append(out, byte(0xE0+bit))
		}
	}
	return out
}
