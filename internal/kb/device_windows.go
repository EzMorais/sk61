package kb

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

var (
	ErrAbsent = errors.New("teclado não encontrado: confira o cabo")
	ErrBusy   = errors.New("teclado em uso: feche a janela do driver oficial e tente de novo")
)

const (
	hardwareID   = "vid_1ea7&pid_0907&mi_01"
	model        = 656801884
	replyTimeout = 2 * time.Second
)

var (
	hidInterface = windows.GUID{Data1: 0x4D1E55B2, Data2: 0xF16F, Data3: 0x11CF,
		Data4: [8]byte{0x88, 0xCB, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30}}
	// One conversation at a time: replies carry no sequence number.
	mu sync.Mutex
)

func path() (string, error) {
	list, err := windows.CM_Get_Device_Interface_List("", &hidInterface, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return "", err
	}
	for _, p := range list {
		if strings.Contains(strings.ToLower(p), hardwareID) {
			return p, nil
		}
	}
	return "", ErrAbsent
}

// Present reports whether the keyboard is plugged in, without opening it.
func Present() bool {
	_, err := path()
	return err == nil
}

type device struct {
	h     windows.Handle
	event windows.Handle
}

func open() (*device, error) {
	p, err := path()
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return nil, ErrBusy
	}
	if err != nil {
		return nil, err
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &device{h, ev}, nil
}

func (d *device) close() {
	windows.CloseHandle(d.h)
	windows.CloseHandle(d.event)
}

func (d *device) io(f func(*windows.Overlapped) error, limit time.Duration) error {
	ov := windows.Overlapped{HEvent: d.event}
	windows.ResetEvent(d.event)
	err := f(&ov)
	if err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
		return err
	}
	s, _ := windows.WaitForSingleObject(d.event, uint32(max(limit, 0).Milliseconds()))
	var n uint32
	if s != windows.WAIT_OBJECT_0 {
		// The buffer must stay untouched until the cancelled request is done.
		windows.CancelIoEx(d.h, &ov)
		windows.GetOverlappedResult(d.h, &ov, &n, true)
		return errors.New("o teclado não respondeu")
	}
	return windows.GetOverlappedResult(d.h, &ov, &n, true)
}

// send writes one report and returns the reply to it. Replies to the official
// driver can show up here too, and are skipped.
func (d *device) send(r []byte) ([]byte, error) {
	if err := d.io(func(o *windows.Overlapped) error { return windows.WriteFile(d.h, r, nil, o) }, replyTimeout); err != nil {
		return nil, err
	}
	for end := time.Now().Add(replyTimeout); ; {
		in := make([]byte, reportSize)
		if err := d.io(func(o *windows.Overlapped) error { return windows.ReadFile(d.h, in, nil, o) }, time.Until(end)); err != nil {
			return nil, err
		}
		// Only info replies are known to repeat the second byte.
		if in[1] == r[1] && (in[1] != opInfo || in[2] == r[2]) {
			return in, checkReply(in)
		}
	}
}

func (d *device) query(what byte) ([]byte, error) {
	r, err := d.send(split(opInfo, what, nil)[0])
	if err != nil {
		return nil, err
	}
	if r[3] != 1 {
		return nil, errReply
	}
	return r[9:], nil
}

// Info describes the connected keyboard.
type Info struct {
	Model    uint32 `json:"model"`
	Firmware string `json:"firmware"`
}

func (d *device) info() (Info, error) {
	fw, err := d.query(1)
	if err != nil {
		return Info{}, err
	}
	id, err := d.query(8)
	if err != nil {
		return Info{}, err
	}
	size, err := d.query(9)
	if err != nil {
		return Info{}, err
	}
	i := Info{binary.LittleEndian.Uint32(id), fmt.Sprintf("%d.%d", fw[5], fw[4])}
	if i.Model != model || int(size[0])*int(size[1]) != LogicCodes {
		return i, fmt.Errorf("este app só conhece o SK61, e o teclado é o modelo %d", i.Model)
	}
	return i, nil
}

// Read identifies the keyboard and changes nothing on it.
func Read() (Info, error) {
	mu.Lock()
	defer mu.Unlock()
	d, err := open()
	if err != nil {
		return Info{}, err
	}
	defer d.close()
	return d.info()
}

// Write sends reports, after checking that this is the keyboard they are for.
func Write(reports [][]byte) error {
	mu.Lock()
	defer mu.Unlock()
	d, err := open()
	if err != nil {
		return err
	}
	defer d.close()
	if _, err := d.info(); err != nil {
		return err
	}
	for i, r := range reports {
		if _, err := d.send(r); err != nil {
			return fmt.Errorf("gravação parou na parte %d de %d: %w", i+1, len(reports), err)
		}
	}
	return nil
}
