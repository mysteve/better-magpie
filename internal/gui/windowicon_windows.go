//go:build windows && !nogui

package gui

import (
	"encoding/binary"
	"runtime"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

const (
	wmDPIChanged      = 0x02E0
	imageIcon         = 1
	lrDefaultColor    = 0x0000
	appIconResourceID = 3
)

var (
	user32IconDLL                = windows.NewLazySystemDLL("user32.dll")
	procGetDpiForWindow          = user32IconDLL.NewProc("GetDpiForWindow")
	procGetSystemMetricsForDpi   = user32IconDLL.NewProc("GetSystemMetricsForDpi")
	procLoadImageW               = user32IconDLL.NewProc("LoadImageW")
	procDestroyIcon              = user32IconDLL.NewProc("DestroyIcon")
	procIsWindow                 = user32IconDLL.NewProc("IsWindow")
	windowIconMu                 sync.Mutex
	ownedBigIcon, ownedSmallIcon uintptr
)

// applyWindowIcons sets both ICON_BIG and ICON_SMALL on hwnd at the window's
// exact monitor DPI, picking the matching pre-rendered PNG from the embedded
// RT_GROUP_ICON (#3) resource first and falling back to the multi-size
// icon-windows.ico payload when built without a .syso resource file.
func applyWindowIcons(hwnd uintptr) {
	if hwnd == 0 || !isValidWindow(hwnd) {
		return
	}
	dpi := windowDPI(hwnd)
	bigSize := metricForDPI(w32.SM_CXICON, dpi)
	smallSize := metricForDPI(w32.SM_CXSMICON, dpi)
	bigIcon := loadCrispWindowIcon(bigSize)
	smallIcon := loadCrispWindowIcon(smallSize)

	windowIconMu.Lock()
	defer windowIconMu.Unlock()
	if bigIcon != 0 {
		w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_BIG, bigIcon)
		if ownedBigIcon != 0 && ownedBigIcon != bigIcon {
			procDestroyIcon.Call(ownedBigIcon)
		}
		ownedBigIcon = bigIcon
	}
	if smallIcon != 0 {
		w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_SMALL, smallIcon)
		if ownedSmallIcon != 0 && ownedSmallIcon != smallIcon {
			procDestroyIcon.Call(ownedSmallIcon)
		}
		ownedSmallIcon = smallIcon
	}
}

func refreshWindowIconOnDPI(hwnd uintptr, msg uint32) {
	if msg == wmDPIChanged && hwnd != 0 && hwnd == mainHwnd.Load() {
		applyWindowIcons(hwnd)
	}
}

func isValidWindow(hwnd uintptr) bool {
	if err := procIsWindow.Find(); err != nil {
		return false
	}
	r, _, _ := procIsWindow.Call(hwnd)
	return r != 0
}

func windowDPI(hwnd uintptr) uint32 {
	if err := procGetDpiForWindow.Find(); err == nil {
		if r, _, _ := procGetDpiForWindow.Call(hwnd); r >= 96 {
			return uint32(r)
		}
	}
	return 96
}

func metricForDPI(index int, dpi uint32) int {
	if err := procGetSystemMetricsForDpi.Find(); err == nil {
		if r, _, _ := procGetSystemMetricsForDpi.Call(uintptr(index), uintptr(dpi)); r > 0 {
			return int(r)
		}
	}
	if v := w32.GetSystemMetrics(index); v > 0 {
		return v
	}
	if index == w32.SM_CXSMICON {
		return 16
	}
	return 32
}

func loadCrispWindowIcon(size int) uintptr {
	if size <= 0 {
		return 0
	}
	if err := procLoadImageW.Find(); err == nil {
		inst := w32.GetModuleHandle("")
		r, _, _ := procLoadImageW.Call(
			inst,
			uintptr(appIconResourceID),
			imageIcon,
			uintptr(size),
			uintptr(size),
			lrDefaultColor,
		)
		if r != 0 {
			return r
		}
	}
	return createExactIconFromICO(winTrayIcon, size)
}

func createExactIconFromICO(ico []byte, size int) uintptr {
	pngBytes := pickICOEntry(ico, size)
	if len(pngBytes) == 0 {
		return 0
	}
	h, err := w32.CreateIconFromResourceEx(
		uintptr(unsafe.Pointer(&pngBytes[0])),
		uint32(len(pngBytes)),
		true,
		0x00030000,
		size,
		size,
		lrDefaultColor,
	)
	runtime.KeepAlive(pngBytes)
	if err != nil {
		return 0
	}
	return h
}

func pickICOEntry(ico []byte, desired int) []byte {
	le := binary.LittleEndian
	if len(ico) < 6 || le.Uint16(ico[0:]) != 0 || le.Uint16(ico[2:]) != 1 {
		return nil
	}
	n := int(le.Uint16(ico[4:]))
	if n <= 0 || len(ico) < 6+16*n {
		return nil
	}
	bestIdx := -1
	bestScore := int(^uint(0) >> 1)
	for i := range n {
		e := ico[6+16*i:]
		w := int(e[0])
		if w == 0 {
			w = 256
		}
		sz := int(le.Uint32(e[8:]))
		at := int(le.Uint32(e[12:]))
		if sz <= 0 || at < 6+16*n || at+sz > len(ico) {
			continue
		}
		// Prefer exact match, otherwise smallest entry >= desired (clean downscale),
		// otherwise largest entry < desired.
		score := 0
		if w == desired {
			score = 0
		} else if w > desired {
			score = w - desired
		} else {
			score = 10000 + (desired - w)
		}
		if score < bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	if bestIdx < 0 {
		return nil
	}
	e := ico[6+16*bestIdx:]
	sz := int(le.Uint32(e[8:]))
	at := int(le.Uint32(e[12:]))
	out := make([]byte, sz)
	copy(out, ico[at:at+sz])
	return out
}
