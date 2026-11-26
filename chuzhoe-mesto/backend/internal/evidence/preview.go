package evidence

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"mime"
	"net/http"
)

func DecodePhoto(data []byte, declared string) ([]byte, string, error) {
	detected := http.DetectContentType(data)
	if detected != "image/jpeg" && detected != "image/png" {
		return nil, "", errors.New("unsupported image")
	}
	supplied, _, err := mime.ParseMediaType(declared)
	if err != nil || supplied != detected {
		return nil, "", errors.New("image MIME mismatch")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 24_000_000 {
		return nil, "", errors.New("image dimensions invalid")
	}
	original, format, err := image.Decode(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, "", errors.New("image invalid")
	}
	width, height := cfg.Width, cfg.Height
	if width > 1200 || height > 1200 {
		if width >= height {
			height = height * 1200 / width
			width = 1200
		} else {
			width = width * 1200 / height
			height = 1200
		}
		if width < 1 {
			width = 1
		}
		if height < 1 {
			height = 1
		}
	}
	preview := image.NewRGBA(image.Rect(0, 0, width, height))
	// A bounded nearest-neighbour derivative avoids decoding metadata or copying EXIF.
	// Flatten transparency onto white rather than introducing black backgrounds.
	bounds := original.Bounds()
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r, g, b, a := original.At(bounds.Min.X+x*cfg.Width/width, bounds.Min.Y+y*cfg.Height/height).RGBA()
			preview.SetRGBA(x, y, color.RGBA{uint8((r + 65535 - a) >> 8), uint8((g + 65535 - a) >> 8), uint8((b + 65535 - a) >> 8), 255})
		}
	}
	var out bytes.Buffer
	if err = jpeg.Encode(&out, preview, &jpeg.Options{Quality: 85}); err != nil {
		return nil, "", err
	}
	return out.Bytes(), detected, nil
}
