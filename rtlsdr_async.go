package rtlsdr

/*
#include <stdlib.h>
#include <stdint.h>
*/
import "C"

import (
	"sync"
	"unsafe"
)

// async_registry maps C-allocated context pointers to Go callback functions.
// This allows the C trampoline to forward async sample data to the
// appropriate Go callback.
var (
	async_mu       sync.RWMutex
	async_registry = make(map[unsafe.Pointer]func([]byte))
)

// registerAsyncCallback allocates a C context pointer and stores the
// callback in the global registry. The returned pointer must be passed
// as the ctx parameter to rtlsdr_read_async, and must be freed with
// unregisterAsyncCallback after the async read completes.
func registerAsyncCallback(cb func([]byte)) unsafe.Pointer {
	// Allocate a small C buffer to use as a stable, unique context pointer.
	// We only need a unique address; the content is irrelevant.
	ctx := C.malloc(C.size_t(1))
	if ctx == nil {
		panic("rtlsdr: C.malloc failed in registerAsyncCallback")
	}
	async_mu.Lock()
	async_registry[ctx] = cb
	async_mu.Unlock()
	return ctx
}

// unregisterAsyncCallback removes the callback from the registry and frees
// the C context pointer.
func unregisterAsyncCallback(ctx unsafe.Pointer) {
	async_mu.Lock()
	delete(async_registry, ctx)
	async_mu.Unlock()
	C.free(ctx)
}

//export goRtlsdrAsyncCallback
func goRtlsdrAsyncCallback(buf *C.uchar, length C.uint, ctx unsafe.Pointer) {
	async_mu.RLock()
	cb, ok := async_registry[ctx]
	async_mu.RUnlock()
	if !ok || cb == nil {
		return
	}
	// C.GoBytes copies the data into a Go-allocated slice. This is
	// necessary because the C buffer may be reused or freed after
	// the callback returns.
	data := C.GoBytes(unsafe.Pointer(buf), C.int(length))
	cb(data)
}
