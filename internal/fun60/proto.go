package fun60

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// port is the transport the protocol runs on. set sends one 64-byte command
// (starting with its code, no report ID). get sends a command and returns the
// reply: commands that echo carry the echoed code first, the raw ones (matrix,
// Fn, colors) come as plain data.
type port interface {
	set(r []byte) error
	get(cmd byte, args ...byte) ([]byte, error)
}

const (
	reportSize = 64 // one feature report without the report ID
	pageSize   = 56
	// matrixPositions is how many slots the FUN60 matrix reports.
	matrixPositions = 126
	matrixBytes     = matrixPositions * 4
	colorsBytes     = matrixPositions * 3
	matrixPages     = 8
	colorBlocks     = 6
	macroPagesMax   = 5
	macroBuffer     = 256
	macroIndexMax   = 16
	// fnPosition is the matrix slot of the Fn key. The firmware owns it.
	fnPosition = 71
)

const (
	opSetProfile = 0x04
	opSetLED     = 0x07
	opSetMatrix  = 0x0A
	opSetMacro   = 0x0B
	opSetUserpic = 0x0C
	opSetFn      = 0x10

	opGetProfile  = 0x84
	opGetLED      = 0x87
	opGetMatrix   = 0x8A
	opGetUserpic  = 0x8C
	opGetVersion  = 0x8F
	opGetFn       = 0x90
	fnLayer       = 0
	matrixLayer   = 0
	userpicSpace  = 0xFF
	macroPageSize = 56
)

// Info describes the connected keyboard.
type Info struct {
	Model    uint32 `json:"model"`
	Firmware string `json:"firmware"`
}

// pause is the delay after a complete command. Tests set it to zero.
var pauseDelay = 100 * time.Millisecond

func pause() { time.Sleep(pauseDelay) }

// finish7 writes the Bit7 checksum at index 7 over bytes 0 to 6.
func finish7(r []byte) []byte {
	sum := 0
	for _, b := range r[:7] {
		sum += int(b)
	}
	r[7] = byte(255 - (sum & 255))
	return r
}

func command() []byte { return make([]byte, reportSize) }

func setProfileCmd(slot byte) []byte {
	r := command()
	r[0], r[1] = opSetProfile, slot
	return finish7(r)
}

// keyCmd writes one matrix entry: [0x0A, profile, position, 0, 0, 1, layer, chk, ...].
func keyCmd(profile, pos byte, a [4]byte) []byte {
	r := command()
	r[0], r[1], r[2], r[5], r[6] = opSetMatrix, profile, pos, 1, matrixLayer
	finish7(r)
	copy(r[8:12], a[:])
	return r
}

// fnCmd writes one Fn entry: [0x10, sys, profile, position, 0, 0, 0, chk, ...].
func fnCmd(profile, pos byte, a [4]byte) []byte {
	r := command()
	r[0], r[1], r[2], r[3] = opSetFn, 0, profile, pos
	finish7(r)
	copy(r[8:12], a[:])
	return r
}

// macroCmd writes one macro page: [0x0B, index, page, 56, last, 0, 0, chk, ...].
func macroCmd(index, page byte, last bool, data []byte) []byte {
	r := command()
	r[0], r[1], r[2], r[3] = opSetMacro, index, page, macroPageSize
	if last {
		r[4] = 1
	}
	finish7(r)
	copy(r[8:], data)
	return r
}

// userpicCmd writes one color page: [0x0C, space, 0xFF, page, size, last, 0, chk, ...].
func userpicCmd(space, page, size byte, last bool, data []byte) []byte {
	r := command()
	r[0], r[1], r[2], r[3], r[4] = opSetUserpic, space, userpicSpace, page, size
	if last {
		r[5] = 1
	}
	finish7(r)
	copy(r[8:], data)
	return r
}

// ledParams is the SET_LEDPARAM payload.
type ledParams struct {
	Mode       byte `json:"mode"`
	Speed      byte `json:"speed"`
	Brightness byte `json:"brightness"`
	Option     byte `json:"option"`
	R          byte `json:"r"`
	G          byte `json:"g"`
	B          byte `json:"b"`
}

// ledCmd writes SET_LEDPARAM, which uses the Bit8 checksum.
func ledCmd(l ledParams) []byte {
	r := command()
	r[0], r[1], r[2], r[3], r[4] = opSetLED, l.Mode, l.Speed, l.Brightness, l.Option
	r[5], r[6], r[7] = l.R, l.G, l.B
	sum := 0
	for _, b := range r[:8] {
		sum += int(b)
	}
	r[8] = byte(255 - (sum & 255))
	return r
}

// acceptsModel reports whether a device ID belongs to a FUN60 Pro.
func acceptsModel(id uint32) bool {
	switch id {
	case 2304, 2305, 2464, 2600:
		return true
	}
	return false
}

func readInfo(p port) (Info, error) {
	d, err := p.get(opGetVersion)
	if err != nil {
		return Info{}, err
	}
	if len(d) < 9 || d[0] != opGetVersion {
		return Info{}, errors.New("resposta inesperada do teclado")
	}
	i := Info{Model: binary.LittleEndian.Uint32(d[1:5])}
	if !acceptsModel(i.Model) {
		return i, fmt.Errorf("este app só conhece o FUN60 Pro, e o teclado é o modelo %d", i.Model)
	}
	version := binary.LittleEndian.Uint16(d[7:9])
	i.Firmware = fmt.Sprintf("%d.%02d", byte(version>>8), byte(version))
	return i, nil
}

// readPages reads a 4-byte-per-position table in matrixPages pages.
func readPages(p port, cmd byte, args func(page byte) []byte) ([]byte, error) {
	data := make([]byte, 0, matrixBytes)
	var prev []byte
	for page := 0; page < matrixPages && len(data) < matrixBytes; page++ {
		chunk, err := readFresh(p, cmd, args(byte(page)), prev, len(data) > 0)
		if err != nil {
			return nil, err
		}
		data = append(data, chunk...)
		prev = chunk
	}
	if len(data) < matrixBytes {
		return nil, errors.New("leitura incompleta do teclado")
	}
	return data[:matrixBytes], nil
}

// readFresh reads one page, retrying while the reply repeats the previous one:
// the feature buffer may still hold the previous page's reply when the
// keyboard has not started the new command. Pages that legitimately repeat are
// accepted after a couple of tries.
func readFresh(p port, cmd byte, args []byte, prev []byte, hasPrev bool) ([]byte, error) {
	chunk, err := p.get(cmd, args...)
	if err != nil {
		return nil, err
	}
	for tries := 0; hasPrev && bytes.Equal(chunk, prev) && tries < 2; tries++ {
		chunk, err = p.get(cmd, args...)
		if err != nil {
			return nil, err
		}
	}
	return chunk, nil
}

func split4(data []byte) [][4]byte {
	out := make([][4]byte, matrixPositions)
	for i := range out {
		copy(out[i][:], data[i*4:i*4+4])
	}
	return out
}

func readMatrix(p port, slot byte) ([][4]byte, error) {
	data, err := readPages(p, opGetMatrix, func(page byte) []byte {
		return []byte{slot, 0xFF, page, matrixLayer}
	})
	if err != nil {
		return nil, err
	}
	return split4(data), nil
}

func readFn(p port, slot byte) ([][4]byte, error) {
	data, err := readPages(p, opGetFn, func(page byte) []byte {
		return []byte{fnLayer, slot, 0xFF, page}
	})
	if err != nil {
		return nil, err
	}
	return split4(data), nil
}

func readLight(p port) (ledParams, error) {
	d, err := p.get(opGetLED)
	if err != nil {
		return ledParams{}, err
	}
	if len(d) < 8 || d[0] != opGetLED {
		return ledParams{}, errors.New("resposta inesperada do teclado")
	}
	return ledParams{Mode: d[1], Speed: d[2], Brightness: d[3], Option: d[4], R: d[5], G: d[6], B: d[7]}, nil
}

func readColors(p port, space byte) ([][3]byte, error) {
	data := make([]byte, 0, colorsBytes)
	var prev []byte
	for block := 0; block < colorBlocks && len(data) < colorsBytes; block++ {
		chunk, err := readFresh(p, opGetUserpic, []byte{space, 0xFF, byte(block)}, prev, len(data) > 0)
		if err != nil {
			return nil, err
		}
		if len(chunk) < 2 {
			return nil, errors.New("resposta curta do teclado")
		}
		data = append(data, chunk...)
		prev = chunk
	}
	if len(data) < colorsBytes {
		return nil, errors.New("leitura incompleta das cores")
	}
	out := make([][3]byte, matrixPositions)
	for i := range out {
		copy(out[i][:], data[i*3:i*3+3])
	}
	return out, nil
}
