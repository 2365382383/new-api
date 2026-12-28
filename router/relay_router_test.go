package router

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/plugins"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListModelsSupportsOpenAIAndGeminiAuthentication(t *testing.T) {
	setupRelayRouterTestDB(t)

	user := model.User{
		Username: "models-user",
		Status:   common.UserStatusEnabled,
		Group:    "default",
		Quota:    100,
	}
	require.NoError(t, model.DB.Create(&user).Error)
	require.NoError(t, model.DB.Create(&model.Token{
		UserId:         user.Id,
		Key:            "modelstestkey",
		Status:         common.TokenStatusEnabled,
		ExpiredTime:    -1,
		UnlimitedQuota: true,
	}).Error)

	engine := gin.New()
	SetRelayRouter(engine)

	tests := []struct {
		name           string
		path           string
		headerName     string
		expectedObject string
		expectedField  string
	}{
		{
			name:           "OpenAI bearer token",
			path:           "/v1/models",
			headerName:     "Authorization",
			expectedObject: "list",
			expectedField:  "data",
		},
		{
			name:          "Gemini API key header",
			path:          "/v1/models",
			headerName:    "x-goog-api-key",
			expectedField: "models",
		},
		{
			name:          "Gemini API key query",
			path:          "/v1/models?key=modelstestkey",
			expectedField: "models",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			if test.headerName != "" {
				value := "modelstestkey"
				if test.headerName == "Authorization" {
					value = "Bearer " + value
				}
				request.Header.Set(test.headerName, value)
			}

			engine.ServeHTTP(recorder, request)

			require.Equal(t, http.StatusOK, recorder.Code)
			var payload map[string]any
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
			assert.Contains(t, payload, test.expectedField)
			assert.NotContains(t, payload, "error")
			if test.expectedObject != "" {
				assert.Equal(t, test.expectedObject, payload["object"])
			}
		})
	}
}

func TestGeminiRelayHandsLongRunningPredictionToPluginRoute(t *testing.T) {
	setupRelayRouterTestDB(t)
	require.NoError(t, i18n.Init())
	user := model.User{Username: "veo-user", Status: common.UserStatusEnabled, Group: "default", Quota: 100}
	require.NoError(t, model.DB.Create(&user).Error)
	require.NoError(t, model.DB.Create(&model.Token{UserId: user.Id, Key: "veotestkey", Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true}).Error)

	engine := gin.New()
	SetRelayRouter(engine)
	source, err := plugins.Source("google")
	require.NoError(t, err)
	registry := jsplugin.NewRegistry()
	_, err = registry.RegisterFactory(source, jsplugin.Options{Key: "google"})
	require.NoError(t, err)
	// The plugin route authenticates as in production, then names itself.
	handlers := func(generation *jsplugin.RoutingGeneration, group jsplugin.RouteGroup) []gin.HandlerFunc {
		production := productionPluginRouteHandlers(generation, group)
		return []gin.HandlerFunc{production[0], production[1], production[2], func(c *gin.Context) {
			c.String(http.StatusOK, "plugin %s for user %d", group.Bindings[0].Plugin.Meta.Key, c.GetInt("id"))
		}}
	}
	require.NoError(t, registry.SetGenerationPreparer(newPluginGenerationBuilder(engine.Routes(), nil, handlers).prepare))
	require.Empty(t, registry.RoutingErrors())
	previousRegistry := defaultPluginDispatcher.registry
	defaultPluginDispatcher.registry = registry
	t.Cleanup(func() { defaultPluginDispatcher.registry = previousRegistry })
	engine.NoRoute(defaultPluginDispatcher.dispatch)

	for _, testCase := range []struct {
		method   string
		path     string
		toPlugin bool
	}{
		{method: http.MethodPost, path: "/v1beta/models/veo-3.1-generate-preview:predictLongRunning", toPlugin: true},
		{method: http.MethodGet, path: "/v1beta/models/veo-3.1-generate-preview/operations/task_sample", toPlugin: true},
		{method: http.MethodPost, path: "/v1beta/models/gemini-2.5-flash:generateContent"},
	} {
		t.Run(testCase.path, func(t *testing.T) {
			request := httptest.NewRequest(testCase.method, testCase.path, strings.NewReader(`{}`))
			request.Header.Set("x-goog-api-key", "veotestkey")
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)

			if testCase.toPlugin {
				assert.Equal(t, fmt.Sprintf("plugin google for user %d", user.Id), recorder.Body.String())
				return
			}
			// The relay looks for a Gemini channel serving the model; there is none.
			assert.Equal(t, http.StatusNotFound, recorder.Code)
			assert.Contains(t, recorder.Body.String(), `"code":"model_not_found"`)
		})
	}
}

func TestPlaygroundGeminiImageEditRelaysTenReferencesAndReturnsTheFinalImage(t *testing.T) {
	harness := newRelayHarness(t)
	t.Setenv("PLAYGROUND_IMAGE_STORAGE_PATH", t.TempDir())
	multipartTempDir := t.TempDir()
	t.Setenv("TMPDIR", multipartTempDir)
	previousFileLimit := constant.MaxFileDownloadMB
	constant.MaxFileDownloadMB = 1
	t.Cleanup(func() { constant.MaxFileDownloadMB = previousFileLimit })
	require.NoError(t, model.DB.AutoMigrate(&model.Model{}, &model.PlaygroundImageBatch{}, &model.PlaygroundImageTask{}))
	previousGroups := setting.UserUsableGroups2JSONString()
	previousTypes, previousAssignments := ratio_setting.GroupTypeOptions2JSONString()
	previousPrices := ratio_setting.ModelPrice2JSONString()
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousGroups))
		require.NoError(t, ratio_setting.UpdateGroupTypeOptionsByJSONString(previousTypes, previousAssignments))
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(previousPrices))
	})
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default"}`))
	require.NoError(t, ratio_setting.UpdateGroupTypeOptionsByJSONString(`{"image":{"name":"图片"}}`, `{"default":"image"}`))
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"nano-banana-3":0.01}`))

	channel := harness.newChannel(constant.ChannelTypeGemini, "test-gemini-key")
	channel.Models = "nano-banana-3,imagen-alias"
	channel.ModelMapping = common.GetPointer(`{"nano-banana-3":"gemini-nano-banana-3","imagen-alias":"imagen-4.0-generate-001"}`)
	harness.install(t, channel)
	require.NoError(t, model.DB.Create(&model.Model{
		ModelName:    "imagen-alias",
		Capabilities: `{"image":{"size_mode":"aspect_ratio_resolution","aspect_ratios":["1:1"],"resolutions":["1K","2K"],"supports_editing":false,"max_images":4}}`,
	}).Error)
	groups, err := service.GetUserImageModelGroups("default")
	require.NoError(t, err)
	require.Len(t, groups, 1)
	editing := make(map[string]bool)
	for _, option := range groups[0].Models {
		editing[option.Value] = option.Capabilities.SupportsEditing
	}
	assert.Equal(t, map[string]bool{"nano-banana-3": true, "imagen-alias": false}, editing)

	var pngImage bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	require.NoError(t, encoder.Encode(&pngImage, image.NewRGBA(image.Rect(0, 0, 256, 128))))
	encodedImage := base64.StdEncoding.EncodeToString(pngImage.Bytes())
	harness.upstream.respond = func(w http.ResponseWriter, _ int, _ capturedRequest) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[`+
			`{"thought":true,"inlineData":{"mimeType":"image/png","data":"preview"}},`+
			`{"text":"Here is the edit"},`+
			`{"inlineData":{"mimeType":"image/png","data":"`+encodedImage+`"}}]}}],`+
			`"usageMetadata":{"promptTokenCount":50,"candidatesTokenCount":80,"totalTokenCount":130}}`)
	}

	files := make([]formFile, 0, 10)
	for index := range 10 {
		files = append(files, formFile{
			field: "image", filename: fmt.Sprintf("reference-%d.png", index+1),
			contentType: "application/octet-stream", content: pngImage.Bytes(),
		})
	}
	contentType, body := multipartRequest(t, map[string]string{
		"client_batch_id": "gemini-edit", "prompt": "combine the reference images", "model": "nano-banana-3",
		"group": "default", "aspect_ratio": "4:3", "resolution": "2K", "response_format": "b64_json",
	}, files...)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", harness.userID)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/playground/image-batches/edits", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", contentType)
	controller.CreatePlaygroundImageEditBatch(ctx)
	require.Equal(t, http.StatusAccepted, recorder.Code, recorder.Body.String())

	var batch model.PlaygroundImageBatch
	require.NoError(t, model.DB.Where("client_batch_id = ?", "gemini-edit").First(&batch).Error)
	var task model.PlaygroundImageTask
	require.NoError(t, model.DB.Where("batch_record_id = ?", batch.ID).First(&task).Error)
	result, err := controller.ExecutePlaygroundImageRelay(context.Background(), &task, &batch)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, result.StatusCode, string(result.Body))
	tempFiles, err := os.ReadDir(multipartTempDir)
	require.NoError(t, err)
	assert.Empty(t, tempFiles)
	var response dto.ImageResponse
	require.NoError(t, common.Unmarshal(result.Body, &response))
	assert.Equal(t, []dto.ImageData{{B64Json: encodedImage, MimeType: "image/png"}}, response.Data)

	requests := harness.upstream.captured()
	require.Len(t, requests, 1)
	assert.Equal(t, "/v1beta/models/gemini-nano-banana-3:generateContent", requests[0].URL)
	assert.Equal(t, "application/json", requests[0].Header.Get("Content-Type"))
	var request dto.GeminiChatRequest
	require.NoError(t, common.UnmarshalJsonStr(requests[0].Body, &request))
	require.Len(t, request.Contents, 1)
	parts := request.Contents[0].Parts
	require.Len(t, parts, 11)
	assert.Equal(t, "combine the reference images", parts[0].Text)
	for _, part := range parts[1:] {
		assert.Equal(t, &dto.GeminiInlineData{MimeType: "image/png", Data: encodedImage}, part.InlineData)
	}
	assert.JSONEq(t, `{"aspectRatio":"4:3","imageSize":"2K"}`, string(request.GenerationConfig.ImageConfig))
}

func setupRelayRouterTestDB(t *testing.T) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	originalIsMasterNode := common.IsMasterNode
	originalRedisEnabled := common.RedisEnabled
	originalSQLitePath := common.SQLitePath
	originalMainDatabaseType := common.MainDatabaseType()
	originalLogDatabaseType := common.LogDatabaseType()
	originalSQLDSN, hadSQLDSN := os.LookupEnv("SQL_DSN")

	common.IsMasterNode = false
	common.RedisEnabled = false
	common.SQLitePath = fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	require.NoError(t, os.Setenv("SQL_DSN", "local"))
	require.NoError(t, model.InitDB())
	model.LOG_DB = model.DB
	require.NoError(t, model.DB.AutoMigrate(&model.User{}, &model.Token{}, &model.Ability{}))

	t.Cleanup(func() {
		if sqlDB, err := model.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
		common.IsMasterNode = originalIsMasterNode
		common.RedisEnabled = originalRedisEnabled
		common.SQLitePath = originalSQLitePath
		common.SetDatabaseTypes(originalMainDatabaseType, originalLogDatabaseType)
		if hadSQLDSN {
			require.NoError(t, os.Setenv("SQL_DSN", originalSQLDSN))
		} else {
			require.NoError(t, os.Unsetenv("SQL_DSN"))
		}
	})
}
