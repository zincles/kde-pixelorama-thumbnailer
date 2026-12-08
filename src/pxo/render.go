package pxo

import (
	"archive/zip"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"regexp"
	"sort"
	"strconv"
)

const (
	pixelLayer  = 0
	groupLayer  = 1
	audioLayer  = 4
	passThrough = -2
	normal      = 0
)

type layer struct {
	Type     int      `json:"type"`
	Parent   *int     `json:"parent"`
	Visible  *bool    `json:"visible"`
	Opacity  *float64 `json:"opacity"`
	Blend    int      `json:"blend_mode"`
	Clipping bool     `json:"clipping_mask"`
	Animated string   `json:"animated_params"`
	Effects  []struct {
		Enabled *bool `json:"enabled"`
	} `json:"effects"`
}

type cel struct {
	Offset    string   `json:"offset"`
	ImageSize string   `json:"image_size"`
	Opacity   *float64 `json:"opacity"`
	Z         int32    `json:"z_index"`
}

var vector = regexp.MustCompile(`^(?:Vector2i)?\(\s*(-?[0-9]+),\s*(-?[0-9]+)\s*\)$`)
var staticOpacity = regexp.MustCompile(`"opacity"\s*:\s*\{\s*\}`)

func renderFirstFrame(files map[string]*zip.File, bounds image.Rectangle, layers []layer, cels []cel) (*image.NRGBA, error) {
	if len(layers) == 0 || len(layers) != len(cels) || len(layers) > 4096 {
		return nil, fmt.Errorf("%w: invalid layer layout", ErrNoFirstFrame)
	}
	order := make([]int, 0, len(layers))
	visibility := make([]visibilityState, len(layers))
	for i := range layers {
		visible, err := layerVisible(layers, visibility, i)
		if err != nil {
			return nil, err
		}
		if !visible || layers[i].Type == audioLayer {
			continue
		}
		if err := checkLayer(layers[i]); err != nil {
			return nil, fmt.Errorf("layer %d: %w", i+1, err)
		}
		if layers[i].Type == pixelLayer {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := order[i], order[j]
		za, zb := cels[a].Z, cels[b].Z
		left, right := int64(a)+int64(za), int64(b)+int64(zb)
		return left < right || (left == right && za < zb)
	})

	canvas := image.NewNRGBA(bounds)
	remaining := int64(128 << 20)
	for _, i := range order {
		c := cels[i]
		alpha := opacity(layers[i].Opacity) * opacity(c.Opacity)
		if alpha < 0 || alpha > 1 {
			return nil, fmt.Errorf("invalid opacity on layer %d", i+1)
		}
		if alpha == 0 {
			continue
		}
		dimensions, err := parseVector(c.ImageSize, bounds.Size())
		if err != nil || !fitsCanvas(dimensions.X, dimensions.Y) {
			return nil, fmt.Errorf("invalid image size on layer %d", i+1)
		}
		offset, err := parseVector(c.Offset, image.Point{})
		if err != nil || offset.X < -maxLayout || offset.X > maxLayout || offset.Y < -maxLayout || offset.Y > maxLayout {
			return nil, fmt.Errorf("invalid image offset on layer %d", i+1)
		}
		rect := image.Rectangle{Min: offset, Max: offset.Add(dimensions)}
		if !rect.Overlaps(bounds) {
			continue
		}
		remaining -= int64(dimensions.X*dimensions.Y) * 4
		if remaining < 0 {
			return nil, fmt.Errorf("first-frame layers exceed decoding limits")
		}
		name := fmt.Sprintf("image_data/frames/1/layer_%d", i+1)
		img, err := readRGBA(files[name], rect)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		if alpha == 1 {
			draw.Draw(canvas, rect, img, rect.Min, draw.Over)
		} else {
			mask := image.NewUniform(color.Alpha16{A: uint16(math.Round(65535 * alpha))})
			draw.DrawMask(canvas, rect, img, rect.Min, mask, image.Point{}, draw.Over)
		}
	}
	return canvas, nil
}

func checkLayer(l layer) error {
	for _, effect := range l.Effects {
		if effect.Enabled == nil || *effect.Enabled {
			return fmt.Errorf("%w: layer effects need a saved composite", ErrNoFirstFrame)
		}
	}
	if l.Clipping || (l.Animated != "" && !staticOpacity.MatchString(l.Animated)) {
		return fmt.Errorf("%w: clipping or animated opacity needs a saved composite", ErrNoFirstFrame)
	}
	if (l.Type == pixelLayer && l.Blend == normal) || (l.Type == groupLayer && l.Blend == passThrough) {
		return nil
	}
	return fmt.Errorf("%w: layer type %d and blend mode %d need a saved composite", ErrNoFirstFrame, l.Type, l.Blend)
}

type visibilityState uint8

const (
	checking visibilityState = iota + 1
	hidden
	shown
)

func layerVisible(layers []layer, states []visibilityState, index int) (bool, error) {
	switch states[index] {
	case checking:
		return false, fmt.Errorf("cyclic layer hierarchy")
	case hidden:
		return false, nil
	case shown:
		return true, nil
	}
	states[index] = checking
	l := layers[index]
	visible := l.Visible == nil || *l.Visible
	if l.Parent != nil && *l.Parent != -1 {
		parent := *l.Parent
		if parent < 0 || parent >= len(layers) || layers[parent].Type != groupLayer {
			return false, fmt.Errorf("invalid parent for layer %d", index+1)
		}
		parentVisible, err := layerVisible(layers, states, parent)
		if err != nil {
			return false, err
		}
		visible = visible && parentVisible
	}
	states[index] = hidden
	if visible {
		states[index] = shown
	}
	return visible, nil
}

func parseVector(value string, fallback image.Point) (image.Point, error) {
	if value == "" {
		return fallback, nil
	}
	parts := vector.FindStringSubmatch(value)
	if parts == nil {
		return image.Point{}, fmt.Errorf("invalid vector %q", value)
	}
	x, errX := strconv.Atoi(parts[1])
	y, errY := strconv.Atoi(parts[2])
	if errX != nil || errY != nil {
		return image.Point{}, fmt.Errorf("vector is out of range")
	}
	return image.Pt(x, y), nil
}

func opacity(value *float64) float64 {
	if value == nil {
		return 1
	}
	return *value
}
