//go:build windows

package windows

import (
	"context"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	followInterval = 100 * time.Millisecond

	processQueryLimitedInformation = 0x1000

	// GetWindow constants.
	gwHwndPrev = 3
)

var (
	procQueryFullProcessImageNameW = kernel32.NewProc(
		"QueryFullProcessImageNameW",
	)

	procGetWindow = user32.NewProc(
		"GetWindow",
	)

	procIsIconic = user32.NewProc(
		"IsIconic",
	)
)

type foregroundWindow struct {
	hwnd     windows.Handle
	pid      uint32
	isWizard bool
}

func (w *Window) followGameWindow(ctx context.Context) {
	ticker := time.NewTicker(followInterval)
	defer ticker.Stop()

	var foreground foregroundWindow

	w.syncGameWindow(&foreground)

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			w.syncGameWindow(&foreground)
		}
	}
}

func (w *Window) syncGameWindow(foreground *foregroundWindow) {
	w.mu.RLock()
	overlayWindow, previous := w.hwnd, w.gameWindow
	w.mu.RUnlock()

	if overlayWindow == 0 {
		return
	}

	gameWindow := foreground.wizardTarget(overlayWindow, previous)
	targetChanged := previous != gameWindow
	w.mu.Lock()
	w.gameWindow = gameWindow
	w.mu.Unlock()
	if targetChanged {
		w.deactivateSearch(false)
	}

	// Kein Wizard101 verfügbar.
	if gameWindow == 0 {
		hideOverlay(overlayWindow)
		return
	}

	minimized, _, _ := procIsIconic.Call(
		uintptr(gameWindow),
	)

	if minimized != 0 {
		hideOverlay(overlayWindow)
		return
	}

	var client rect

	result, _, _ := procGetClientRect.Call(
		uintptr(gameWindow),
		uintptr(
			unsafe.Pointer(&client),
		),
	)

	if result == 0 {
		hideOverlay(overlayWindow)
		return
	}

	topLeft := point{
		X: client.Left,
		Y: client.Top,
	}

	result, _, _ = procClientToScreen.Call(
		uintptr(gameWindow),
		uintptr(
			unsafe.Pointer(&topLeft),
		),
	)

	if result == 0 {
		hideOverlay(overlayWindow)
		return
	}

	width := client.Right - client.Left
	height := client.Bottom - client.Top

	if width <= 0 || height <= 0 {
		hideOverlay(overlayWindow)
		return
	}

	w.mu.Lock()

	sizeChanged :=
		w.width != width ||
			w.height != height

	w.width = width
	w.height = height

	w.mu.Unlock()

	// ------------------------------------------------------------
	// Z-Order
	// ------------------------------------------------------------
	//
	insertAfter := findWindowDirectlyAbove(
		gameWindow,
		overlayWindow,
	)

	procSetWindowPos.Call(
		uintptr(overlayWindow),
		uintptr(insertAfter),
		uintptr(topLeft.X),
		uintptr(topLeft.Y),
		uintptr(width),
		uintptr(height),
		swpNoActivate|
			swpShowWindow,
	)

	if sizeChanged || targetChanged {
		w.render()
	}
}

func (f *foregroundWindow) wizardTarget(overlay, previous windows.Handle) windows.Handle {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == uintptr(overlay) {
		// The bestiary search temporarily owns keyboard focus.
		return previous
	}
	if hwnd == 0 {
		return 0
	}

	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if windows.Handle(hwnd) != f.hwnd || pid != f.pid {
		*f = foregroundWindow{
			hwnd:     windows.Handle(hwnd),
			pid:      pid,
			isWizard: pid != 0 && isWizardProcess(processNameByPID(pid)),
		}
	}
	if f.isWizard {
		return f.hwnd
	}
	return 0
}

// findWindowDirectlyAbove sucht das nächste Fenster oberhalb
// des gelockten Wizard101-Fensters.
//
// Unser eigenes Overlay wird übersprungen.
func findWindowDirectlyAbove(
	gameWindow windows.Handle,
	overlayWindow windows.Handle,
) windows.Handle {
	current := gameWindow

	for {
		previous, _, _ := procGetWindow.Call(
			uintptr(current),
			gwHwndPrev,
		)

		if previous == 0 {
			return 0 // HWND_TOP
		}

		previousWindow := windows.Handle(
			previous,
		)

		if previousWindow == overlayWindow {
			current = previousWindow
			continue
		}

		return previousWindow
	}
}

func hideOverlay(
	overlayWindow windows.Handle,
) {
	procShowWindow.Call(
		uintptr(overlayWindow),
		swHide,
	)
}

// processNameByPID ermittelt den Dateinamen der ausführbaren
// Datei eines Prozesses.
func processNameByPID(
	processID uint32,
) string {
	handle, err := windows.OpenProcess(
		processQueryLimitedInformation,
		false,
		processID,
	)

	if err != nil {
		return ""
	}

	defer windows.CloseHandle(
		handle,
	)

	buffer := make(
		[]uint16,
		1024,
	)

	size := uint32(
		len(buffer),
	)

	result, _, _ := procQueryFullProcessImageNameW.Call(
		uintptr(handle),
		0,
		uintptr(
			unsafe.Pointer(&buffer[0]),
		),
		uintptr(
			unsafe.Pointer(&size),
		),
	)

	if result == 0 {
		return ""
	}

	path := windows.UTF16ToString(
		buffer[:size],
	)

	path = strings.ReplaceAll(
		path,
		"/",
		"\\",
	)

	index := strings.LastIndex(
		path,
		"\\",
	)

	if index >= 0 {
		path = path[index+1:]
	}

	return path
}

// isWizardProcess enthält die bekannten Namen des
// Wizard101-Clients.
func isWizardProcess(
	name string,
) bool {
	return strings.EqualFold(
		name,
		"WizardGraphicalClient.exe",
	) ||
		strings.EqualFold(
			name,
			"Wizard101.exe",
		)
}
