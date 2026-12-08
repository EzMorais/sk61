//go:build windows

package fun60

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// close must make a report read that is already waiting return, like it does
// on the keyboard when the depth reports are turned off. A named pipe stands in
// for the HID collection, so this runs without hardware.
func TestCloseMakesReportReadReturn(t *testing.T) {
	name := fmt.Sprintf(`\\.\pipe\fun60-report-%d`, time.Now().UnixNano())
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateNamedPipe(namePtr,
		windows.PIPE_ACCESS_INBOUND|windows.FILE_FLAG_OVERLAPPED,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT,
		1, 0, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	client, err := windows.CreateFile(namePtr, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		windows.CloseHandle(h)
		t.Fatal(err)
	}
	defer windows.CloseHandle(client)
	// The client is already connected, so this returns ERROR_PIPE_CONNECTED.
	if err := windows.ConnectNamedPipe(h, nil); err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
		windows.CloseHandle(h)
		t.Fatal(err)
	}

	ready, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		t.Fatal(err)
	}
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(ready)
		windows.CloseHandle(h)
		t.Fatal(err)
	}
	r := &hidReport{h: h, ready: ready, stop: stop}

	done := make(chan error, 1)
	go func() {
		_, err := r.read(make([]byte, 64))
		done <- err
	}()
	time.Sleep(100 * time.Millisecond) // let the read reach WaitForMultipleObjects

	began := time.Now()
	if err := r.close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("read returned %v, want context.Canceled", err)
		}
		if waited := time.Since(began); waited > time.Second {
			t.Fatalf("read returned only after %v", waited)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the read did not return after close")
	}
	r.close() // a second close must be harmless
}
