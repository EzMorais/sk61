package main

import (
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// processes maps every process ID to its lower-case program name. It reads a
// system snapshot and opens none of the processes.
func processes() map[uint32]string {
	out := map[uint32]string{}
	h, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(h)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(h, &e); err == nil; err = windows.Process32Next(h, &e) {
		out[e.ProcessID] = strings.ToLower(windows.UTF16ToString(e.ExeFile[:]))
	}
	return out
}

func foreground(procs map[uint32]string) string {
	var pid uint32
	windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &pid)
	return procs[pid]
}

var (
	windowText = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowTextLengthW")
	found      []uint32
	onWindow   = windows.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		if n, _, _ := windowText.Call(uintptr(h)); n > 0 && windows.IsWindowVisible(h) {
			var pid uint32
			windows.GetWindowThreadProcessId(h, &pid)
			found = append(found, pid)
		}
		return 1
	})
)

// openPrograms lists programs that have a window. Call it from one goroutine.
func openPrograms() []string {
	found = nil
	windows.EnumWindows(onWindow, nil)
	procs := processes()
	skip := []string{"", "explorer.exe", "applicationframehost.exe", "textinputhost.exe", "systemsettings.exe", "sk61.exe"}
	out := []string{}
	for _, pid := range found {
		if n := procs[pid]; !slices.Contains(skip, n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}
