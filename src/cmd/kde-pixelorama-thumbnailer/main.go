package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"strconv"

	"github.com/zincles/kde-pixelorama-thumbnailer/src/pxo"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "kde-pixelorama-thumbnailer:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("usage: kde-pixelorama-thumbnailer INPUT OUTPUT SIZE")
	}
	size, err := strconv.Atoi(args[2])
	if err != nil || size <= 0 {
		return fmt.Errorf("invalid thumbnail size %q", args[2])
	}
	input, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular PXO file")
	}
	img, err := pxo.DecodeFirstFrame(input, info.Size())
	if err != nil {
		return err
	}

	output, err := os.OpenFile(args[1], os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer output.Close()
	outInfo, err := output.Stat()
	if err != nil {
		return err
	}
	if os.SameFile(info, outInfo) {
		return fmt.Errorf("input and output refer to the same file")
	}
	if err := output.Truncate(0); err != nil {
		return err
	}
	if err := png.Encode(output, limitSize(img, size)); err != nil {
		return err
	}
	return output.Close()
}

func limitSize(src image.Image, size int) image.Image {
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	longest := max(w, h)
	if longest <= size {
		return src
	}
	width, height := max(1, w*size/longest), max(1, h*size/longest)
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		sy := bounds.Min.Y + (2*y+1)*h/(2*height)
		for x := range width {
			sx := bounds.Min.X + (2*x+1)*w/(2*width)
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}
