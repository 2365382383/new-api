package model

import (
	"errors"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/imagecapability"
)

const maxModelCapabilitiesBytes = 64 * 1024

var imageCapabilityFields = map[string]struct{}{
	"size_mode": {}, "sizes": {}, "aspect_ratios": {}, "resolutions": {},
	"qualities": {}, "output_formats": {}, "default_size": {},
	"default_aspect_ratio": {}, "default_resolution": {}, "default_quality": {},
	"default_output_format": {}, "supports_editing": {}, "supports_moderation": {},
	"supports_output_compression": {}, "max_images": {},
}

type modelCapabilities struct {
	Image *imagecapability.Capability `json:"image,omitempty"`
}

// ValidateModelCapabilities validates the persisted, provider-neutral model
// configuration. An empty value or an object without image keeps the existing
// channel-protocol defaults.
func ValidateModelCapabilities(raw string) error {
	_, err := parseModelImageCapability(raw)
	return err
}

func parseModelImageCapability(raw string) (*imagecapability.Capability, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if len(raw) > maxModelCapabilitiesBytes {
		return nil, errors.New("model capabilities must not exceed 64 KiB")
	}
	var object map[string]any
	if err := common.UnmarshalJsonStr(raw, &object); err != nil {
		return nil, fmt.Errorf("invalid model capabilities: %w", err)
	}
	if object == nil {
		return nil, errors.New("model capabilities must be a JSON object")
	}
	for key := range object {
		if key != "image" {
			return nil, fmt.Errorf("unsupported model capability type %q", key)
		}
	}
	if _, exists := object["image"]; !exists {
		return nil, nil
	}
	imageObject, ok := object["image"].(map[string]any)
	if !ok {
		return nil, errors.New("image capabilities must be a JSON object")
	}
	for key := range imageObject {
		if _, ok := imageCapabilityFields[key]; !ok {
			return nil, fmt.Errorf("unsupported image capability field %q", key)
		}
	}
	var configured modelCapabilities
	if err := common.UnmarshalJsonStr(raw, &configured); err != nil {
		return nil, fmt.Errorf("invalid image capabilities: %w", err)
	}
	if configured.Image == nil {
		return nil, errors.New("image capabilities must be a JSON object")
	}
	if err := validateConfiguredImageCapability(*configured.Image); err != nil {
		return nil, err
	}
	return configured.Image, nil
}

func validateConfiguredImageCapability(capability imagecapability.Capability) error {
	switch capability.SizeMode {
	case imagecapability.SizeModeNone, imagecapability.SizeModeDimensions, imagecapability.SizeModeAspectRatioResolution:
	default:
		return errors.New("image size_mode must be none, dimensions, or aspect_ratio_resolution")
	}
	if capability.MaxImages < 1 || capability.MaxImages > 128 {
		return errors.New("image max_images must be between 1 and 128")
	}
	for name, values := range map[string][]string{
		"sizes": capability.Sizes, "aspect_ratios": capability.AspectRatios,
		"resolutions": capability.Resolutions, "qualities": capability.Qualities,
		"output_formats": capability.OutputFormats,
	} {
		if len(values) > 100 {
			return fmt.Errorf("image %s must not contain more than 100 options", name)
		}
		seen := make(map[string]struct{}, len(values))
		for _, value := range values {
			value = strings.TrimSpace(value)
			if value == "" || len(value) > 64 {
				return fmt.Errorf("image %s options must be non-empty strings of at most 64 characters", name)
			}
			folded := strings.ToLower(value)
			if _, exists := seen[folded]; exists {
				return fmt.Errorf("image %s contains duplicate option %q", name, value)
			}
			seen[folded] = struct{}{}
		}
	}
	if capability.SizeMode == imagecapability.SizeModeNone && (len(capability.Sizes) > 0 || len(capability.AspectRatios) > 0 || len(capability.Resolutions) > 0) {
		return errors.New("image size options must be empty when size_mode is none")
	}
	if capability.SizeMode == imagecapability.SizeModeDimensions && (len(capability.AspectRatios) > 0 || len(capability.Resolutions) > 0) {
		return errors.New("dimensions mode only accepts sizes")
	}
	if capability.SizeMode == imagecapability.SizeModeAspectRatioResolution && len(capability.Sizes) > 0 {
		return errors.New("aspect_ratio_resolution mode does not accept sizes")
	}
	for _, item := range []struct {
		name         string
		defaultValue string
		options      []string
	}{
		{name: "default_size", defaultValue: capability.DefaultSize, options: capability.Sizes},
		{name: "default_aspect_ratio", defaultValue: capability.DefaultAspectRatio, options: capability.AspectRatios},
		{name: "default_resolution", defaultValue: capability.DefaultResolution, options: capability.Resolutions},
		{name: "default_quality", defaultValue: capability.DefaultQuality, options: capability.Qualities},
		{name: "default_output_format", defaultValue: capability.DefaultOutputFormat, options: capability.OutputFormats},
	} {
		if item.defaultValue == "" {
			continue
		}
		found := false
		for _, option := range item.options {
			if strings.EqualFold(option, item.defaultValue) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("image %s must be included in its options", item.name)
		}
	}
	return nil
}

// GetResolvedModelMetadata applies the same exact/prefix/suffix/contains
// precedence used by the public catalog to a concrete set of model names.
func GetResolvedModelMetadata(names []string) (map[string]*Model, error) {
	resolved := make(map[string]*Model)
	if len(names) == 0 {
		return resolved, nil
	}
	var records []Model
	if err := DB.Find(&records).Error; err != nil {
		return nil, err
	}
	return resolveModelMetadata(records, names), nil
}

// ImageCapabilityForModel resolves workbench options without changing public
// API request handling. Missing model configuration preserves protocol defaults.
func ImageCapabilityForModel(metadata *Model, channelType int) (imagecapability.Capability, error) {
	protocol := ImageCapabilityForChannelType(channelType)
	if metadata == nil {
		return protocol, nil
	}
	configured, err := parseModelImageCapability(metadata.Capabilities)
	if err != nil {
		return imagecapability.Capability{}, fmt.Errorf("model %s: %w", metadata.ModelName, err)
	}
	if configured == nil {
		return protocol, nil
	}
	configured.Provider = protocol.Provider
	return imagecapability.ApplyModelConfiguration(*configured, protocol), nil
}
