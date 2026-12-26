package model

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/imagecapability"
	"github.com/QuantumNous/new-api/pkg/videocapability"
)

const maxModelCapabilitiesBytes = 64 * 1024

var ErrModelCapabilitiesConflict = errors.New("model capabilities changed; reload the model before saving")

type ModelCapabilitiesUpdate struct {
	Document *string
	Modules  map[string]common.RawMessage
	Base     *string
}

func parseCapabilityDocument(raw string) (map[string]common.RawMessage, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]common.RawMessage{}, nil
	}
	if len(raw) > maxModelCapabilitiesBytes {
		return nil, errors.New("model capabilities must not exceed 64 KiB")
	}
	var modules map[string]common.RawMessage
	if err := common.UnmarshalJsonStr(raw, &modules); err != nil {
		return nil, fmt.Errorf("invalid model capabilities: %w", err)
	}
	if modules == nil {
		return nil, errors.New("model capabilities must be a JSON object")
	}
	return modules, nil
}

func ValidateModelCapabilities(raw string) error {
	modules, err := parseCapabilityDocument(raw)
	if err != nil {
		return err
	}
	for key, value := range modules {
		if err := validateCapabilityModule(key, value); err != nil {
			return err
		}
	}
	return nil
}

func validateCapabilityModule(key string, raw common.RawMessage) error {
	switch key {
	case "image":
		_, err := parseConfiguredImageCapability(raw)
		return err
	case "video":
		_, err := videocapability.Parse(raw)
		return err
	default:
		return fmt.Errorf("unsupported model capability type %q", key)
	}
}

// merge updates only the modules supplied by the caller. An empty document
// retains the old image reset behavior, while a module patch can remove any
// supported module explicitly. The base is the document the editor opened.
func (change ModelCapabilitiesUpdate) merge(original string) (string, error) {
	if change.Document == nil && change.Modules == nil {
		return original, nil
	}
	if change.Document != nil && change.Modules != nil {
		return "", errors.New("supply either capabilities or capabilities_patch")
	}
	if change.Modules != nil && (change.Base == nil || *change.Base != original) {
		return "", ErrModelCapabilitiesConflict
	}
	modules, err := parseCapabilityDocument(original)
	if err != nil {
		return "", err
	}
	updates := change.Modules
	if change.Document != nil {
		updates, err = parseCapabilityDocument(*change.Document)
		if err != nil {
			return "", err
		}
		if len(updates) == 0 {
			delete(modules, "image")
		}
	}
	for key, value := range updates {
		if change.Document == nil && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			if key != "image" && key != "video" {
				return "", fmt.Errorf("unsupported model capability type %q", key)
			}
			delete(modules, key)
			continue
		}
		if err := validateCapabilityModule(key, value); err != nil {
			return "", err
		}
		modules[key] = value
	}
	if len(modules) == 0 {
		return "", nil
	}
	raw, err := common.Marshal(modules)
	if err != nil {
		return "", err
	}
	if len(raw) > maxModelCapabilitiesBytes {
		return "", errors.New("model capabilities must not exceed 64 KiB")
	}
	return string(raw), nil
}

func (metadata *Model) capabilityModule(key string) (common.RawMessage, error) {
	if metadata == nil {
		return nil, nil
	}
	modules, err := parseCapabilityDocument(metadata.Capabilities)
	if err != nil {
		return nil, err
	}
	return modules[key], nil
}

func (metadata *Model) ConfiguredImageCapability() (*imagecapability.Capability, error) {
	raw, err := metadata.capabilityModule("image")
	if err != nil || raw == nil {
		return nil, err
	}
	return parseConfiguredImageCapability(raw)
}

func (metadata *Model) ConfiguredVideoCapability() (*videocapability.Capability, error) {
	raw, err := metadata.capabilityModule("video")
	if err != nil || raw == nil {
		return nil, err
	}
	return videocapability.Parse(raw)
}
