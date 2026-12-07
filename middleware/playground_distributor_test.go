package middleware

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestApplyPlaygroundGroupOverrideSupportsImageGenerationReusableBody(t *testing.T) {
	gin.SetMode(gin.TestMode)

	body := `{"model":"gpt-image-1","group":"vip","prompt":"a clean product photo","size":"1024x1024","quality":"auto","n":1,"response_format":"url"}`
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/pg/images/generations", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(c, constant.ContextKeyUserGroup, "default")

	usingGroup, err := applyPlaygroundGroupOverride(c, "default")
	if err != nil {
		t.Fatalf("applyPlaygroundGroupOverride returned error: %v", err)
	}
	if usingGroup != "vip" {
		t.Fatalf("usingGroup = %q, want vip", usingGroup)
	}
	if got := common.GetContextKeyString(c, constant.ContextKeyUsingGroup); got != "vip" {
		t.Fatalf("ContextKeyUsingGroup = %q, want vip", got)
	}
	if got := common.GetContextKeyString(c, constant.ContextKeyTokenGroup); got != "vip" {
		t.Fatalf("ContextKeyTokenGroup = %q, want vip", got)
	}

	request, err := helper.GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesGenerations)
	if err != nil {
		t.Fatalf("GetAndValidOpenAIImageRequest after group override returned error: %v", err)
	}
	if request.Model != "gpt-image-1" {
		t.Fatalf("request.Model = %q, want gpt-image-1", request.Model)
	}
	if request.Prompt != "a clean product photo" {
		t.Fatalf("request.Prompt = %q, want original prompt", request.Prompt)
	}
	if request.ResponseFormat != "url" {
		t.Fatalf("request.ResponseFormat = %q, want url", request.ResponseFormat)
	}
	if request.N == nil || *request.N != 1 {
		t.Fatalf("request.N = %v, want 1", request.N)
	}

	var raw dto.PlayGroundRequest
	if err := common.UnmarshalBodyReusable(c, &raw); err != nil {
		t.Fatalf("UnmarshalBodyReusable after image validation returned error: %v", err)
	}
	if raw.Group != "vip" || raw.Model != "gpt-image-1" {
		t.Fatalf("re-read playground request = %+v, want group/model preserved", raw)
	}
}

func TestApplyPlaygroundGroupOverrideSupportsImageEditMultipart(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("model", "gpt-image-1"); err != nil {
		t.Fatalf("WriteField model returned error: %v", err)
	}
	if err := writer.WriteField("group", "vip"); err != nil {
		t.Fatalf("WriteField group returned error: %v", err)
	}
	if err := writer.WriteField("prompt", "make the reference image brighter"); err != nil {
		t.Fatalf("WriteField prompt returned error: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer.Close returned error: %v", err)
	}

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/pg/images/edits", &body)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	common.SetContextKey(c, constant.ContextKeyUserGroup, "default")

	usingGroup, err := applyPlaygroundGroupOverride(c, "default")
	if err != nil {
		t.Fatalf("applyPlaygroundGroupOverride returned error: %v", err)
	}
	if usingGroup != "vip" {
		t.Fatalf("usingGroup = %q, want vip", usingGroup)
	}
	if got := common.GetContextKeyString(c, constant.ContextKeyUsingGroup); got != "vip" {
		t.Fatalf("ContextKeyUsingGroup = %q, want vip", got)
	}

	var raw dto.PlayGroundRequest
	if err := common.UnmarshalBodyReusable(c, &raw); err != nil {
		t.Fatalf("UnmarshalBodyReusable after group override returned error: %v", err)
	}
	if raw.Group != "vip" || raw.Model != "gpt-image-1" {
		t.Fatalf("re-read playground request = %+v, want group/model preserved", raw)
	}
}

func TestGetModelRequestReadsImageEditMultipartModel(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, path := range []string{"/v1/images/edits", "/pg/images/edits"} {
		t.Run(path, func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			if err := writer.WriteField("model", "gemini-3.1-flash-image-1K"); err != nil {
				t.Fatalf("WriteField model returned error: %v", err)
			}
			if err := writer.Close(); err != nil {
				t.Fatalf("writer.Close returned error: %v", err)
			}

			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, path, &body)
			c.Request.Header.Set("Content-Type", writer.FormDataContentType())

			request, shouldSelectChannel, err := getModelRequest(c)
			if err != nil {
				t.Fatalf("getModelRequest returned error: %v", err)
			}
			if !shouldSelectChannel {
				t.Fatal("shouldSelectChannel = false, want true")
			}
			if request.Model != "gemini-3.1-flash-image-1K" {
				t.Fatalf("model = %q, want exact multipart model name", request.Model)
			}
		})
	}
}

func TestApplyPlaygroundGroupOverrideRejectsUnavailableGroup(t *testing.T) {
	gin.SetMode(gin.TestMode)

	body := `{"model":"gpt-image-1","group":"missing","prompt":"a clean product photo"}`
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/pg/images/generations", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	_, err := applyPlaygroundGroupOverride(c, "default")
	if err != errPlaygroundGroupAccessDenied {
		t.Fatalf("applyPlaygroundGroupOverride error = %v, want errPlaygroundGroupAccessDenied", err)
	}
}

func TestDistributePlaygroundImageUsesConfiguredChannel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldMainType, oldLogType := common.MainDatabaseType(), common.LogDatabaseType()
	oldMemoryCache := common.MemoryCacheEnabled
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/routing.db"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	model.InitColumnNamesForTest()
	common.MemoryCacheEnabled = false
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.SetDatabaseTypes(oldMainType, oldLogType)
		model.InitColumnNamesForTest()
		common.MemoryCacheEnabled = oldMemoryCache
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.Model{}, &model.Option{}))

	const modelName = "playground-vendor-image"
	channel := model.Channel{
		Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled,
		Group: "default", Models: modelName, Key: "test-key",
	}
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, channel.AddAbilities(nil))

	engine := gin.New()
	engine.POST("/pg/images/generations", BodyStorageCleanup(), func(c *gin.Context) {
		common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
		common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
		c.Next()
	}, Distribute(), func(c *gin.Context) {
		assert.Equal(t, channel.Id, common.GetContextKeyInt(c, constant.ContextKeyChannelId))
		c.Status(http.StatusNoContent)
	})
	body := strings.NewReader(`{"model":"` + modelName + `","prompt":"a photo"}`)
	request := httptest.NewRequest(http.MethodPost, "/pg/images/generations", body)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	assert.Equal(t, http.StatusNoContent, recorder.Code, recorder.Body.String())
}
