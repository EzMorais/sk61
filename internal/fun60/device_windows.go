package fun60

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"sk61/internal/profile"
)

var (
	// ErrAbsent says the keyboard is not plugged in.
	ErrAbsent = errors.New("teclado não encontrado: confira o cabo")
	// ErrBusy says another program holds the keyboard.
	ErrBusy = errors.New("teclado em uso: feche o driver da MonsGeek e tente de novo")
)

const (
	featureBytes = reportSize + 1 // report ID 0 plus 64 bytes
	getTries     = 5              // echo retries, as the official driver
	rawTries     = 12             // raw replies carry no echo and the buffer can lag
	getInterval  = 10 * time.Millisecond
)

var (
	hidInterface = windows.GUID{Data1: 0x4D1E55B2, Data2: 0xF16F, Data3: 0x11CF,
		Data4: [8]byte{0x88, 0xCB, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30}}
	// One conversation at a time: replies carry no sequence number.
	mu sync.Mutex
)

var (
	hidDLL                = windows.NewLazySystemDLL("hid.dll")
	procGetPreparsedData  = hidDLL.NewProc("HidD_GetPreparsedData")
	procFreePreparsedData = hidDLL.NewProc("HidD_FreePreparsedData")
	procGetCaps           = hidDLL.NewProc("HidP_GetCaps")
	procSetFeature        = hidDLL.NewProc("HidD_SetFeature")
	procGetFeature        = hidDLL.NewProc("HidD_GetFeature")
)

type hidpCaps struct {
	Usage                     uint16
	UsagePage                 uint16
	InputReportByteLength     uint16
	OutputReportByteLength    uint16
	FeatureReportByteLength   uint16
	Reserved                  [17]uint16
	NumberLinkCollectionNodes uint16
	NumberInputButtonCaps     uint16
	NumberInputValueCaps      uint16
	NumberInputDataIndices    uint16
	NumberOutputButtonCaps    uint16
	NumberOutputValueCaps     uint16
	NumberOutputDataIndices   uint16
	NumberFeatureButtonCaps   uint16
	NumberFeatureValueCaps    uint16
	NumberFeatureDataIndices  uint16
}

func knownPID(low string) bool {
	for _, pid := range []string{"502d", "502f", "5029", "5030"} {
		if strings.Contains(low, "pid_"+pid) {
			return true
		}
	}
	return false
}

func createFile(path string, access uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(name, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return 0, ErrBusy
	}
	return h, err
}

func capsOf(h windows.Handle) (hidpCaps, bool) {
	var (
		caps hidpCaps
		data uintptr
	)
	ok, _, _ := procGetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&data)))
	if ok == 0 {
		return caps, false
	}
	defer procFreePreparsedData.Call(data) // takes only the preparsed data
	status, _, _ := procGetCaps.Call(data, uintptr(unsafe.Pointer(&caps)))
	if int32(status) < 0 {
		return caps, false
	}
	return caps, true
}

// isConfig reports whether a HID interface path is the configuration
// collection with the vendor feature reports. It returns ErrBusy when the
// interface exists but another program holds it.
func isConfig(path string) (bool, error) {
	h, err := createFile(path, 0)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(h)
	caps, ok := capsOf(h)
	if !ok {
		return false, nil
	}
	page := caps.UsagePage
	match := (page == 0xFFFF || page == 0xFF00) && caps.Usage == 0x02 && caps.FeatureReportByteLength >= 64
	return match, nil
}

func configPath() (string, error) {
	list, err := windows.CM_Get_Device_Interface_List("", &hidInterface, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return "", err
	}
	busy := false
	for _, p := range list {
		low := strings.ToLower(p)
		if !strings.Contains(low, "vid_3151&pid_") || !knownPID(low) {
			continue
		}
		ok, err := isConfig(p)
		if errors.Is(err, ErrBusy) {
			busy = true
			continue
		}
		if ok {
			return p, nil
		}
	}
	if busy {
		return "", ErrBusy
	}
	return "", ErrAbsent
}

// Present reports whether the keyboard is plugged in, without opening it for
// configuration.
func Present() bool {
	_, err := configPath()
	return err == nil || errors.Is(err, ErrBusy)
}

type device struct {
	h windows.Handle
}

func open() (*device, error) {
	p, err := configPath()
	if err != nil {
		return nil, err
	}
	h, err := createFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE)
	if err != nil {
		return nil, err
	}
	return &device{h}, nil
}

func (d *device) close() { windows.CloseHandle(d.h) }

func (d *device) set(r []byte) error {
	buf := make([]byte, featureBytes)
	copy(buf[1:], r)
	ok, _, err := procSetFeature.Call(uintptr(d.h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if ok == 0 {
		if err != nil && err != windows.ERROR_SUCCESS {
			return err
		}
		return errors.New("o teclado não aceitou o comando")
	}
	return nil
}

func (d *device) get(cmd byte, args ...byte) ([]byte, error) {
	req := command()
	req[0] = cmd
	copy(req[1:], args)
	// GET_KEYMATRIX, GET_FN and GET_USERPIC answer raw, with 64 bytes and no
	// command echo.
	raw := cmd == opGetMatrix || cmd == opGetFn || cmd == opGetUserpic
	tries := getTries
	if raw {
		tries = rawTries
	}
	finish7(req)
	var last error
	for try := 0; try < tries; try++ {
		if err := d.set(req); err != nil {
			return nil, err
		}
		time.Sleep(getInterval)
		buf := make([]byte, featureBytes)
		ok, _, err := procGetFeature.Call(uintptr(d.h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if ok == 0 {
			if err != nil && err != windows.ERROR_SUCCESS {
				return nil, err
			}
			return nil, errors.New("o teclado não respondeu")
		}
		reply := append([]byte(nil), buf[1:]...)
		switch {
		case !bytes.Equal(reply, req) && (raw || reply[0] == cmd):
			return reply, nil
		case !bytes.Equal(reply, req):
			last = fmt.Errorf("eco inesperado 0x%02X", reply[0])
		case try == tries-1:
			// Still identical to the request after every try: either the
			// keyboard never processed it, or the reply genuinely is the
			// request (GET_PROFILE of slot 0 answers with the request bytes).
			// Take it as the reply.
			return reply, nil
		default:
			// The keyboard had not processed the command yet: the feature
			// buffer still holds the request. The raw replies carry no echo,
			// so this check is what catches the stale read.
			last = errors.New("o teclado ainda não procesou o comando")
		}
	}
	return nil, fmt.Errorf("o teclado não respondeu ao comando 0x%02X (%v)", cmd, last)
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
	return readInfo(d)
}

// Write stores a profile in the keyboard, after checking the device ID and
// saving a backup of what the keyboard holds.
func Write(c *profile.Config, slot int, backupDir string) error {
	mu.Lock()
	defer mu.Unlock()
	d, err := open()
	if err != nil {
		return err
	}
	defer d.close()
	return write(d, c, slot, backupDir)
}

// Restore puts back the backup of a slot, or its factory state.
func Restore(slot int, backupDir string) error {
	mu.Lock()
	defer mu.Unlock()
	d, err := open()
	if err != nil {
		return err
	}
	defer d.close()
	return restore(d, slot, backupDir)
}

// SetProfile makes one of the four profiles active.
func SetProfile(slot int) error {
	mu.Lock()
	defer mu.Unlock()
	if slot < 0 || slot >= profile.Slots {
		return fmt.Errorf("espaço %d inválido: use de 0 a %d", slot, profile.Slots-1)
	}
	d, err := open()
	if err != nil {
		return err
	}
	defer d.close()
	if err := d.set(setProfileCmd(byte(slot))); err != nil {
		return err
	}
	pause()
	return nil
}
