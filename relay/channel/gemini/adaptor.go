package gemini

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/imagecapability"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_setting"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

type Adaptor struct {
	convertedImageEdit bool
}

func (a *Adaptor) ConvertGeminiRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeminiChatRequest) (any, error) {
	if err := relayconvert.ApplyGeminiThinkingConfigChecked(request, info); err != nil {
		return nil, err
	}
	if len(request.Contents) > 0 {
		for i, content := range request.Contents {
			if i == 0 {
				if request.Contents[0].Role == "" {
					request.Contents[0].Role = "user"
				}
			}
			for _, part := range content.Parts {
				if part.FileData != nil {
					if part.FileData.MimeType == "" && strings.Contains(part.FileData.FileUri, "www.youtube.com") {
						part.FileData.MimeType = "video/webm"
					}
				}
			}
		}
	}
	return request, nil
}

func (a *Adaptor) ConvertClaudeRequest(c *gin.Context, info *relaycommon.RelayInfo, req *dto.ClaudeRequest) (any, error) {
	result, err := service.ConvertRequest(c, info, types.RelayFormatGemini, req)
	if err != nil {
		return nil, err
	}
	geminiRequest, ok := result.Value.(*dto.GeminiChatRequest)
	if !ok {
		return nil, fmt.Errorf("expected Gemini generateContent request, got %T", result.Value)
	}
	return geminiRequest, nil
}

func (a *Adaptor) ConvertAudioRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.AudioRequest) (io.Reader, error) {
	//TODO implement me
	return nil, errors.New("not implemented")
}

func (a *Adaptor) ConvertImageRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.ImageRequest) (any, error) {
	isEdit := info.RelayMode == constant.RelayModeImagesEdits
	capability := imagecapability.DefaultCapability()
	if imagecapability.IsImagenModel(info.UpstreamModelName) {
		if isEdit {
			return nil, types.NewErrorWithStatusCode(errors.New("Imagen models do not support this image editing endpoint"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		return convertImagenRequest(request, capability)
	}
	converted, err := convertNativeGeminiImageRequest(request, capability)
	if err != nil || !isEdit {
		return converted, err
	}
	if info.IsStream {
		return nil, types.NewErrorWithStatusCode(errors.New("Gemini image editing requires a non-streaming request"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	parts, err := geminiImageEditParts(c.Request.MultipartForm)
	if err != nil {
		return nil, types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	converted.Contents[0].Parts = append(converted.Contents[0].Parts, parts...)
	a.convertedImageEdit = true
	return converted, nil
}

func geminiImageEditParts(form *multipart.Form) ([]dto.GeminiPart, error) {
	if form == nil {
		return nil, errors.New("Gemini image editing requires multipart image uploads")
	}
	if len(form.File["mask"]) > 0 || len(form.Value["mask"]) > 0 {
		return nil, errors.New("This Gemini image editing endpoint does not support masks")
	}
	files := slices.Concat(form.File["image"], form.File["image[]"])
	if len(files) == 0 {
		return nil, errors.New("Gemini image editing requires at least one reference image")
	}
	parts := make([]dto.GeminiPart, 0, len(files))
	for index, file := range files {
		inlineData, err := encodeGeminiImageEditFile(file)
		if err != nil {
			return nil, fmt.Errorf("reference image %d: %w", index+1, err)
		}
		parts = append(parts, dto.GeminiPart{InlineData: inlineData})
	}
	return parts, nil
}

func encodeGeminiImageEditFile(header *multipart.FileHeader) (*dto.GeminiInlineData, error) {
	file, err := header.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader := bufio.NewReader(file)
	// The Playground sends its saved files as application/octet-stream.
	prefix, err := reader.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	mimeType := http.DetectContentType(prefix)
	switch mimeType {
	case "image/png", "image/jpeg", "image/webp":
	default:
		return nil, errors.New("Gemini reference images must be PNG, JPEG, or WebP")
	}
	var encoded strings.Builder
	encoded.Grow(base64.StdEncoding.EncodedLen(int(header.Size)))
	encoder := base64.NewEncoder(base64.StdEncoding, &encoded)
	if _, err := io.Copy(encoder, reader); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	return &dto.GeminiInlineData{MimeType: mimeType, Data: encoded.String()}, nil
}

func convertImagenRequest(request dto.ImageRequest, capability imagecapability.Capability) (dto.GeminiImageRequest, error) {
	aspectRatio, err := requestedAspectRatio(request, capability)
	if err != nil {
		return dto.GeminiImageRequest{}, err
	}
	resolution, err := requestedImageResolution(request, capability, true)
	if err != nil {
		return dto.GeminiImageRequest{}, err
	}

	return dto.GeminiImageRequest{
		Instances: []dto.GeminiImageInstance{{Prompt: request.Prompt}},
		Parameters: dto.GeminiImageParameters{
			SampleCount:      int(lo.FromPtrOr(request.N, uint(1))),
			AspectRatio:      aspectRatio,
			PersonGeneration: "allow_adult",
			ImageSize:        resolution,
		},
	}, nil
}

func convertNativeGeminiImageRequest(request dto.ImageRequest, capability imagecapability.Capability) (*dto.GeminiChatRequest, error) {
	if lo.FromPtrOr(request.N, uint(1)) > 1 {
		return nil, errors.New("Gemini native image generation supports n=1 per request")
	}
	aspectRatio, err := requestedAspectRatio(request, capability)
	if err != nil {
		return nil, err
	}
	resolution, err := requestedImageResolution(request, capability, false)
	if err != nil {
		return nil, err
	}
	imageConfig, err := common.Marshal(map[string]string{
		"aspectRatio": aspectRatio,
		"imageSize":   resolution,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal Gemini image config: %w", err)
	}

	return &dto.GeminiChatRequest{
		Contents: []dto.GeminiChatContent{{
			Role:  "user",
			Parts: []dto.GeminiPart{{Text: request.Prompt}},
		}},
		GenerationConfig: dto.GeminiChatGenerationConfig{
			ResponseModalities: []string{"TEXT", "IMAGE"},
			ImageConfig:        imageConfig,
		},
	}, nil
}

func requestedAspectRatio(request dto.ImageRequest, capability imagecapability.Capability) (string, error) {
	aspectRatio := strings.TrimSpace(request.AspectRatio)
	if aspectRatio == "" {
		size := strings.TrimSpace(request.Size)
		if strings.Contains(size, ":") {
			aspectRatio = size
		} else {
			switch size {
			case "256x256", "512x512", "1024x1024":
				aspectRatio = "1:1"
			case "1536x1024":
				aspectRatio = "3:2"
			case "1024x1536":
				aspectRatio = "2:3"
			case "1024x1792":
				aspectRatio = "9:16"
			case "1792x1024":
				aspectRatio = "16:9"
			}
		}
	}
	if strings.EqualFold(aspectRatio, "auto") {
		aspectRatio = capability.DefaultAspectRatio
	}
	if aspectRatio == "" {
		aspectRatio = capability.DefaultAspectRatio
	}
	return aspectRatio, nil
}

func requestedImageResolution(request dto.ImageRequest, capability imagecapability.Capability, legacyQuality bool) (string, error) {
	resolution := strings.ToUpper(strings.TrimSpace(request.Resolution))
	if resolution == "" && legacyQuality {
		switch strings.ToLower(strings.TrimSpace(request.Quality)) {
		case "hd", "high", "2k":
			resolution = "2K"
		case "standard", "medium", "low", "auto", "1k":
			resolution = "1K"
		}
	}
	if resolution == "" {
		resolution = capability.DefaultResolution
	}
	return resolution, nil
}

// imagenDefaultSampleCount is the number of images Imagen generates when a
// request names none, as Google's GenAI SDK documents it ("currently 4").
const imagenDefaultSampleCount = 4

// OutboundImageCount reads the image count of an image request body:
// Imagen generates parameters.sampleCount images, and its default without
// one.
func (a *Adaptor) OutboundImageCount(body []byte) (*uint, error) {
	var request struct {
		Instances  any `json:"instances"`
		Parameters struct {
			SampleCount *uint `json:"sampleCount"`
		} `json:"parameters"`
	}
	if err := common.Unmarshal(body, &request); err != nil {
		return nil, err
	}
	if request.Parameters.SampleCount == nil && request.Instances != nil {
		return common.GetPointer(uint(imagenDefaultSampleCount)), nil
	}
	return request.Parameters.SampleCount, nil
}

func (a *Adaptor) Init(info *relaycommon.RelayInfo) {
	a.convertedImageEdit = false
}

func (a *Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {

	version := model_setting.GetGeminiVersionSetting(info.UpstreamModelName)

	if strings.HasPrefix(info.UpstreamModelName, "imagen") {
		return fmt.Sprintf("%s/%s/models/%s:predict", info.ChannelBaseUrl, version, info.UpstreamModelName), nil
	}

	if strings.HasPrefix(info.UpstreamModelName, "text-embedding") ||
		strings.HasPrefix(info.UpstreamModelName, "embedding") ||
		strings.HasPrefix(info.UpstreamModelName, "gemini-embedding") {
		action := "embedContent"
		if info.IsGeminiBatchEmbedding {
			action = "batchEmbedContents"
		}
		return fmt.Sprintf("%s/%s/models/%s:%s", info.ChannelBaseUrl, version, info.UpstreamModelName, action), nil
	}

	action := "generateContent"
	if info.IsStream {
		action = "streamGenerateContent?alt=sse"
		if info.RelayMode == constant.RelayModeGemini {
			info.DisablePing = true
		}
	}
	return fmt.Sprintf("%s/%s/models/%s:%s", info.ChannelBaseUrl, version, info.UpstreamModelName, action), nil
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, req *http.Header, info *relaycommon.RelayInfo) error {
	channel.SetupApiRequestHeader(info, c, req)
	if a.convertedImageEdit {
		req.Set("Content-Type", gin.MIMEJSON)
	}
	req.Set("x-goog-api-key", info.ApiKey)
	return nil
}

func (a *Adaptor) ConvertOpenAIRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	result, err := service.ConvertRequest(c, info, types.RelayFormatGemini, request)
	if err != nil {
		return nil, err
	}
	return result.Value, nil
}

func (a *Adaptor) ConvertRerankRequest(c *gin.Context, relayMode int, request dto.RerankRequest) (any, error) {
	return nil, nil
}

func (a *Adaptor) ConvertEmbeddingRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.EmbeddingRequest) (any, error) {
	if request.Input == nil {
		return nil, errors.New("input is required")
	}
	// Gemini embeds text only. The request estimate billed for this channel
	// counts image, video and text parts, so a part must fail the request
	// instead of being dropped and charged without reaching Gemini.
	if items, ok := request.Input.([]any); ok && slices.ContainsFunc(items, func(item any) bool {
		_, isPart := item.(map[string]any)
		return isPart
	}) {
		return nil, types.NewErrorWithStatusCode(
			errors.New("gemini embedding models accept only plain text input; images, videos and other content parts are not supported"),
			types.ErrorCodeInvalidRequest,
			http.StatusBadRequest,
			types.ErrOptionWithSkipRetry(),
		)
	}

	inputs := request.ParseInput()
	if len(inputs) == 0 {
		return nil, errors.New("input is empty")
	}
	// We always build a batch-style payload with `requests`, so ensure we call the
	// batch endpoint upstream to avoid payload/endpoint mismatches.
	info.IsGeminiBatchEmbedding = true
	// process all inputs
	geminiRequests := make([]map[string]any, 0, len(inputs))
	for _, input := range inputs {
		geminiRequest := map[string]any{
			"model": fmt.Sprintf("models/%s", info.UpstreamModelName),
			"content": dto.GeminiChatContent{
				Parts: []dto.GeminiPart{
					{
						Text: input,
					},
				},
			},
		}

		// set specific parameters for different models
		// https://ai.google.dev/api/embeddings?hl=zh-cn#method:-models.embedcontent
		switch info.UpstreamModelName {
		case "text-embedding-004", "gemini-embedding-exp-03-07", "gemini-embedding-001":
			// Only newer models introduced after 2024 support OutputDimensionality
			dimensions := lo.FromPtrOr(request.Dimensions, 0)
			if dimensions > 0 {
				geminiRequest["outputDimensionality"] = dimensions
			}
		}
		geminiRequests = append(geminiRequests, geminiRequest)
	}

	return map[string]any{
		"requests": geminiRequests,
	}, nil
}

func (a *Adaptor) ConvertOpenAIResponsesRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.OpenAIResponsesRequest) (any, error) {
	result, err := service.ConvertRequest(c, info, types.RelayFormatGemini, &request)
	if err != nil {
		return nil, err
	}
	geminiRequest, ok := result.Value.(*dto.GeminiChatRequest)
	if !ok {
		return nil, fmt.Errorf("expected Gemini generateContent request, got %T", result.Value)
	}
	return geminiRequest, nil
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (any, error) {
	return channel.DoApiRequest(a, c, info, requestBody)
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (usage any, err *types.NewAPIError) {
	if info.RelayMode == constant.RelayModeResponses {
		if info.IsStream {
			return GeminiResponsesStreamHandler(c, info, resp)
		}
		return GeminiResponsesHandler(c, info, resp)
	}

	if info.RelayMode == constant.RelayModeGemini {
		if strings.Contains(info.RequestURLPath, ":embedContent") ||
			strings.Contains(info.RequestURLPath, ":batchEmbedContents") {
			return NativeGeminiEmbeddingHandler(c, resp, info)
		}
		if info.IsStream {
			return GeminiTextGenerationStreamHandler(c, info, resp)
		} else {
			return GeminiTextGenerationHandler(c, info, resp)
		}
	}

	if info.RelayMode == constant.RelayModeImagesGenerations || info.RelayMode == constant.RelayModeImagesEdits {
		if imagecapability.IsImagenModel(info.UpstreamModelName) {
			return GeminiImageHandler(c, info, resp)
		}
		return GeminiNativeImageHandler(c, info, resp)
	}

	// check if the model is an embedding model
	if strings.HasPrefix(info.UpstreamModelName, "text-embedding") ||
		strings.HasPrefix(info.UpstreamModelName, "embedding") ||
		strings.HasPrefix(info.UpstreamModelName, "gemini-embedding") {
		return GeminiEmbeddingHandler(c, info, resp)
	}

	if info.IsStream {
		return GeminiChatStreamHandler(c, info, resp)
	} else {
		return GeminiChatHandler(c, info, resp)
	}

}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}
