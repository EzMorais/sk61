package auto

import (
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	setWindowsHookEx    = user32.NewProc("SetWindowsHookExW")
	unhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	callNextHookEx      = user32.NewProc("CallNextHookEx")
	getMessage          = user32.NewProc("GetMessageW")
	postThreadMessage   = user32.NewProc("PostThreadMessageW")
	sendInput           = user32.NewProc("SendInput")
)

const (
	whKeyboardLL   = 13
	wmQuit         = 0x0012
	flagExtended   = 0x01
	flagInjected   = 0x10
	flagUp         = 0x80
	inputKeyboard  = 1
	keyExtended    = 0x1
	keyUp          = 0x2
	keyScan        = 0x8
	scanRightShift = 0x36
)

type hookEvent struct {
	vk, scan, flags, time uint32
	extra                 uintptr
}

type input struct {
	kind  uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	_     uint32
	extra uintptr
	_     [8]byte
}

func send(out []Out) {
	if len(out) == 0 {
		return
	}
	in := make([]input, len(out))
	for i, o := range out {
		in[i] = input{kind: inputKeyboard, scan: o.Key & 0xFF, flags: keyScan}
		if o.Key>>8 == 0xE0 {
			in[i].flags |= keyExtended
		}
		if !o.Down {
			in[i].flags |= keyUp
		}
	}
	sendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}

// The hook runs on its own thread. Windows allows one callback per process
// here, so the running engine is a package variable.
var (
	mu       sync.Mutex
	running  *Engine
	timer    *time.Timer
	thread   uint32
	done     chan struct{}
	callback = windows.NewCallback(onKey)
)

func schedule() {
	if timer != nil {
		timer.Stop()
		timer = nil
	}
	if next := running.Next(); !next.IsZero() {
		e := running
		timer = time.AfterFunc(time.Until(next), func() {
			mu.Lock()
			var out []Out
			if running == e {
				out = e.Tick(time.Now())
				schedule()
			}
			// Sending can wait for the hook thread, which may be waiting for mu.
			mu.Unlock()
			send(out)
		})
	}
}

func onKey(code int, wparam uintptr, ev *hookEvent) uintptr {
	if code == 0 && ev.flags&flagInjected == 0 {
		k := uint16(ev.scan & 0xFF)
		if ev.flags&flagExtended != 0 && k != scanRightShift {
			k |= 0xE000
		}
		mu.Lock()
		pass := true
		if running != nil {
			var out []Out
			out, pass = running.Key(k, ev.flags&flagUp == 0, time.Now())
			send(out)
			schedule()
		}
		mu.Unlock()
		if !pass {
			return 1
		}
	}
	r, _, _ := callNextHookEx.Call(0, uintptr(code), wparam, uintptr(unsafe.Pointer(ev)))
	return r
}

// Set replaces the rules in use. Empty rules remove the keyboard hook. Any key
// held only by the old rules is released. Call it from one goroutine.
func Set(r Rules) error {
	mu.Lock()
	var out []Out
	if running != nil {
		out = running.Release()
		running = nil
	}
	if timer != nil {
		timer.Stop()
		timer = nil
	}
	if !r.Empty() {
		running = New(r)
	}
	mu.Unlock()
	send(out)
	if r.Empty() {
		unhook()
		return nil
	}
	if done != nil {
		return nil
	}
	started := make(chan error)
	done = make(chan struct{})
	go hook(started, done)
	err := <-started
	if err != nil {
		done = nil
		mu.Lock()
		running = nil
		mu.Unlock()
	}
	return err
}

func hook(started chan<- error, done chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(done)
	h, _, err := setWindowsHookEx.Call(whKeyboardLL, callback, 0, 0)
	if h == 0 {
		started <- err
		return
	}
	defer unhookWindowsHookEx.Call(h)
	thread = windows.GetCurrentThreadId()
	var msg [64]byte
	started <- nil
	for {
		// Returns 0 for WM_QUIT and -1 for an error.
		if n, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0); int32(n) <= 0 {
			return
		}
	}
}

func unhook() {
	if done == nil {
		return
	}
	for {
		postThreadMessage.Call(uintptr(thread), wmQuit, 0, 0)
		select {
		case <-done:
			done = nil
			return
		case <-time.After(50 * time.Millisecond): // the thread had no queue yet
		}
	}
}
