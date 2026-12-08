// Package pxo decodes first-frame thumbnails from Pixelorama ZIP projects.
package pxo

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"strings"
)

const (
	maxMetadata = 32 << 20
	maxPreview  = 2 << 20
	maxPixels   = 16 << 20
	maxLayout   = 16384
)

// ErrNoFirstFrame reports that no supported first-frame representation was saved.
var ErrNoFirstFrame = errors.New("first-frame preview is unavailable")

type project struct {
	Width        int        `json:"size_x"`
	Height       int        `json:"size_y"`
	CurrentFrame *int       `json:"current_frame"`
	ColorMode    *int       `json:"color_mode"`
	Frames       firstFrame `json:"frames"`
}

// Keep only the first frame. Later frame metadata is skipped by the JSON scanner.
type firstFrame struct {
	Cels     []cel
	Present  bool
	Multiple bool
}

func (f *firstFrame) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, err := dec.Token(); err != nil || token != json.Delim('[') {
		return fmt.Errorf("expected a frames array")
	}
	if !dec.More() {
		return nil
	}
	var frame struct {
		Cels []cel `json:"cels"`
	}
	if err := dec.Decode(&frame); err != nil {
		return err
	}
	*f = firstFrame{Cels: frame.Cels, Present: true, Multiple: dec.More()}
	return nil
}

// IsProject recognizes a Pixelorama ZIP without reading any image data.
func IsProject(r io.ReaderAt, size int64) bool {
	archive, err := zip.NewReader(r, size)
	if err != nil {
		return false
	}
	var metadata, imageData bool
	var marker *zip.File
	for _, file := range archive.File {
		switch file.Name {
		case "mimetype":
			marker = file
		case "data.json":
			metadata = true
		case "preview.png", "image_data/final_images/1":
			imageData = true
		default:
			imageData = imageData || strings.HasPrefix(file.Name, "image_data/frames/1/layer_")
		}
	}
	if !metadata {
		return false
	}
	if marker == nil {
		return imageData
	}
	mime, err := readMember(marker, 128)
	return err == nil && isPixeloramaMIME(string(mime))
}

func isPixeloramaMIME(mime string) bool {
	return mime == "application/x-pixelorama" || mime == "image/pxo"
}

// DecodeFirstFrame uses the embedded preview only when it depicts frame zero.
// Otherwise it looks for a saved composite or renders the first frame's pixels.
func DecodeFirstFrame(r io.ReaderAt, size int64) (image.Image, error) {
	archive, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("open PXO archive: %w", err)
	}
	files := make(map[string]*zip.File)
	for _, file := range archive.File {
		if _, exists := files[file.Name]; exists {
			return nil, fmt.Errorf("duplicate PXO member %q", file.Name)
		}
		files[file.Name] = file
	}
	if marker := files["mimetype"]; marker != nil {
		mime, err := readMember(marker, 128)
		if err != nil {
			return nil, err
		}
		if !isPixeloramaMIME(string(mime)) {
			return nil, fmt.Errorf("unexpected PXO MIME marker %q", mime)
		}
	}
	metadata, err := readMember(files["data.json"], maxMetadata)
	if err != nil {
		return nil, fmt.Errorf("read PXO data.json: %w", err)
	}
	var p project
	if err := json.Unmarshal(metadata, &p); err != nil {
		return nil, fmt.Errorf("decode PXO metadata: %w", err)
	}
	if !p.Frames.Present || p.Width <= 0 || p.Height <= 0 || (p.CurrentFrame != nil && *p.CurrentFrame < 0) {
		return nil, fmt.Errorf("invalid PXO canvas or timeline")
	}
	firstSelected := p.CurrentFrame != nil && *p.CurrentFrame == 0
	onlyFrame := !p.Frames.Multiple && p.CurrentFrame == nil
	if preview := files["preview.png"]; preview != nil && (firstSelected || onlyFrame) {
		img, err := decodePreview(preview)
		if err == nil {
			return img, nil
		}
		// A corrupt preview can still have a usable first-frame composite.
	}
	if !fitsCanvas(p.Width, p.Height) {
		return nil, fmt.Errorf("PXO canvas exceeds decoding limits")
	}
	if p.ColorMode != nil && *p.ColorMode != 5 && *p.ColorMode != -1 {
		return nil, fmt.Errorf("%w: unsupported raw color mode %d", ErrNoFirstFrame, *p.ColorMode)
	}
	bounds := image.Rect(0, 0, p.Width, p.Height)
	if saved := files["image_data/final_images/1"]; saved != nil {
		return readRGBA(saved, bounds)
	}
	if p.ColorMode != nil && *p.ColorMode == -1 {
		return nil, fmt.Errorf("%w: indexed layers need a saved composite", ErrNoFirstFrame)
	}
	var layout struct {
		Layers []layer `json:"layers"`
	}
	if err := json.Unmarshal(metadata, &layout); err != nil {
		return nil, fmt.Errorf("decode PXO layers: %w", err)
	}
	return renderFirstFrame(files, bounds, layout.Layers, p.Frames.Cels)
}

func fitsCanvas(w, h int) bool {
	return w > 0 && h > 0 && w <= maxLayout && h <= maxLayout && w*h <= maxPixels
}

func decodePreview(file *zip.File) (image.Image, error) {
	data, err := readMember(file, maxPreview)
	if err != nil {
		return nil, err
	}
	r := bytes.NewReader(data)
	cfg, err := png.DecodeConfig(r)
	if err != nil {
		return nil, err
	}
	if cfg.Width > 256 || cfg.Height > 256 {
		return nil, fmt.Errorf("embedded preview exceeds 256 pixels per side")
	}
	r.Reset(data)
	return png.Decode(r)
}

func readRGBA(file *zip.File, bounds image.Rectangle) (*image.NRGBA, error) {
	n := bounds.Dx() * bounds.Dy() * 4
	if file == nil || file.UncompressedSize64 != uint64(n) {
		return nil, fmt.Errorf("missing or invalid %dx%d raw RGBA image", bounds.Dx(), bounds.Dy())
	}
	pix, err := readMember(file, int64(n))
	if err != nil {
		return nil, err
	}
	if len(pix) != n {
		return nil, fmt.Errorf("invalid raw RGBA length")
	}
	return &image.NRGBA{Pix: pix, Stride: bounds.Dx() * 4, Rect: bounds}, nil
}

func readMember(file *zip.File, limit int64) ([]byte, error) {
	if file == nil {
		return nil, fs.ErrNotExist
	}
	if file.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("PXO member %q exceeds decoding limits", file.Name)
	}
	r, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data := make([]byte, int(file.UncompressedSize64))
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, fmt.Errorf("read PXO member %q: %w", file.Name, err)
	}
	// Observe EOF so archive/zip verifies the member's CRC.
	var extra [1]byte
	if n, err := io.ReadFull(r, extra[:]); n != 0 || err != io.EOF {
		return nil, fmt.Errorf("PXO member %q has invalid length or checksum", file.Name)
	}
	return data, nil
}
