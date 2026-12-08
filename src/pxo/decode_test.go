package pxo

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func archive(t *testing.T, metadata string, members map[string][]byte) *bytes.Reader {
	t.Helper()
	var dst bytes.Buffer
	w := zip.NewWriter(&dst)
	add := func(name string, data []byte) {
		t.Helper()
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	add("data.json", []byte(metadata))
	add("mimetype", []byte("application/x-pixelorama"))
	for name, data := range members {
		add(name, data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(dst.Bytes())
}

func thumbnailPNG(t *testing.T, pixel color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, pixel)
	var dst bytes.Buffer
	if err := png.Encode(&dst, img); err != nil {
		t.Fatal(err)
	}
	return dst.Bytes()
}

func requirePixel(t *testing.T, img image.Image, x, y int, want color.NRGBA) {
	t.Helper()
	if got := color.NRGBAModel.Convert(img.At(x, y)); got != want {
		t.Errorf("pixel at (%d,%d) = %v, want %v", x, y, got, want)
	}
}

func TestPreviewMatchesFirstFrame(t *testing.T) {
	red := color.NRGBA{R: 255, A: 128}
	r := archive(t, `{"size_x":1,"size_y":1,"current_frame":0,"frames":[{}, {}]}`, map[string][]byte{
		"preview.png":               thumbnailPNG(t, red),
		"image_data/final_images/2": []byte("invalid later frame"),
	})
	img, err := DecodeFirstFrame(r, r.Size())
	if err != nil {
		t.Fatal(err)
	}
	requirePixel(t, img, 0, 0, red)
}

func TestSavedCompositeOverridesLaterPreview(t *testing.T) {
	r := archive(t, `{"size_x":1,"size_y":1,"current_frame":1,"color_mode":-1,"frames":[{},{}]}`, map[string][]byte{
		"preview.png":               thumbnailPNG(t, color.NRGBA{B: 255, A: 255}),
		"image_data/final_images/1": {255, 0, 0, 127},
		"image_data/final_images/2": {0, 0, 255, 255},
	})
	img, err := DecodeFirstFrame(r, r.Size())
	if err != nil {
		t.Fatal(err)
	}
	requirePixel(t, img, 0, 0, color.NRGBA{R: 255, A: 127})
}

func TestRenderFirstFrame(t *testing.T) {
	r := archive(t, `{
		"size_x":3,"size_y":1,"current_frame":1,"color_mode":5,
		"layers":[{"type":0}, {"type":0,"opacity":0.5}, {"type":1,"visible":false}, {"parent":2}],
		"frames":[{"cels":[
			{"offset":"(-1, 0)","image_size":"Vector2i(4, 1)"},
			{"offset":"(1, 0)","image_size":"Vector2i(2, 1)","z_index":-2},
			{}, {}
		]}, {"cels":["unrelated later frame"]}]
	}`, map[string][]byte{
		"preview.png":                 thumbnailPNG(t, color.NRGBA{B: 255, A: 255}),
		"image_data/frames/1/layer_1": {0, 255, 0, 255, 255, 0, 0, 255, 0, 255, 0, 255, 0, 0, 0, 0},
		"image_data/frames/1/layer_2": {0, 0, 255, 255, 0, 0, 255, 255},
	})
	img, err := DecodeFirstFrame(r, r.Size())
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 3, 1) {
		t.Fatal(img.Bounds())
	}
	requirePixel(t, img, 0, 0, color.NRGBA{R: 255, A: 255})
	requirePixel(t, img, 1, 0, color.NRGBA{G: 255, A: 255})
	requirePixel(t, img, 2, 0, color.NRGBA{B: 255, A: 128})
}

func TestLaterPreviewIsNeverUsed(t *testing.T) {
	r := archive(t, `{"size_x":1,"size_y":1,"current_frame":1,"layers":[{"type":2}],"frames":[{"cels":[{}]},{}]}`, map[string][]byte{
		"preview.png": thumbnailPNG(t, color.NRGBA{B: 255, A: 255}),
	})
	if _, err := DecodeFirstFrame(r, r.Size()); !errors.Is(err, ErrNoFirstFrame) {
		t.Fatalf("got %v, want ErrNoFirstFrame", err)
	}
}

func TestTruncatedComposite(t *testing.T) {
	r := archive(t, `{"size_x":1,"size_y":1,"frames":[{}]}`, map[string][]byte{
		"image_data/final_images/1": {255, 0, 0},
	})
	if _, err := DecodeFirstFrame(r, r.Size()); err == nil {
		t.Fatal("accepted a truncated composite")
	}
}
