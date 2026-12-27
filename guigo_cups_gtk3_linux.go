//go:build linux && !android && cgo && (loong64 || (guigo_gtk3 && (amd64 || arm64)))

package guigo

/*
#include <stdlib.h>
#include "guigo_cups_gtk3_linux.h"
*/
import "C"

import "unsafe"

func loadCUPS() error {
	cupsOnce.Do(func() {
		if C.guigo3CupsLoad() == 0 {
			cupsError = ErrPrintUnsupported
			return
		}
		cups = cupsAPI{
			Dests: func(_ uintptr, destinations **cupsDestination) int32 {
				return int32(C.guigo3CupsDests((*unsafe.Pointer)(unsafe.Pointer(destinations))))
			},
			FreeDests: func(count int32, destinations *cupsDestination) {
				C.guigo3CupsFreeDests(C.int(count), unsafe.Pointer(destinations))
			},
			Info: func(_ uintptr, destination *cupsDestination) uintptr {
				return uintptr(C.guigo3CupsInfo(unsafe.Pointer(destination)))
			},
			FreeInfo: func(info uintptr) { C.guigo3CupsFreeInfo(C.uintptr_t(info)) },
			Option: func(name string, count int32, options uintptr) *byte {
				key := C.CString(name)
				defer C.free(unsafe.Pointer(key))
				return (*byte)(unsafe.Pointer(C.guigo3CupsOption(key, C.int(count), C.uintptr_t(options))))
			},
			Supported: func(_ uintptr, destination *cupsDestination, info uintptr, name, value string) int32 {
				key, setting := C.CString(name), C.CString(value)
				defer C.free(unsafe.Pointer(key))
				defer C.free(unsafe.Pointer(setting))
				return int32(C.guigo3CupsSupported(unsafe.Pointer(destination), C.uintptr_t(info), key, setting))
			},
			FindDefault: func(_ uintptr, destination *cupsDestination, info uintptr, name string) uintptr {
				key := C.CString(name)
				defer C.free(unsafe.Pointer(key))
				return uintptr(C.guigo3CupsFind(unsafe.Pointer(destination), C.uintptr_t(info), key, 0))
			},
			FindSupported: func(_ uintptr, destination *cupsDestination, info uintptr, name string) uintptr {
				key := C.CString(name)
				defer C.free(unsafe.Pointer(key))
				return uintptr(C.guigo3CupsFind(unsafe.Pointer(destination), C.uintptr_t(info), key, 1))
			},
			Count: func(attr uintptr) int32 {
				return int32(C.guigo3CupsCount(C.uintptr_t(attr)))
			},
			ValueTag: func(attr uintptr) int32 {
				return int32(C.guigo3CupsValueTag(C.uintptr_t(attr)))
			},
			Collection: func(attr uintptr, index int32) uintptr {
				return uintptr(C.guigo3CupsCollection(C.uintptr_t(attr), C.int(index)))
			},
			FindAttribute: func(item uintptr, name string, tag int32) uintptr {
				key := C.CString(name)
				defer C.free(unsafe.Pointer(key))
				return uintptr(C.guigo3CupsFindAttribute(C.uintptr_t(item), key, C.int(tag)))
			},
			MediaName: func(_ uintptr, dest *cupsDestination, info uintptr, name string, flags uint32, media *cupsMedia) int32 {
				key := C.CString(name)
				defer C.free(unsafe.Pointer(key))
				return int32(C.guigo3CupsMediaName(unsafe.Pointer(dest), C.uintptr_t(info), key, C.uint(flags), unsafe.Pointer(media)))
			},
			Integer: func(attribute uintptr, index int32) int32 {
				return int32(C.guigo3CupsInteger(C.uintptr_t(attribute), C.int(index)))
			},
			Range: func(attribute uintptr, index int32, upper *int32) int32 {
				return int32(C.guigo3CupsRange(C.uintptr_t(attribute), C.int(index), (*C.int)(unsafe.Pointer(upper))))
			},
			String: func(attribute uintptr, index int32, _ uintptr) *byte {
				return (*byte)(unsafe.Pointer(C.guigo3CupsString(C.uintptr_t(attribute), C.int(index))))
			},
			MediaCount: func(_ uintptr, destination *cupsDestination, info uintptr, flags uint32) int32 {
				return int32(C.guigo3CupsMediaCount(unsafe.Pointer(destination), C.uintptr_t(info), C.uint(flags)))
			},
			MediaIndex: func(_ uintptr, destination *cupsDestination, info uintptr, index int32, flags uint32, media *cupsMedia) int32 {
				return int32(C.guigo3CupsMediaIndex(unsafe.Pointer(destination), C.uintptr_t(info), C.int(index), C.uint(flags), unsafe.Pointer(media)))
			},
			MediaDefault: func(_ uintptr, destination *cupsDestination, info uintptr, flags uint32, media *cupsMedia) int32 {
				return int32(C.guigo3CupsMediaDefault(unsafe.Pointer(destination), C.uintptr_t(info), C.uint(flags), unsafe.Pointer(media)))
			},
			MediaSize: func(_ uintptr, destination *cupsDestination, info uintptr, width, height int32, flags uint32, media *cupsMedia) int32 {
				return int32(C.guigo3CupsMediaSize(unsafe.Pointer(destination), C.uintptr_t(info), C.int(width), C.int(height), C.uint(flags), unsafe.Pointer(media)))
			},
		}
	})
	return cupsError
}
