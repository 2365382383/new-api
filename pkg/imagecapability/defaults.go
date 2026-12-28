package imagecapability

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	maxImageDimension = 3840
	maxImagePixels    = 3840 * 2160
)

var (
	defaultAspectRatios = []string{
		"auto", "1:1", "1:4", "1:8", "2:3", "3:2", "3:4", "4:1", "4:3", "4:5",
		"5:4", "8:1", "9:16", "16:9", "19.5:9", "9:19.5", "20:9", "9:20", "21:9",
	}
	defaultResolutions = []string{"1K", "2K", "4K"}
)

// DefaultCapability provides the shared OpenAI-compatible image options for
// models without an image declaration.
func DefaultCapability() Capability {
	return Capability{
		Provider:                  ProviderOpenAI,
		SizeMode:                  SizeModeAspectRatioResolution,
		AspectRatios:              append([]string(nil), defaultAspectRatios...),
		Resolutions:               append([]string(nil), defaultResolutions...),
		Qualities:                 []string{"auto", "low", "medium", "high"},
		OutputFormats:             []string{"png", "jpeg", "webp"},
		DefaultAspectRatio:        "1:1",
		DefaultResolution:         "1K",
		DefaultQuality:            "auto",
		DefaultOutputFormat:       "png",
		SupportsEditing:           true,
		SupportsModeration:        true,
		SupportsOutputCompression: true,
		MaxImages:                 10,
	}
}

func IsImagenModel(modelName string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(modelName)), "imagen-")
}

// DimensionsFor converts the shared ratio/resolution presets into the size
// format expected by OpenAI-compatible image endpoints. The result remains
// within gpt-image-2's documented dimension and pixel limits.
func DimensionsFor(aspectRatio, resolution string) (string, error) {
	aspectRatio = strings.ToLower(strings.TrimSpace(aspectRatio))
	resolution = strings.ToUpper(strings.TrimSpace(resolution))
	if aspectRatio == "auto" {
		return "auto", nil
	}
	if aspectRatio == "" {
		aspectRatio = "1:1"
	}
	if resolution == "" {
		resolution = "1K"
	}
	longEdge, err := resolutionLongEdge(resolution)
	if err != nil {
		return "", err
	}
	parts := strings.Split(aspectRatio, ":")
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid image aspect ratio %q", aspectRatio)
	}
	widthRatio, err := strconv.ParseFloat(parts[0], 64)
	if err != nil || widthRatio <= 0 {
		return "", fmt.Errorf("invalid image aspect ratio %q", aspectRatio)
	}
	heightRatio, err := strconv.ParseFloat(parts[1], 64)
	if err != nil || heightRatio <= 0 {
		return "", fmt.Errorf("invalid image aspect ratio %q", aspectRatio)
	}
	ratio := widthRatio / heightRatio
	var width, height float64
	if ratio >= 1 {
		width, height = longEdge, longEdge/ratio
	} else {
		width, height = longEdge*ratio, longEdge
	}
	scale := math.Min(1, math.Sqrt(maxImagePixels/(width*height)))
	scale = math.Min(scale, maxImageDimension/math.Max(width, height))
	width = quantizeDimension(width * scale)
	height = quantizeDimension(height * scale)
	if width <= 0 || height <= 0 || width > maxImageDimension || height > maxImageDimension || width*height > maxImagePixels {
		return "", errors.New("image dimensions exceed OpenAI limits")
	}
	return fmt.Sprintf("%.0fx%.0f", width, height), nil
}

func resolutionLongEdge(resolution string) (float64, error) {
	switch resolution {
	case "1K":
		return 1024, nil
	case "2K":
		return 2048, nil
	case "4K":
		return 3840, nil
	}
	if strings.HasSuffix(resolution, "K") {
		value, err := strconv.ParseFloat(strings.TrimSuffix(resolution, "K"), 64)
		if err == nil && value > 0 {
			if value*1024 > maxImageDimension {
				return 0, fmt.Errorf("image resolution %q exceeds the maximum dimension", resolution)
			}
			return value * 1024, nil
		}
	}
	value, err := strconv.ParseFloat(resolution, 64)
	if err == nil && value > 0 {
		if value > maxImageDimension {
			return 0, fmt.Errorf("image resolution %q exceeds the maximum dimension", resolution)
		}
		return value, nil
	}
	return 0, fmt.Errorf("unsupported image resolution %q", resolution)
}

func quantizeDimension(value float64) float64 {
	quantized := math.Floor(value/16) * 16
	if quantized < 16 {
		return 16
	}
	return quantized
}

// WithDefaults fills omitted defaults from the model's own option lists.
func (c Capability) WithDefaults() Capability {
	c.DefaultSize = preferredDefault(c.DefaultSize, c.Sizes)
	c.DefaultAspectRatio = preferredDefault(c.DefaultAspectRatio, c.AspectRatios)
	c.DefaultResolution = preferredDefault(c.DefaultResolution, c.Resolutions)
	c.DefaultQuality = preferredDefault(c.DefaultQuality, c.Qualities)
	c.DefaultOutputFormat = preferredDefault(c.DefaultOutputFormat, c.OutputFormats)
	return c
}

func preferredDefault(preferred string, values []string) string {
	if preferred != "" || len(values) == 0 {
		return preferred
	}
	return values[0]
}
