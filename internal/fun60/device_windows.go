package fun60

import (
	"bytes"
	"context"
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

func createFile(path string, access, flags uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(name, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, flags, 0)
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
	h, err := createFile(path, 0, 0)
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
	h, err := createFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0)
	if err != nil {
		return nil, err
	}
	return &device{h}, nil
}

func (d *device) close() { windows.CloseHandle(d.h) }

// devicePort is the configuration handle the entry points open.
type devicePort interface {
	port
	close()
}

// openDevice opens the configuration collection. Tests replace it.
var openDevice = func() (devicePort, error) {
	d, err := open()
	if err != nil {
		return nil, err
	}
	return d, nil
}

// DevicePort is the type openDevice returns, so tests in other packages can
// replace the opener.
type DevicePort = devicePort

// SetDeviceOpener replaces the keyboard opener and returns the previous one.
// Tests use it; the app never does.
func SetDeviceOpener(fn func() (DevicePort, error)) func() (DevicePort, error) {
	old := openDevice
	openDevice = fn
	return old
}

// openReports opens the depth report collection. Tests replace it.
var openReports = openInput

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
	// GET_KEYMATRIX, GET_FN, GET_USERPIC and GET_MULTI_MAGNETISM answer raw,
	// with 64 bytes and no command echo.
	raw := cmd == opGetMatrix || cmd == opGetFn || cmd == opGetUserpic || cmd == opGetMagnet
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
	d, err := openDevice()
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
	d, err := openDevice()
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
	d, err := openDevice()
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
	d, err := openDevice()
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

// ReadMagnet reads a profile's magnetic settings without changing the active
// profile at the end.
func ReadMagnet(slot int) (Magnet, error) {
	mu.Lock()
	defer mu.Unlock()
	d, err := openDevice()
	if err != nil {
		return Magnet{}, err
	}
	defer d.close()
	return readMagnet(d, slot)
}

// WriteMagnet stores the magnetic settings of a profile.
func WriteMagnet(slot int, m Magnet) error {
	mu.Lock()
	defer mu.Unlock()
	d, err := openDevice()
	if err != nil {
		return err
	}
	defer d.close()
	return writeMagnet(d, slot, m)
}

// ReadOptions reads polling, debounce and the keyboard options.
func ReadOptions() (Options, error) {
	mu.Lock()
	defer mu.Unlock()
	d, err := openDevice()
	if err != nil {
		return Options{}, err
	}
	defer d.close()
	return readOptions(d)
}

// WriteOptions changes the keyboard options and confirms the read-back.
func WriteOptions(o Options) error {
	mu.Lock()
	defer mu.Unlock()
	d, err := openDevice()
	if err != nil {
		return err
	}
	defer d.close()
	return writeOptions(d, o)
}

// CalibrateMin starts or stops the minimum (keys released) calibration.
func CalibrateMin(start bool) error {
	mu.Lock()
	defer mu.Unlock()
	d, err := openDevice()
	if err != nil {
		return err
	}
	defer d.close()
	return calibrate(d, opCalibMin, start)
}

// CalibrateMax starts or stops the maximum (keys pressed to the bottom)
// calibration.
func CalibrateMax(start bool) error {
	mu.Lock()
	defer mu.Unlock()
	d, err := openDevice()
	if err != nil {
		return err
	}
	defer d.close()
	return calibrate(d, opCalibMax, start)
}

// inputPath finds the depth report collection: Usage Page 0xFFFF (or 0xFF00)
// and Usage 1.
func inputPath() (string, error) {
	list, err := windows.CM_Get_Device_Interface_List("", &hidInterface, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return "", err
	}
	for _, p := range list {
		low := strings.ToLower(p)
		if !strings.Contains(low, "vid_3151&pid_") || !knownPID(low) {
			continue
		}
		h, err := createFile(p, 0, 0)
		if err != nil {
			continue
		}
		caps, ok := capsOf(h)
		windows.CloseHandle(h)
		if ok && (caps.UsagePage == 0xFFFF || caps.UsagePage == 0xFF00) && caps.Usage == 1 {
			return p, nil
		}
	}
	return "", ErrAbsent
}

type hidReport struct {
	h     windows.Handle
	ready windows.Handle // signals that ReadFile completed
	stop  windows.Handle // manual-reset event: close asked the read to return

	once sync.Once
	mu   sync.Mutex
	shut bool
	wg   sync.WaitGroup // reads in flight, so close never frees a live buffer
}

func (r *hidReport) read(buf []byte) (int, error) {
	r.mu.Lock()
	if r.shut {
		r.mu.Unlock()
		return 0, context.Canceled
	}
	r.wg.Add(1)
	r.mu.Unlock()
	defer r.wg.Done()

	ov := &windows.Overlapped{HEvent: r.ready}
	windows.ResetEvent(r.ready)
	err := windows.ReadFile(r.h, buf, nil, ov)
	if err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
		return 0, err
	}
	// Wait for the report or for close. Closing without this would leave the
	// synchronous ReadFile blocked forever after the depth reports stop.
	event, err := windows.WaitForMultipleObjects([]windows.Handle{r.ready, r.stop}, false, windows.INFINITE)
	if err != nil {
		return 0, err
	}
	var n uint32
	if event == windows.WAIT_OBJECT_0+1 {
		// The buffer must stay untouched until the cancelled request is done.
		_ = windows.CancelIoEx(r.h, ov)
		_ = windows.GetOverlappedResult(r.h, ov, &n, true)
		return 0, context.Canceled
	}
	if event != windows.WAIT_OBJECT_0 {
		return 0, errors.New("espera do relatório interrompida")
	}
	if err := windows.GetOverlappedResult(r.h, ov, &n, false); err != nil {
		return 0, err
	}
	return int(n), nil
}

// close stops any in-flight read and waits for it to leave the buffer before
// freeing the handles. It is safe to call more than once and from any goroutine.
func (r *hidReport) close() error {
	r.once.Do(func() {
		windows.SetEvent(r.stop)
		_ = windows.CancelIoEx(r.h, nil)
		r.mu.Lock()
		r.shut = true
		r.mu.Unlock()
		r.wg.Wait()
		windows.CloseHandle(r.h)
		windows.CloseHandle(r.ready)
		windows.CloseHandle(r.stop)
	})
	return nil
}

func openInput() (reportReader, error) {
	p, err := inputPath()
	if err != nil {
		return nil, err
	}
	h, err := createFile(p, windows.GENERIC_READ, windows.FILE_FLAG_OVERLAPPED)
	if err != nil {
		return nil, err
	}
	ready, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(ready)
		windows.CloseHandle(h)
		return nil, err
	}
	return &hidReport{h: h, ready: ready, stop: stop}, nil
}

// Monitor follows the key depth while ctx is alive, calling depth with the app
// key ID and the distance in millimetres. It always turns the reports off.
// The device lock is held only for the commands, never for the report wait, so
// the rest of the app keeps talking to the keyboard during a live test.
func Monitor(ctx context.Context, depth func(keyID int, mm float64)) error {
	return MonitorReady(ctx, depth, nil)
}

// MonitorReady is Monitor with a ready callback that fires once, before the
// wait, with whether the reports really started. The app uses it to tell the
// window the live test is running.
func MonitorReady(ctx context.Context, depth func(keyID int, mm float64), ready func(error)) error {
	d, err := openDevice()
	if err != nil {
		if ready != nil {
			ready(err)
		}
		return err
	}
	defer d.close()
	return monitorReady(lockedPort{d}, ctx, depth, ready, openReports)
}
