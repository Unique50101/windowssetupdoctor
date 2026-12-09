package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	productName      = "Windows Setup Doctor"
	wmDestroy        = 0x0002
	wmSize           = 0x0005
	wmSetFont        = 0x0030
	wmCommand        = 0x0111
	wmResult         = 0x8001
	wsChild          = 0x40000000
	wsVisible        = 0x10000000
	wsTabStop        = 0x00010000
	wsVScroll        = 0x00200000
	wsOverlapped     = 0x00cf0000
	wsExClientEdge   = 0x00000200
	cwUseDefault     = 0x80000000
	esReadOnly       = 0x0800
	esAutoHScroll    = 0x0080
	esMultiLine      = 0x0004
	esAutoVScroll    = 0x0040
	bsAutoCheckBox   = 0x0003
	bmSetCheck       = 0x00f1
	bmGetCheck       = 0x00f0
	bstChecked       = 1
	idBrowse         = 101
	idScan           = 102
	idRedact         = 103
	bifReturnOnlyDir = 0x0001
	bifNewDialog     = 0x0040
	bifNonewFolder   = 0x0200
)

var (
	user   = syscall.NewLazyDLL("user32.dll")
	kernel = syscall.NewLazyDLL("kernel32.dll")
	gdi    = syscall.NewLazyDLL("gdi32.dll")
	ole    = syscall.NewLazyDLL("ole32.dll")
	shell  = syscall.NewLazyDLL("shell32.dll")

	createWindow     = user.NewProc("CreateWindowExW")
	defWindowProc    = user.NewProc("DefWindowProcW")
	dispatchMessage  = user.NewProc("DispatchMessageW")
	enableWindow     = user.NewProc("EnableWindow")
	getClientRect    = user.NewProc("GetClientRect")
	getMessage       = user.NewProc("GetMessageW")
	getDpiForWindow  = user.NewProc("GetDpiForWindow")
	getDpiForSystem  = user.NewProc("GetDpiForSystem")
	isDialogMessage  = user.NewProc("IsDialogMessageW")
	loadCursor       = user.NewProc("LoadCursorW")
	messageBox       = user.NewProc("MessageBoxW")
	moveWindow       = user.NewProc("MoveWindow")
	setWindowText    = user.NewProc("SetWindowTextW")
	setFocus         = user.NewProc("SetFocus")
	setDpiAware      = user.NewProc("SetProcessDPIAware")
	sendMessage      = user.NewProc("SendMessageW")
	postMessage      = user.NewProc("PostMessageW")
	postQuitMessage  = user.NewProc("PostQuitMessage")
	registerClass    = user.NewProc("RegisterClassExW")
	showWindow       = user.NewProc("ShowWindow")
	translateMessage = user.NewProc("TranslateMessage")
	getDriveType     = kernel.NewProc("GetDriveTypeW")
	getModuleHandle  = kernel.NewProc("GetModuleHandleW")
	createFont       = gdi.NewProc("CreateFontW")
	deleteObject     = gdi.NewProc("DeleteObject")
	coInitialize     = ole.NewProc("CoInitializeEx")
	coUninitialize   = ole.NewProc("CoUninitialize")
	coFree           = ole.NewProc("CoTaskMemFree")
	browseFolder     = shell.NewProc("SHBrowseForFolderW")
	pathFromPIDL     = shell.NewProc("SHGetPathFromIDListW")
)

type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }
type winMessage struct {
	hwnd           uintptr
	id             uint32
	wParam, lParam uintptr
	time           uint32
	where          point
	private        uint32
}
type windowClass struct {
	size, style             uint32
	proc                    uintptr
	classExtra, windowExtra int32
	module, icon, cursor    uintptr
	background, menu, name  uintptr
	iconSmall               uintptr
}
type browseInfo struct {
	owner, root, display, title uintptr
	flags                       uint32
	callback, parameter         uintptr
	image                       int32
}

type appState struct {
	instance, main                                       uintptr
	header, intro, label, project, browse, scan, private uintptr
	status, output, footer                               uintptr
	headerFont, controlFont, monoFont                    uintptr
	path                                                 string
	dpi                                                  int
	busy                                                 bool
	cancel                                               context.CancelFunc
}
type scanResult struct {
	contents string
	count    int
	err      error
}

var app = appState{dpi: 96}
var results = make(chan scanResult, 1)

func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	setDpiAware.Call()
	hr, _, _ := coInitialize.Call(0, 2)
	if uint32(hr) > 1 {
		showError("Windows could not initialize the folder picker.")
		return
	}
	defer coUninitialize.Call()

	if getDpiForSystem.Find() == nil {
		if dpi, _, _ := getDpiForSystem.Call(); dpi > 0 && dpi < 1000 {
			app.dpi = int(dpi)
		}
	}
	app.instance, _, _ = getModuleHandle.Call(0)
	cursor, _, _ := loadCursor.Call(0, 32512)
	className := wide("UniqueOSSWindowsSetupDoctor")
	wc := windowClass{module: app.instance, cursor: cursor, background: 16,
		name: ptr(className), proc: syscall.NewCallback(windowProc), icon: loadAppIcon(32), iconSmall: loadAppIcon(16)}
	wc.size = uint32(unsafe.Sizeof(wc))
	registered, _, _ := registerClass.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(className)
	if registered == 0 {
		showError("Windows could not register the app window.")
		return
	}
	app.main = create(wide("UniqueOSSWindowsSetupDoctor"), productName, 0, wsOverlapped,
		cwUseDefault, cwUseDefault, uintptr(scale(840)), uintptr(scale(660)), 0, 0)
	if app.main == 0 {
		showError("Windows could not open the app.")
		return
	}
	if getDpiForWindow.Find() == nil {
		if dpi, _, _ := getDpiForWindow.Call(app.main); dpi > 0 && dpi < 1000 {
			app.dpi = int(dpi)
		}
	}
	if !addControls() {
		showError("Windows could not initialize the app controls.")
		return
	}
	defer closeFonts()
	positionControls()
	showWindow.Call(app.main, 1)
	setFocus.Call(app.browse)
	var msg winMessage
	for {
		result, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		if handled, _, _ := isDialogMessage.Call(app.main, uintptr(unsafe.Pointer(&msg))); handled != 0 {
			continue
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func wide(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}
func ptr(s *uint16) uintptr { return uintptr(unsafe.Pointer(s)) }

func create(class *uint16, title string, ex, style, x, y, width, height, parent, id uintptr) uintptr {
	text := wide(title)
	hwnd, _, _ := createWindow.Call(ex, ptr(class), ptr(text), style, x, y, width, height, parent, id, app.instance, 0)
	runtime.KeepAlive(class)
	runtime.KeepAlive(text)
	return hwnd
}

func control(class, text string, ex, style, id uintptr) uintptr {
	return create(wide(class), text, ex, wsChild|wsVisible|style, 0, 0, 0, 0, app.main, id)
}

func addControls() bool {
	app.header = control("STATIC", productName, 0, 0, 0)
	app.intro = control("STATIC", "Find Python and Node setup mismatches without changing your machine.", 0, 0, 0)
	app.label = control("STATIC", "Project folder", 0, 0, 0)
	app.project = control("EDIT", "Choose a local project folder", wsExClientEdge, esReadOnly|esAutoHScroll|wsTabStop, 0)
	app.browse = control("BUTTON", "&Browse…", 0, wsTabStop, idBrowse)
	app.scan = control("BUTTON", "&Scan setup", 0, wsTabStop, idScan)
	app.private = control("BUTTON", "&Hide private paths in the report", 0, bsAutoCheckBox|wsTabStop, idRedact)
	app.status = control("STATIC", "Ready to scan", 0, 0, 0)
	app.output = control("EDIT", "Choose a folder, then select Scan setup.\r\n\r\nThe report shows findings and practical next steps.", wsExClientEdge,
		esReadOnly|esMultiLine|esAutoVScroll|wsVScroll|wsTabStop, 0)
	app.footer = control("STATIC", "UniqueOSS   •   Read-only diagnostics   •   No account or connection needed", 0, 0, 0)

	app.controlFont = font("Segoe UI", 16, 400)
	app.headerFont = font("Segoe UI", 32, 700)
	app.monoFont = font("Consolas", 15, 400)
	for _, hwnd := range []uintptr{app.intro, app.label, app.project, app.browse, app.scan, app.private, app.status, app.footer} {
		if hwnd == 0 {
			return false
		}
		sendMessage.Call(hwnd, wmSetFont, app.controlFont, 1)
	}
	if app.header == 0 || app.output == 0 {
		return false
	}
	sendMessage.Call(app.header, wmSetFont, app.headerFont, 1)
	sendMessage.Call(app.output, wmSetFont, app.monoFont, 1)
	sendMessage.Call(app.private, bmSetCheck, bstChecked, 0)
	enableWindow.Call(app.scan, 0)
	return true
}

func font(faceName string, size int, weight uintptr) uintptr {
	face := wide(faceName)
	h, _, _ := createFont.Call(uintptr(-scale(size)), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, ptr(face))
	runtime.KeepAlive(face)
	return h
}

func closeFonts() {
	for _, handle := range []uintptr{app.controlFont, app.headerFont, app.monoFont} {
		if handle != 0 {
			deleteObject.Call(handle)
		}
	}
}

func scale(n int) int { return n * app.dpi / 96 }

func positionControls() {
	if app.output == 0 {
		return
	}
	var bounds rect
	getClientRect.Call(app.main, uintptr(unsafe.Pointer(&bounds)))
	width, height := int(bounds.right), int(bounds.bottom)
	margin := scale(24)
	available := width - 2*margin
	loc := func(hwnd uintptr, x, y, w, h int) {
		if w > 0 && h > 0 {
			moveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
		}
	}
	loc(app.header, margin, scale(18), available, scale(44))
	loc(app.intro, margin, scale(65), available, scale(25))
	loc(app.label, margin, scale(108), available, scale(20))
	button := scale(112)
	gap := scale(8)
	loc(app.project, margin, scale(132), available-button-gap, scale(30))
	loc(app.browse, width-margin-button, scale(130), button, scale(32))
	loc(app.scan, margin, scale(178), button, scale(32))
	loc(app.private, margin+button+scale(16), scale(182), available-button-scale(16), scale(25))
	loc(app.status, margin, scale(226), available, scale(24))
	loc(app.output, margin, scale(257), available, height-scale(307))
	loc(app.footer, margin, height-scale(37), available, scale(26))
}

func update(hwnd uintptr, value string) {
	s := wide(value)
	setWindowText.Call(hwnd, ptr(s))
	runtime.KeepAlive(s)
}

func showError(value string) {
	msg, title := wide(value), wide(productName)
	messageBox.Call(app.main, ptr(msg), ptr(title), 0x10)
	runtime.KeepAlive(msg)
	runtime.KeepAlive(title)
}

func windowProc(hwnd, message, wparam, lparam uintptr) uintptr {
	switch message {
	case wmSize:
		positionControls()
		return 0
	case wmCommand:
		if (wparam>>16)&0xffff == 0 {
			switch wparam & 0xffff {
			case idBrowse:
				if !app.busy {
					choose()
				}
				return 0
			case idScan:
				if !app.busy && app.path != "" {
					startScan()
				}
				return 0
			}
		}
	case wmResult:
		select {
		case result := <-results:
			app.busy = false
			if app.cancel != nil {
				app.cancel()
				app.cancel = nil
			}
			enableWindow.Call(app.browse, 1)
			enableWindow.Call(app.scan, 1)
			enableWindow.Call(app.private, 1)
			if result.err != nil {
				update(app.status, "Unable to scan")
				update(app.output, result.err.Error())
			} else {
				switch result.count {
				case 0:
					update(app.status, "Scan complete · no findings")
				case 1:
					update(app.status, "Scan complete · 1 finding")
				default:
					update(app.status, fmt.Sprintf("Scan complete · %d findings", result.count))
				}
				update(app.output, result.contents)
			}
		default:
		}
		return 0
	case wmDestroy:
		if app.cancel != nil {
			app.cancel()
		}
		postQuitMessage.Call(0)
		return 0
	}
	r, _, _ := defWindowProc.Call(hwnd, message, wparam, lparam)
	return r
}

func choose() {
	var display, path [260]uint16
	title := wide("Choose a local project folder")
	info := browseInfo{owner: app.main, display: ptr(&display[0]), title: ptr(title),
		flags: bifReturnOnlyDir | bifNewDialog | bifNonewFolder}
	pidl, _, _ := browseFolder.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(title)
	runtime.KeepAlive(display)
	if pidl == 0 {
		return
	}
	defer coFree.Call(pidl)
	if ok, _, _ := pathFromPIDL.Call(pidl, ptr(&path[0])); ok == 0 {
		update(app.status, "Choose a folder on a local drive.")
		return
	}
	local, err := localFolder(syscall.UTF16ToString(path[:]))
	if err != nil {
		update(app.status, err.Error())
		return
	}
	app.path = local
	update(app.project, local)
	update(app.status, "Ready to scan")
	update(app.output, "Select Scan setup to diagnose this folder.")
	enableWindow.Call(app.scan, 1)
	setFocus.Call(app.scan)
}

func localFolder(path string) (string, error) {
	fail := errors.New("choose an existing folder on a local Windows drive")
	if !localDrivePath(path) {
		return "", fail
	}
	root, err := filepath.EvalSymlinks(path)
	if err != nil || !localDrivePath(root) {
		return "", fail
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", fail
	}
	return root, nil
}

func localDrivePath(path string) bool {
	vol := filepath.VolumeName(path)
	if len(vol) != 2 || vol[1] != ':' || !filepath.IsAbs(path) || strings.Contains(path[2:], ":") {
		return false
	}
	systemRoot := wide(vol + "\\")
	kind, _, _ := getDriveType.Call(ptr(systemRoot))
	runtime.KeepAlive(systemRoot)
	// DRIVE_REMOVABLE, DRIVE_FIXED, DRIVE_CDROM, DRIVE_RAMDISK.
	return kind == 2 || kind == 3 || kind == 5 || kind == 6
}

func startScan() {
	app.busy = true
	enableWindow.Call(app.scan, 0)
	enableWindow.Call(app.browse, 0)
	enableWindow.Call(app.private, 0)
	update(app.status, "Checking this folder…")
	update(app.output, "Reading local project settings and environment paths.")
	state, _, _ := sendMessage.Call(app.private, bmGetCheck, 0, 0)
	private := state == bstChecked
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	app.cancel = cancel
	window, project := app.main, app.path
	go func() {
		defer cancel()
		result := scan(ctx, project, private)
		results <- result
		postMessage.Call(window, wmResult, 0, 0)
	}()
}

func scan(ctx context.Context, project string, private bool) scanResult {
	fail := func(s string) scanResult { return scanResult{err: errors.New(s)} }
	project, err := localFolder(project)
	if err != nil {
		return scanResult{err: err}
	}
	own, err := os.Executable()
	if err != nil || !localDrivePath(own) {
		return fail("Open the Windows Setup Doctor app from a local drive.")
	}
	binary := filepath.Join(filepath.Dir(own), "windowssetupdoctor.exe")
	info, err := os.Lstat(binary)
	if err != nil || !info.Mode().IsRegular() {
		return fail("The scanner is missing. Re-extract or reinstall Windows Setup Doctor.")
	}
	args := []string{"scan", "--workspace", project, "--format", "json"}
	if private {
		args = append(args, "--redact")
	}
	// The executable is the fixed companion file; the workspace is only data.
	// Do not use cmd.exe, PowerShell, PATH resolution, or a project working directory.
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = filepath.Dir(binary)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, errout := limitedBuffer{max: maxOutput}, limitedBuffer{max: 16384}
	cmd.Stdout, cmd.Stderr = &out, &errout
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fail("The scan timed out. Try a smaller local folder.")
		}
		return fail("The scanner could not complete this check. Try a different local folder.")
	}
	item, err := decode(out.Bytes())
	if err != nil {
		return scanResult{err: err}
	}
	return scanResult{contents: render(item, private), count: len(item.Findings)}
}
