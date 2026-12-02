package imagecapability

type SizeMode string

const (
	SizeModeNone                  SizeMode = "none"
	SizeModeDimensions            SizeMode = "dimensions"
	SizeModeAspectRatioResolution SizeMode = "aspect_ratio_resolution"
)

const (
	ProviderOpenAI = "openai"
	ProviderXAI    = "xai"
	ProviderGemini = "gemini"
	ProviderImagen = "imagen"
	ProviderOther  = "other"
	ProviderMixed  = "mixed"
)

type Capability struct {
	Provider                  string   `json:"-"`
	SizeMode                  SizeMode `json:"size_mode"`
	Sizes                     []string `json:"sizes"`
	AspectRatios              []string `json:"aspect_ratios"`
	Resolutions               []string `json:"resolutions"`
	Qualities                 []string `json:"qualities"`
	OutputFormats             []string `json:"output_formats"`
	DefaultSize               string   `json:"default_size,omitempty"`
	DefaultAspectRatio        string   `json:"default_aspect_ratio,omitempty"`
	DefaultResolution         string   `json:"default_resolution,omitempty"`
	DefaultQuality            string   `json:"default_quality,omitempty"`
	DefaultOutputFormat       string   `json:"default_output_format,omitempty"`
	SupportsDimensions        bool     `json:"-"`
	SupportsEditing           bool     `json:"supports_editing"`
	SupportsModeration        bool     `json:"supports_moderation"`
	SupportsOutputCompression bool     `json:"supports_output_compression"`
	MaxImages                 int      `json:"max_images"`
}
