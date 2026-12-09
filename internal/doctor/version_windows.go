//go:build windows

package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")
var querySystemDirectory = kernel.NewProc("GetSystemDirectoryW")
var queryDriveType = kernel.NewProc("GetDriveTypeW")

func platformLocalPath(path string) bool {
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' {
		return false
	}
	root, err := syscall.UTF16PtrFromString(volume + string(filepath.Separator))
	if err != nil {
		return false
	}
	n, _, _ := queryDriveType.Call(uintptr(unsafe.Pointer(root)))
	// DRIVE_REMOVABLE, DRIVE_FIXED, DRIVE_CDROM and DRIVE_RAMDISK.
	return n == 2 || n == 3 || n == 5 || n == 6
}

// platformLongPath expands legacy 8.3 spellings while keeping junctions and
// symlinks as named paths. File identity alone would incorrectly merge distinct
// Python venv paths that deliberately link to one executable.
func platformLongPath(path string) string {
	if !strings.ContainsRune(path, '~') || !filepath.IsAbs(path) || !platformLocalPath(path) {
		return path
	}
	input, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return path
	}
	buf := make([]uint16, syscall.MAX_PATH)
	n, err := syscall.GetLongPathName(input, &buf[0], uint32(len(buf)))
	if err == nil && n >= uint32(len(buf)) && n <= 32768 {
		buf = make([]uint16, n)
		n, err = syscall.GetLongPathName(input, &buf[0], uint32(len(buf)))
	}
	if err != nil || n == 0 || n >= uint32(len(buf)) {
		return path
	}
	full := syscall.UTF16ToString(buf[:n])
	if !filepath.IsAbs(full) || !platformLocalPath(full) {
		return path
	}
	return filepath.Clean(full)
}

// platformVersion reads Windows version-resource data without loading the
// diagnosed binary into this process or executing its entry point. DLL lookup
// is restricted to the Windows system directory.
func platformVersion(path string) (string, string) {
	canonicalPath, err := filepath.EvalSymlinks(path)
	if err != nil || !platformLocalPath(canonicalPath) {
		return "", ""
	}
	fi, err := os.Stat(canonicalPath)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() <= 0 || fi.Size() > 200<<20 {
		return "", ""
	}
	var sysdir [32768]uint16
	n, _, _ := querySystemDirectory.Call(uintptr(unsafe.Pointer(&sysdir[0])), uintptr(len(sysdir)))
	if n == 0 || n >= uintptr(len(sysdir)) {
		return "", ""
	}
	canonical := filepath.Join(syscall.UTF16ToString(sysdir[:n]), "version.dll")
	if !filepath.IsAbs(canonical) {
		return "", ""
	}
	dll := syscall.NewLazyDLL(canonical)
	getSize := dll.NewProc("GetFileVersionInfoSizeW")
	getInfo := dll.NewProc("GetFileVersionInfoW")
	query := dll.NewProc("VerQueryValueW")
	if getSize.Find() != nil || getInfo.Find() != nil || query.Find() != nil {
		return "", ""
	}

	input, err := syscall.UTF16PtrFromString(canonicalPath)
	if err != nil {
		return "", ""
	}
	var ignored uint32
	size, _, _ := getSize.Call(uintptr(unsafe.Pointer(input)), uintptr(unsafe.Pointer(&ignored)))
	if size == 0 || size > 1<<20 {
		return "", ""
	}
	buf := make([]byte, int(size))
	ok, _, _ := getInfo.Call(uintptr(unsafe.Pointer(input)), 0, size, uintptr(unsafe.Pointer(&buf[0])))
	if ok == 0 {
		return "", ""
	}
	subblock, _ := syscall.UTF16PtrFromString(`\`)
	var ptr *uint32
	var length uint32
	ok, _, _ = query.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(subblock)),
		uintptr(unsafe.Pointer(&ptr)), uintptr(unsafe.Pointer(&length)))
	if ok == 0 || ptr == nil || length < 52 {
		return "", ""
	}
	data := unsafe.Slice(ptr, 13)
	if data[0] != 0xFEEF04BD {
		return "", ""
	}
	// Use the package version in PATH only for Node comparisons. For Python
	// print the raw four-part file metadata; Python uses its own encoding.
	if strings.EqualFold(filepath.Base(path), "node.exe") {
		ms, ls := data[2], data[3]
		if ms == 0 && ls == 0 {
			return "", ""
		}
		return fmt.Sprintf("%d.%d.%d", ms>>16, ms&0xffff, ls>>16), "windows-file-version"
	}
	ms, ls := data[2], data[3]
	if ms == 0 && ls == 0 {
		return "", ""
	}
	return fmt.Sprintf("%d.%d.%d.%d", ms>>16, ms&0xffff, ls>>16, ls&0xffff), "windows-file-version"
}
