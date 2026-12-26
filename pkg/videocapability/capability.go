package videocapability

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
)

type Capability struct {
	Operations map[string]Operation `json:"operations"`
}

type Operation struct {
	PromptRequired bool                 `json:"prompt_required,omitempty"`
	Inputs         map[string]Input     `json:"inputs,omitempty"`
	Parameters     map[string]Parameter `json:"parameters,omitempty"`
	OutputFormats  []string             `json:"output_formats,omitempty"`
	Rules          []Rule               `json:"rules,omitempty"`
}

type Input struct {
	MinItems   int      `json:"min_items,omitempty"`
	MaxItems   int      `json:"max_items"`
	Sources    []string `json:"sources,omitempty"`
	MediaTypes []string `json:"media_types,omitempty"`
	MaxBytes   int64    `json:"max_bytes,omitempty"`
}

type Parameter struct {
	Required bool                `json:"required,omitempty"`
	Values   []common.RawMessage `json:"values,omitempty"`
	Range    *IntegerRange       `json:"range,omitempty"`
}

type IntegerRange struct {
	Min  *int64 `json:"min"`
	Max  *int64 `json:"max"`
	Step int64  `json:"step,omitempty"`
}

// A rule applies when all its selected parameters and input roles match.
type Rule struct {
	WhenParameters    map[string][]common.RawMessage `json:"when_parameters,omitempty"`
	WhenInputs        []string                       `json:"when_inputs,omitempty"`
	RequireInputs     []string                       `json:"require_inputs,omitempty"`
	ForbidInputs      []string                       `json:"forbid_inputs,omitempty"`
	RequireParameters map[string][]common.RawMessage `json:"require_parameters,omitempty"`
}

var inputRoles = map[string]string{
	"input_reference": "image", "reference_image": "image",
	"first_frame": "image", "last_frame": "image",
	"reference_video": "video", "previous_video": "video",
	"reference_audio": "audio",
}

var parameterTypes = map[string]string{
	"duration": "integer", "seed": "integer",
	"resolution": "string", "aspect_ratio": "string", "output_format": "string",
	"generate_audio": "boolean", "watermark": "boolean", "mute_voice": "boolean",
	"prompt_extend": "boolean", "return_last_frame": "boolean",
}

func Parse(raw common.RawMessage) (*Capability, error) {
	var configured *Capability
	if err := common.UnmarshalStrictJson(raw, &configured); err != nil {
		return nil, err
	}
	if configured == nil || len(configured.Operations) == 0 {
		return nil, fmt.Errorf("video operations must be a non-empty object")
	}
	for name, operation := range configured.Operations {
		if name != "generate" && name != "extend" {
			return nil, fmt.Errorf("unknown video operation %q", name)
		}
		if err := operation.validate(); err != nil {
			return nil, fmt.Errorf("video operation %s: %w", name, err)
		}
	}
	return configured, nil
}

func (o Operation) validate() error {
	for role, input := range o.Inputs {
		prefix, ok := inputRoles[role]
		if !ok {
			return fmt.Errorf("unknown input role %q", role)
		}
		limit := 128
		switch role {
		case "input_reference", "first_frame", "last_frame", "previous_video":
			limit = 1
		}
		if input.MaxItems < 1 || input.MaxItems > limit || input.MinItems < 0 || input.MinItems > input.MaxItems || input.MaxBytes < 0 {
			return fmt.Errorf("invalid limits for input %s", role)
		}
		for _, source := range input.Sources {
			if source != "url" && source != "file" && source != "data_url" {
				return fmt.Errorf("invalid source for input %s", role)
			}
		}
		for _, mediaType := range input.MediaTypes {
			if rest, ok := strings.CutPrefix(mediaType, prefix+"/"); !ok || rest == "" || strings.ContainsAny(rest, "; \t") {
				return fmt.Errorf("invalid media type for input %s", role)
			}
		}
	}
	for name, parameter := range o.Parameters {
		if err := parameter.validate(name); err != nil {
			return err
		}
	}
	for _, format := range o.OutputFormats {
		if _, err := parameterValue("output_format", format, false); err != nil {
			return err
		}
	}
	for _, rule := range o.Rules {
		if len(rule.WhenInputs)+len(rule.WhenParameters) == 0 || len(rule.RequireInputs)+len(rule.ForbidInputs)+len(rule.RequireParameters) == 0 {
			return fmt.Errorf("each rule must have a condition and a restriction")
		}
		for _, inputs := range [][]string{rule.WhenInputs, rule.RequireInputs, rule.ForbidInputs} {
			for _, role := range inputs {
				if _, ok := o.Inputs[role]; !ok {
					return fmt.Errorf("rule refers to undeclared input %s", role)
				}
			}
		}
		for _, values := range []map[string][]common.RawMessage{rule.WhenParameters, rule.RequireParameters} {
			for name, choices := range values {
				if parameter, ok := o.Parameters[name]; !ok || len(choices) == 0 || slices.ContainsFunc(choices, func(choice common.RawMessage) bool {
					value, err := rawParameterValue(name, choice)
					return err != nil || !parameter.allows(name, value)
				}) {
					return fmt.Errorf("invalid rule options for parameter %s", name)
				}
			}
		}
	}
	return nil
}

func (p Parameter) validate(name string) error {
	if _, ok := parameterTypes[name]; !ok {
		return fmt.Errorf("unknown video parameter %q", name)
	}
	if p.Range != nil {
		if parameterTypes[name] != "integer" || len(p.Values) != 0 || p.Range.Min == nil || p.Range.Max == nil ||
			*p.Range.Min > *p.Range.Max || p.Range.Step < 0 || (name == "duration" && *p.Range.Min < 1) {
			return fmt.Errorf("invalid range for parameter %s", name)
		}
		for _, bound := range []int64{*p.Range.Min, *p.Range.Max} {
			if _, err := parameterValue(name, bound, false); err != nil {
				return err
			}
		}
		return nil
	}
	if len(p.Values) == 0 || len(p.Values) > 100 {
		return fmt.Errorf("parameter %s must declare up to 100 values or an integer range", name)
	}
	seen := map[any]bool{}
	for _, raw := range p.Values {
		value, err := rawParameterValue(name, raw)
		if err != nil {
			return err
		}
		if seen[value] {
			return fmt.Errorf("duplicate option for parameter %s", name)
		}
		seen[value] = true
	}
	return nil
}

func (p Parameter) allows(name string, value any) bool {
	if p.Range != nil {
		n, ok := value.(int64)
		return ok && n >= *p.Range.Min && n <= *p.Range.Max && (n-*p.Range.Min)%max(1, p.Range.Step) == 0
	}
	return matchesParameter(name, p.Values, value)
}

func matchesParameter(name string, choices []common.RawMessage, value any) bool {
	return slices.ContainsFunc(choices, func(choice common.RawMessage) bool {
		allowed, err := rawParameterValue(name, choice)
		return err == nil && allowed == value
	})
}

func rawParameterValue(name string, raw common.RawMessage) (any, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, fmt.Errorf("%s must have a value", name)
	}
	var value any
	if err := common.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return parameterValue(name, value, false)
}

func parameterValue(name string, value any, fromForm bool) (any, error) {
	switch parameterTypes[name] {
	case "string":
		if v, ok := value.(string); ok && strings.TrimSpace(v) == v && v != "" && len(v) <= 64 {
			return strings.ToLower(v), nil
		}
	case "boolean":
		if v, ok := value.(bool); ok {
			return v, nil
		}
		if fromForm {
			if value == "true" || value == "false" {
				return value == "true", nil
			}
		}
	case "integer":
		const maxSafeInteger = 1<<53 - 1
		n, ok := integer(value, fromForm)
		if ok && n >= -maxSafeInteger && n <= maxSafeInteger {
			if name != "duration" || n == -1 || (n >= 1 && n <= constant.MaxTaskDurationSeconds) {
				return n, nil
			}
		}
	}
	return nil, fmt.Errorf("invalid value for %s", name)
}

func integer(value any, fromForm bool) (int64, bool) {
	switch v := value.(type) {
	case int:
		return int64(v), true
	case int64:
		return v, true
	case float64:
		if math.Trunc(v) == v && v >= -(1<<53) && v <= 1<<53 {
			return int64(v), true
		}
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	case string:
		if fromForm {
			n, err := strconv.ParseInt(v, 10, 64)
			return n, err == nil
		}
	}
	return 0, false
}
