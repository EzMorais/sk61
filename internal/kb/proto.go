// Package kb talks to the SK61 keyboard.
//
// The protocol was documented by the GK6X project (MIT License,
// Copyright (c) 2021 pixeltris, https://github.com/pixeltris/GK6X).
package kb

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	// LogicCodes is how many key slots the SK61 firmware reports (14 x 8).
	LogicCodes = 112
	// MaxSteps is how many actions one macro holds.
	MaxSteps = 63
	// FirmwareDefault makes a key do what the firmware defines.
	FirmwareDefault = 0xFFFFFFFF

	reportSize  = 65 // report id + 64 bytes
	chunkSize   = 56
	lightSlots  = 32
	lightKeys   = 176
	macroSize   = 8 + MaxSteps*8
	macroAction = 0x0A010000
)

const (
	opInfo      = 0x01
	opSetLayer  = 0x0B
	opReset     = 0x21
	opKeys      = 0x22
	opMacros    = 0x25
	opLight     = 0x27
	opFnKeys    = 0x31
	resetKeys   = 1
	resetMacros = 4
	resetLight  = 6
	resetFnKeys = 7
)

func crc16(b []byte) uint16 {
	c := uint16(0xFFFF)
	for _, x := range b {
		c ^= uint16(x) << 8
		for range 8 {
			if c&0x8000 != 0 {
				c = c<<1 ^ 0x1021
			} else {
				c <<= 1
			}
		}
	}
	return c
}

func seal(r []byte) []byte {
	r[7], r[8] = 0, 0
	binary.LittleEndian.PutUint16(r[7:], crc16(r[1:]))
	return r
}

// split cuts data into reports. GK6X always ends with a report that is not
// full, even when that leaves it empty, and the keyboard expects the same.
func split(op1, op2 byte, data []byte) [][]byte {
	n := len(data)/chunkSize + 1
	out := make([][]byte, 0, n)
	for i := range n {
		r := make([]byte, reportSize)
		r[1], r[2] = op1, op2
		off := i * chunkSize
		size := copy(r[9:], data[off:])
		if n > 1 {
			r[3], r[4] = byte(off), byte(off>>8)
			if op1 == opLight {
				r[6] = byte(size)
			} else {
				r[5] = byte(size)
			}
		}
		out = append(out, seal(r))
	}
	return out
}

func reset(layer, kind byte) []byte {
	r := make([]byte, reportSize)
	r[1], r[2], r[3] = opReset, layer, kind
	return seal(r)
}

// SetLayer makes a layer active: 1 is the base layer, 2 to 4 are profiles 1 to 3.
func SetLayer(layer byte) [][]byte { return split(opSetLayer, layer, nil) }

// SetKeys writes a layer's keys by logic code. Keys left out go back to the
// firmware default.
func SetKeys(layer byte, keys map[int]uint32, fn bool) [][]byte {
	op, kind := byte(opKeys), byte(resetKeys)
	if fn {
		op, kind = opFnKeys, resetFnKeys
	}
	data := make([]byte, 0, LogicCodes*4)
	for i := range LogicCodes {
		v, ok := keys[i]
		if !ok {
			v = FirmwareDefault
		}
		data = binary.LittleEndian.AppendUint32(data, v)
	}
	return append([][]byte{reset(layer, kind)}, split(op, layer, data)...)
}

// Repeat says how a macro repeats.
type Repeat byte

const (
	RepeatTimes  Repeat = 1 // a fixed number of times
	RepeatHeld   Repeat = 2 // while the key is held
	RepeatToggle Repeat = 3 // until the key is pressed again
)

// Step is one press or release. Key is a HID usage, or a mouse button mask.
type Step struct {
	Key, Mod byte
	Mouse    bool
	Down     bool
	Delay    uint16 // ms to wait after this step
}

type Macro struct {
	Repeat Repeat
	Times  byte
	Steps  []Step
}

// MacroKey is the key value that runs the macro at index i of SetMacros.
func MacroKey(i int) uint32 { return macroAction + uint32(i) }

func SetMacros(layer byte, macros []Macro) [][]byte {
	data := make([]byte, 0, len(macros)*macroSize)
	for id, m := range macros {
		steps := m.Steps[:min(len(m.Steps), MaxSteps)]
		// A repeating macro also waits after its last step, so it keeps its rhythm.
		words := len(steps) * 2
		trailing := m.Repeat != RepeatTimes || m.Times > 1
		if !trailing {
			words--
		}
		body := make([]byte, MaxSteps*8)
		for i, s := range steps {
			b := body[i*8:]
			b[0], b[1], b[2], b[3] = s.Key, s.Mod, 2, 1
			if s.Down {
				b[2] = 1
			}
			if s.Mouse {
				b[3] = 2
			}
			if trailing || i < len(steps)-1 {
				binary.LittleEndian.PutUint16(b[4:], s.Delay)
				b[7] = 3
			}
		}
		data = append(data, 0xAA, 0x55)
		data = binary.LittleEndian.AppendUint16(data, crc16(body[:words*4]))
		data = append(data, byte(words), byte(id), byte(m.Repeat), m.Times)
		data = append(data, body...)
	}
	return append([][]byte{reset(layer, resetMacros)}, split(opMacros, layer, data)...)
}

type RGB struct{ R, G, B byte }

// ParamKind is how a group of keys changes color.
type ParamKind byte

const (
	Solid     ParamKind = 0
	Spectrum  ParamKind = 1 // runs through every hue, starting at Color
	Breathing ParamKind = 2
)

type Param struct {
	Kind  ParamKind
	Color RGB
	Speed int // steps in one cycle: higher is slower
	Stay  uint16
	Keys  []int
}

type Frame struct {
	Count int
	Keys  []int
}

// Light is one color per key, or an animation when it has frames. Keys are
// indexed by Key.ID.
type Light struct {
	Colors map[int]RGB
	Frames []Frame
	Params []Param
}

func keyBits(keys []int) []byte {
	b := make([]byte, 22)
	for _, k := range keys {
		b[k/8] |= 1 << (k % 8)
	}
	return b
}

func SetLight(layer byte, l Light) [][]byte {
	const header = lightSlots * 16
	data := make([]byte, header)
	u16 := func(v int) { data = binary.LittleEndian.AppendUint16(data, uint16(v)) }
	entry := [4]int{header, 1, 0, 0}
	if len(l.Frames) == 0 {
		u16(0)
		u16(lightKeys * 4)
		for i := range lightKeys {
			if c, ok := l.Colors[i]; ok {
				data = append(data, c.R, c.G, c.B, 0xFF)
			} else {
				data = append(data, 0, 0, 0, 0)
			}
		}
	} else {
		entry[1] = 0
		for _, f := range l.Frames {
			entry[1] += f.Count
			for range f.Count {
				u16(3)
				u16(22)
				data = append(data, keyBits(f.Keys)...)
			}
		}
		entry[2], entry[3] = len(data), len(l.Params)
		for _, p := range l.Params {
			data = append(data, byte(p.Kind), 32)
			data = append(data, keyBits(p.Keys)...)
			data = append(data, p.Color.R, p.Color.G, p.Color.B, 0)
			step, stay := 0, 0
			if p.Speed > 0 {
				step = 360 / p.Speed
				if p.Kind == Breathing {
					step, stay = 100/p.Speed, int(p.Stay)
				}
			}
			u16(step)
			u16(stay)
		}
	}
	for i := range lightSlots {
		for j := range 4 {
			v := int32(-1)
			if i == 0 {
				v = int32(entry[j])
			}
			binary.LittleEndian.PutUint32(data[i*16+j*4:], uint32(v))
		}
	}
	// GK6X leaves out the last byte, which is always zero. Keyboards in use have
	// only been tested that way.
	return append([][]byte{reset(layer, resetLight)}, split(opLight, layer, data[:len(data)-1])...)
}

var errReply = errors.New("o teclado não confirmou a gravação")

// checkReply validates a 65-byte input report that answers op1.
func checkReply(r []byte) error {
	want := binary.LittleEndian.Uint16(r[7:])
	c := append([]byte(nil), r...)
	if seal(c); binary.LittleEndian.Uint16(c[7:]) != want {
		return fmt.Errorf("%w (resposta 0x%02x corrompida)", errReply, r[1])
	}
	return nil
}
