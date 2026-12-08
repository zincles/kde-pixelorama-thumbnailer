//go:build cgo

package main

/*
#include "device.h"
*/
import "C"

import (
	"image"
	"image/draw"
	"io"
	"unsafe"

	"github.com/zincles/kde-pixelorama-thumbnailer/src/pxo"
)

type deviceReader struct {
	read    C.PxoReadAtFn
	context unsafe.Pointer
}

func (r deviceReader) ReadAt(p []byte, offset int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	n := C.pxo_read_at(r.read, r.context, unsafe.Pointer(&p[0]), C.size_t(len(p)), C.int64_t(offset))
	if n < 0 || uint64(n) > uint64(len(p)) {
		return 0, io.ErrUnexpectedEOF
	}
	if int(n) != len(p) {
		return int(n), io.EOF
	}
	return int(n), nil
}

//export PxoIdentify
func PxoIdentify(read C.PxoReadAtFn, input unsafe.Pointer, size C.int64_t) C.int {
	if pxo.IsProject(deviceReader{read, input}, int64(size)) {
		return 1
	}
	return 0
}

//export PxoDecode
func PxoDecode(read C.PxoReadAtFn, input unsafe.Pointer, size C.int64_t, allocate C.PxoAllocateFn, output unsafe.Pointer) C.int {
	img, err := pxo.DecodeFirstFrame(deviceReader{read, input}, int64(size))
	if err != nil {
		return 0
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	pixels := C.pxo_allocate(allocate, output, C.int(width), C.int(height))
	if pixels == nil {
		return 0
	}
	// Qt owns this buffer. The bridge only borrows it for this call.
	dst := image.NRGBA{
		Pix:    unsafe.Slice((*byte)(pixels), 4*width*height),
		Stride: 4 * width,
		Rect:   bounds,
	}
	draw.Draw(&dst, bounds, img, bounds.Min, draw.Src)
	return 1
}

func main() {}
