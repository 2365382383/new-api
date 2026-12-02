package imagecapability

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultCapabilityExposesAllWorkbenchPresets(t *testing.T) {
	capability := DefaultCapability()
	assert.Equal(t, SizeModeAspectRatioResolution, capability.SizeMode)
	assert.Equal(t, "1:1", capability.DefaultAspectRatio)
	assert.Equal(t, "1K", capability.DefaultResolution)
	assert.Contains(t, capability.AspectRatios, "16:9")
	assert.Contains(t, capability.AspectRatios, "auto")
	assert.Equal(t, []string{"1K", "2K", "4K"}, capability.Resolutions)
}

func TestGeminiNativeCapabilityUsesProtocolOptions(t *testing.T) {
	capability := GeminiNativeCapability()
	assert.Equal(t, ProviderGemini, capability.Provider)
	assert.NotContains(t, capability.AspectRatios, "auto")
	assert.NotContains(t, capability.Qualities, "low")
	assert.False(t, capability.SupportsEditing)
	assert.Equal(t, 4, capability.MaxImages)
}

func TestXAINativeCapabilityUsesProtocolOptions(t *testing.T) {
	capability := XAINativeCapability()
	assert.Equal(t, ProviderXAI, capability.Provider)
	assert.Equal(t, "auto", capability.DefaultAspectRatio)
	assert.Equal(t, []string{"1K", "2K"}, capability.Resolutions)
	assert.False(t, capability.SupportsEditing)
	assert.Equal(t, 4, capability.MaxImages)
}
func TestApplyModelConfigurationPreservesDeclaredDefaults(t *testing.T) {
	configured := Capability{
		SizeMode:            SizeModeAspectRatioResolution,
		AspectRatios:        []string{"16:9", "18:9"},
		Resolutions:         []string{"2K"},
		Qualities:           []string{"premium"},
		OutputFormats:       []string{"jpeg"},
		DefaultAspectRatio:  "18:9",
		DefaultResolution:   "2K",
		DefaultQuality:      "premium",
		DefaultOutputFormat: "jpeg",
		SupportsEditing:     true,
		MaxImages:           2,
	}
	resolved := ApplyModelConfiguration(configured, DefaultCapability())
	assert.Equal(t, ProviderOpenAI, resolved.Provider)
	assert.Equal(t, "18:9", resolved.DefaultAspectRatio)
	assert.Equal(t, "2K", resolved.DefaultResolution)
	assert.Equal(t, "premium", resolved.DefaultQuality)
	assert.Equal(t, "jpeg", resolved.DefaultOutputFormat)
	assert.Equal(t, 2, resolved.MaxImages)
	assert.Equal(t, []string{"16:9", "18:9"}, resolved.AspectRatios)
	assert.Equal(t, []string{"premium"}, resolved.Qualities)

	gemini := ApplyModelConfiguration(configured, GeminiNativeCapability())
	assert.Equal(t, ProviderGemini, gemini.Provider)
	assert.Empty(t, gemini.Qualities)
	assert.Empty(t, gemini.OutputFormats)
	assert.Equal(t, "18:9", gemini.DefaultAspectRatio)
	assert.Equal(t, []string{"16:9", "18:9"}, gemini.AspectRatios)
	assert.False(t, gemini.SupportsEditing)
}

func TestApplyModelConfigurationAllowsDimensionsOnOpenAIOnly(t *testing.T) {
	configured := Capability{
		SizeMode:    SizeModeDimensions,
		Sizes:       []string{"1024x1024", "1536x1024"},
		DefaultSize: "1536x1024",
		MaxImages:   1,
	}
	openAI := ApplyModelConfiguration(configured, DefaultCapability())
	assert.Equal(t, SizeModeDimensions, openAI.SizeMode)
	assert.Equal(t, []string{"1024x1024", "1536x1024"}, openAI.Sizes)
	gemini := ApplyModelConfiguration(configured, GeminiNativeCapability())
	assert.Equal(t, SizeModeNone, gemini.SizeMode)
	assert.Empty(t, gemini.Sizes)
}

func TestDimensionsForMapsSharedPresetsToOpenAI(t *testing.T) {
	tests := []struct {
		aspectRatio string
		resolution  string
		want        string
	}{
		{aspectRatio: "16:9", resolution: "3K", want: "3072x1728"},
		{aspectRatio: "1:1", resolution: "1K", want: "1024x1024"},
		{aspectRatio: "16:9", resolution: "4K", want: "3840x2160"},
		{aspectRatio: "9:16", resolution: "4K", want: "2160x3840"},
		{aspectRatio: "1:1", resolution: "4K", want: "2880x2880"},
		{aspectRatio: "auto", resolution: "4K", want: "auto"},
	}
	for _, test := range tests {
		t.Run(test.aspectRatio+"-"+test.resolution, func(t *testing.T) {
			got, err := DimensionsFor(test.aspectRatio, test.resolution)
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestDimensionsForRejectsInvalidPreset(t *testing.T) {
	_, err := DimensionsFor("bad", "1K")
	require.Error(t, err)
	_, err = DimensionsFor("1:1", "8K")
	require.Error(t, err)
}
