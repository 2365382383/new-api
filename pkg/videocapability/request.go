package videocapability

import (
	"encoding/base64"
	"fmt"
	"mime"
	"net/url"
	"slices"
	"strings"
)

var parameterAliases = map[string]string{
	"seconds": "duration", "duration_seconds": "duration",
	"aspectRatio": "aspect_ratio", "ratio": "aspect_ratio",
}

var inputFields = map[string]string{
	"input_reference": "input_reference", "image": "input_reference", "image_url": "input_reference",
	"reference_image_urls": "reference_image", "reference_images": "reference_image", "images": "reference_image", "image_urls": "reference_image",
	"first_frame_image_url": "first_frame", "first_frame": "first_frame",
	"last_frame_image_url": "last_frame", "last_frame": "last_frame",
	"reference_video_urls": "reference_video", "reference_audio_urls": "reference_audio",
	"previous_video": "previous_video",
}

type mediaInput struct {
	source    string
	mediaType string
	size      int64
}

// ValidateRequest checks the host-parsed request without rewriting the body
// that the selected adapter will decode and convert.
func (c *Capability) ValidateRequest(body map[string]any) error {
	kind, _ := body["kind"].(string)
	fromForm := kind == "multipart"
	fields, _ := body["value"].(map[string]any)
	files, _ := body["files"].([]map[string]any)
	if fromForm {
		fields = make(map[string]any)
		form, _ := body["fields"].(map[string][]string)
		for key, values := range form {
			if role := inputFields[fieldName(key)]; isCollection(role) {
				fields[key] = values
			} else if len(values) == 1 {
				fields[key] = values[0]
			} else {
				return fmt.Errorf("%s must be provided once", key)
			}
		}
	}
	if fields == nil {
		return fmt.Errorf("a JSON or multipart video request is required")
	}

	parameters := make(map[string]any)
	inputs := make(map[string][]mediaInput)
	var hasPrompt bool
	content, hasContent := fields["content"]
	for field, value := range fields {
		switch field {
		case "model", "content":
			continue
		case "prompt":
			if hasContent {
				return fmt.Errorf("content cannot be combined with a top-level prompt")
			}
			prompt, ok := value.(string)
			if !ok {
				return fmt.Errorf("prompt must be a string")
			}
			hasPrompt = strings.TrimSpace(prompt) != ""
			continue
		}
		if role := inputFields[fieldName(field)]; role != "" {
			if hasContent {
				return fmt.Errorf("content cannot be combined with top-level media")
			}
			if err := addMedia(inputs, role, value); err != nil {
				return fmt.Errorf("%s: %w", field, err)
			}
			continue
		}
		name := field
		if canonical := parameterAliases[field]; canonical != "" {
			name = canonical
		}
		if _, ok := parameterTypes[name]; !ok {
			return fmt.Errorf("unsupported video parameter %s", field)
		}
		normalized, err := parameterValue(name, value, fromForm)
		if err != nil {
			return err
		}
		if previous, ok := parameters[name]; ok && previous != normalized {
			return fmt.Errorf("conflicting values for %s", name)
		}
		parameters[name] = normalized
	}
	for _, file := range files {
		if hasContent {
			return fmt.Errorf("content cannot be combined with uploaded files")
		}
		field, _ := file["field"].(string)
		role := inputFields[fieldName(field)]
		if role == "" {
			return fmt.Errorf("unsupported video file field %s", field)
		}
		mediaType, _, _ := mime.ParseMediaType(fmt.Sprint(file["mimeType"]))
		size, _ := integer(file["size"], false)
		inputs[role] = append(inputs[role], mediaInput{source: "file", mediaType: mediaType, size: size})
	}
	if hasContent {
		var err error
		hasPrompt, err = addContent(inputs, content)
		if err != nil {
			return err
		}
	}
	operation := "generate"
	if len(inputs["previous_video"]) > 0 {
		operation = "extend"
	}
	options, ok := c.Operations[operation]
	if !ok {
		return fmt.Errorf("video operation %s is not supported by this model", operation)
	}
	if options.PromptRequired && !hasPrompt {
		return fmt.Errorf("prompt is required")
	}
	return options.validateRequest(inputs, parameters)
}

func fieldName(name string) string {
	return strings.TrimSuffix(name, "[]")
}

func isCollection(role string) bool {
	return role == "reference_image" || role == "reference_video" || role == "reference_audio"
}

func addMedia(inputs map[string][]mediaInput, role string, value any) error {
	switch v := value.(type) {
	case []string:
		if !isCollection(role) {
			return fmt.Errorf("a single media input is required")
		}
		for _, item := range v {
			if err := addSingleMedia(inputs, role, item); err != nil {
				return err
			}
		}
	case []any:
		if !isCollection(role) {
			return fmt.Errorf("a single media input is required")
		}
		for _, item := range v {
			if err := addSingleMedia(inputs, role, item); err != nil {
				return err
			}
		}
	default:
		if isCollection(role) {
			return fmt.Errorf("a list of media inputs is required")
		}
		return addSingleMedia(inputs, role, value)
	}
	return nil
}

func addSingleMedia(inputs map[string][]mediaInput, role string, value any) error {
	if object, ok := value.(map[string]any); ok {
		value = object["url"]
	}
	address, ok := value.(string)
	if !ok || strings.TrimSpace(address) == "" {
		return fmt.Errorf("a media URL is required")
	}
	address = strings.TrimSpace(address)
	if len(address) >= 5 && strings.EqualFold(address[:5], "data:") {
		header, payload, ok := strings.Cut(address[5:], ",")
		if !ok || !strings.HasSuffix(strings.ToLower(header), ";base64") {
			return fmt.Errorf("media data URL must use base64 encoding")
		}
		mediaType, _, err := mime.ParseMediaType(header[:len(header)-7])
		if err != nil || !strings.HasPrefix(mediaType, inputRoles[role]+"/") {
			return fmt.Errorf("invalid media data URL type")
		}
		size := base64.StdEncoding.DecodedLen(len(payload)) - (len(payload) - len(strings.TrimRight(payload, "=")))
		inputs[role] = append(inputs[role], mediaInput{source: "data_url", mediaType: mediaType, size: int64(size)})
		return nil
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("a public HTTP or HTTPS media URL is required")
	}
	inputs[role] = append(inputs[role], mediaInput{source: "url"})
	return nil
}

func addContent(inputs map[string][]mediaInput, value any) (bool, error) {
	items, ok := value.([]any)
	if !ok || len(items) == 0 {
		return false, fmt.Errorf("content must contain text or media items")
	}
	var hasPrompt bool
	for _, item := range items {
		object, ok := item.(map[string]any)
		if !ok {
			return false, fmt.Errorf("content items must be objects")
		}
		kind, _ := object["type"].(string)
		if kind == "text" {
			text, _ := object["text"].(string)
			hasPrompt = hasPrompt || strings.TrimSpace(text) != ""
			continue
		}
		role, _ := object["role"].(string)
		if inputRoles[role] == "" || inputRoles[role]+"_url" != kind || role == "previous_video" || role == "input_reference" {
			return false, fmt.Errorf("content media requires a supported explicit role")
		}
		if err := addSingleMedia(inputs, role, object[kind]); err != nil {
			return false, err
		}
	}
	return hasPrompt, nil
}

func (o Operation) validateRequest(inputs map[string][]mediaInput, parameters map[string]any) error {
	for role, media := range inputs {
		input, ok := o.Inputs[role]
		if !ok || len(media) > input.MaxItems {
			return fmt.Errorf("unsupported %s input count", role)
		}
		for _, item := range media {
			if len(input.Sources) != 0 && !slices.Contains(input.Sources, item.source) {
				return fmt.Errorf("%s does not accept %s inputs", role, item.source)
			}
			if item.source == "url" {
				continue
			}
			if len(input.MediaTypes) != 0 && !slices.Contains(input.MediaTypes, item.mediaType) {
				return fmt.Errorf("unsupported media type for %s", role)
			}
			if input.MaxBytes > 0 && item.size > input.MaxBytes {
				return fmt.Errorf("%s exceeds the configured size limit", role)
			}
		}
	}
	for role, input := range o.Inputs {
		if len(inputs[role]) < input.MinItems {
			return fmt.Errorf("%s requires at least %d inputs", role, input.MinItems)
		}
	}
	for name, value := range parameters {
		parameter, ok := o.Parameters[name]
		if !ok || !parameter.allows(name, value) {
			return fmt.Errorf("unsupported value for %s", name)
		}
	}
	for name, parameter := range o.Parameters {
		if _, ok := parameters[name]; !ok && parameter.Required {
			return fmt.Errorf("%s is required", name)
		}
	}
	for _, rule := range o.Rules {
		if slices.ContainsFunc(rule.WhenInputs, func(role string) bool { return len(inputs[role]) == 0 }) {
			continue
		}
		matches := true
		for name, choices := range rule.WhenParameters {
			matches = matches && matchesParameter(name, choices, parameters[name])
		}
		if !matches {
			continue
		}
		for _, role := range rule.RequireInputs {
			if len(inputs[role]) == 0 {
				return fmt.Errorf("this video parameter combination requires %s", role)
			}
		}
		for _, role := range rule.ForbidInputs {
			if len(inputs[role]) > 0 {
				return fmt.Errorf("this video parameter combination does not allow %s", role)
			}
		}
		for name, choices := range rule.RequireParameters {
			if !matchesParameter(name, choices, parameters[name]) {
				return fmt.Errorf("this video parameter combination requires a different %s value", name)
			}
		}
	}
	return nil
}
