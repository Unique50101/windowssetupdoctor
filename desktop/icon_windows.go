package main

import (
	_ "embed"
	"encoding/binary"
	"runtime"
	"unsafe"
)

//go:embed store/assets/AppIcon.ico
var iconResource []byte

var createIconFromResource = user.NewProc("CreateIconFromResourceEx")

// loadAppIcon loads a BMP-backed resource from the generated ICO at registration.
// Windows will use its default icon if the optional resource cannot be loaded.
func loadAppIcon(size int) uintptr {
	if len(iconResource) < 6 || binary.LittleEndian.Uint16(iconResource[2:]) != 1 {
		return 0
	}
	count := int(binary.LittleEndian.Uint16(iconResource[4:]))
	for n := 0; n < count; n++ {
		at := 6 + 16*n
		if at+16 > len(iconResource) {
			break
		}
		if int(iconResource[at]) != size {
			continue
		}
		length := uint64(binary.LittleEndian.Uint32(iconResource[at+8:]))
		offset := uint64(binary.LittleEndian.Uint32(iconResource[at+12:]))
		if length == 0 || offset+length > uint64(len(iconResource)) {
			continue
		}
		icon, _, _ := createIconFromResource.Call(uintptr(unsafe.Pointer(&iconResource[offset])),
			uintptr(length), 1, 0x00030000, uintptr(size), uintptr(size), 0)
		runtime.KeepAlive(iconResource)
		return icon
	}
	return 0
}
