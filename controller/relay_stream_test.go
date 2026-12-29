package controller

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/claudesignature"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
	"gorm.io/gorm"
)

func TestRelayKeepAliveDuringImagePreparation(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousEnabled, previousInterval := settings.PingIntervalEnabled, settings.PingIntervalSeconds
	previousCount, previousMedia := constant.CountToken, constant.GetMediaToken
	fetchSettings := system_setting.GetFetchSetting()
	previousFetchSettings := *fetchSettings
	fetchSettings.AllowPrivateIp = true
	fetchSettings.AllowedPorts = []string{"1-65535"}
	settings.PingIntervalEnabled, settings.PingIntervalSeconds = true, 1
	constant.CountToken, constant.GetMediaToken = true, true
	t.Cleanup(func() {
		settings.PingIntervalEnabled, settings.PingIntervalSeconds = previousEnabled, previousInterval
		constant.CountToken, constant.GetMediaToken = previousCount, previousMedia
		*fetchSettings = previousFetchSettings
	})
	service.InitHttpClient()

	imageRequested := make(chan struct{})
	releaseImage := make(chan struct{})
	var releaseOnce sync.Once
	imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(imageRequested)
		<-releaseImage
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer imageServer.Close()
	engine := gin.New()
	engine.POST("/v1/messages", func(c *gin.Context) {
		common.SetContextKey(c, constant.ContextKeyOriginalModel, "claude-sonnet-4-20250514")
		Relay(c, types.RelayFormatClaude)
	})
	gateway := httptest.NewServer(engine)
	defer gateway.Close()
	defer releaseOnce.Do(func() { close(releaseImage) })

	body := `{"model":"claude-sonnet-4-20250514","max_tokens":16,"stream":true,"messages":[{"role":"user","content":[{"type":"image","source":{"type":"url","url":"` + imageServer.URL + `"}}]}]}`
	client := &http.Client{Timeout: 4 * time.Second}
	response, err := client.Post(gateway.URL+"/v1/messages", "application/json", strings.NewReader(body))
	require.NoError(t, err, "the gateway must send keepalive while its image download is blocked")
	defer response.Body.Close()
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, "text/event-stream", response.Header.Get("Content-Type"))
	reader := bufio.NewReader(response.Body)
	for range 2 {
		line, readErr := reader.ReadString('\n')
		require.NoError(t, readErr)
		require.Equal(t, ": PING\n", line)
		line, readErr = reader.ReadString('\n')
		require.NoError(t, readErr)
		require.Equal(t, "\n", line)
	}
	select {
	case <-imageRequested:
	default:
		t.Fatal("the request never reached image preparation")
	}
	releaseOnce.Do(func() { close(releaseImage) })
	remaining, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Contains(t, string(remaining), "event: error\n")
	require.Contains(t, string(remaining), `"type":"error"`)
	require.Contains(t, string(remaining), "data: ")
}

func TestRelayKeepAliveAcrossUpstreamRetries(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousEnabled, previousInterval := settings.PingIntervalEnabled, settings.PingIntervalSeconds
	settings.PingIntervalEnabled, settings.PingIntervalSeconds = true, 1
	t.Cleanup(func() {
		settings.PingIntervalEnabled, settings.PingIntervalSeconds = previousEnabled, previousInterval
	})
	service.InitHttpClient()
	var attempts atomic.Int32
	retryStarted, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		close(retryStarted)
		select {
		case <-release:
			_, _ = io.WriteString(w, "data: ok\n\n")
		case <-r.Context().Done():
		}
	}))
	defer upstream.Close()
	engine := gin.New()
	engine.POST("/v1/messages", func(c *gin.Context) {
		stop := helper.StartStreamKeepAlive(c, 10*time.Millisecond)
		defer stop()
		if !assert.NoError(t, http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(5*time.Second))) {
			return
		}
		info := &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}}
		for range 2 {
			request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, upstream.URL, strings.NewReader("{}"))
			if !assert.NoError(t, err) {
				return
			}
			response, err := channel.DoRequest(c, request, info)
			if !assert.NoError(t, err) {
				return
			}
			if response.StatusCode == http.StatusTooManyRequests {
				response.Body.Close()
				continue
			}
			_, _ = io.Copy(c.Writer, response.Body)
			response.Body.Close()
		}
	})
	gateway := httptest.NewServer(engine)
	defer gateway.Close()
	defer releaseOnce.Do(func() { close(release) })
	client := &http.Client{Timeout: 4 * time.Second}
	response, err := client.Post(gateway.URL+"/v1/messages", "application/json", strings.NewReader("{}"))
	require.NoError(t, err)
	defer response.Body.Close()
	select {
	case <-retryStarted:
	case <-time.After(time.Second):
		t.Fatal("the upstream retry did not start")
	}
	reader := bufio.NewReader(response.Body)
	for range 2 {
		line, readErr := reader.ReadString('\n')
		require.NoError(t, readErr)
		require.Equal(t, ": PING\n", line)
		line, readErr = reader.ReadString('\n')
		require.NoError(t, readErr)
		require.Equal(t, "\n", line)
	}
	releaseOnce.Do(func() { close(release) })
	body, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Contains(t, string(body), "data: ok\n\n")
	require.Equal(t, int32(2), attempts.Load())
}

func TestRelayKeepAlivePreservesValidationErrors(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousEnabled := settings.PingIntervalEnabled
	settings.PingIntervalEnabled = true
	t.Cleanup(func() { settings.PingIntervalEnabled = previousEnabled })
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"claude-sonnet-4-20250514","stream":true}`))
	c.Request.Header.Set("Content-Type", "application/json")
	Relay(c, types.RelayFormatClaude)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Header().Get("Content-Type"), "application/json")
	require.NotContains(t, recorder.Body.String(), ": PING")
}

func TestStreamKeepAlivePreservesFastHTTPFailures(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousEnabled, previousInterval := settings.PingIntervalEnabled, settings.PingIntervalSeconds
	settings.PingIntervalEnabled, settings.PingIntervalSeconds = true, 60
	t.Cleanup(func() {
		settings.PingIntervalEnabled, settings.PingIntervalSeconds = previousEnabled, previousInterval
	})
	service.InitHttpClient()
	for _, status := range []int{http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"error":"request rejected"}`)
			}))
			defer upstream.Close()
			engine := gin.New()
			engine.POST("/v1/messages", func(c *gin.Context) {
				stop := helper.StartStreamKeepAlive(c, time.Minute)
				defer stop()
				request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, upstream.URL, strings.NewReader("{}"))
				if !assert.NoError(t, err) {
					return
				}
				info := &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}}
				response, err := channel.DoRequest(c, request, info)
				if !assert.NoError(t, err) {
					return
				}
				defer response.Body.Close()
				body, err := io.ReadAll(response.Body)
				if assert.NoError(t, err) {
					c.Header("Content-Type", "application/json")
					c.Data(response.StatusCode, "application/json", body)
				}
			})
			gateway := httptest.NewServer(engine)
			defer gateway.Close()
			client := &http.Client{Timeout: 4 * time.Second}
			response, err := client.Post(gateway.URL+"/v1/messages", "application/json", strings.NewReader("{}"))
			require.NoError(t, err)
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, status, response.StatusCode)
			require.Equal(t, "application/json", response.Header.Get("Content-Type"))
			require.JSONEq(t, `{"error":"request rejected"}`, string(body))
		})
	}
}

func TestRelayKeepAliveHonorsStreamSettings(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousEnabled := settings.PingIntervalEnabled
	previousCount, previousMedia, previousNonStreamMedia := constant.CountToken, constant.GetMediaToken, constant.GetMediaTokenNotStream
	constant.CountToken, constant.GetMediaToken, constant.GetMediaTokenNotStream = true, true, true
	t.Cleanup(func() {
		settings.PingIntervalEnabled = previousEnabled
		constant.CountToken, constant.GetMediaToken, constant.GetMediaTokenNotStream = previousCount, previousMedia, previousNonStreamMedia
	})
	for _, test := range []struct {
		name    string
		enabled bool
		stream  bool
	}{
		{name: "ping disabled", enabled: false, stream: true},
		{name: "non-streaming", enabled: true, stream: false},
		{name: "fast streaming failure", enabled: true, stream: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			settings.PingIntervalEnabled = test.enabled
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			body := `{"model":"claude-sonnet-4-20250514","max_tokens":16,"stream":` + strconv.FormatBool(test.stream) + `,"messages":[{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"!"}}]}]}`
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "claude-sonnet-4-20250514")
			Relay(c, types.RelayFormatClaude)
			require.Equal(t, http.StatusInternalServerError, recorder.Code)
			require.Contains(t, recorder.Header().Get("Content-Type"), "application/json")
			require.NotContains(t, recorder.Body.String(), ": PING")
			var response map[string]any
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
			require.Equal(t, "error", response["type"])
		})
	}
}

func TestRelayStreamErrorAfterKeepAlive(t *testing.T) {
	for _, format := range []types.RelayFormat{types.RelayFormatClaude, types.RelayFormatOpenAI} {
		t.Run(string(format), func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/stream", nil)
			helper.SetEventStreamHeaders(c)
			require.NoError(t, helper.PingData(c))
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://provider.example")
			common.SetContextKey(c, constant.ContextKeyUpstreamRequestOrigin, "https://provider.example")
			apiError := types.NewErrorWithStatusCode(errors.New("upstream rejected input at https://provider.example/v1/messages"), types.ErrorCodeBadResponseStatusCode, http.StatusBadRequest)
			helper.StreamErrorData(c, format, apiError)
			require.Equal(t, http.StatusOK, recorder.Code)
			require.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
			require.Contains(t, recorder.Body.String(), "upstream rejected input")
			require.NotContains(t, recorder.Body.String(), "provider.example")
			status, ok := common.GetContextKeyType[*relaycommon.StreamStatus](c, constant.ContextKeyResponseStreamStatus)
			require.True(t, ok)
			require.True(t, status.ResponseFailed(), "stream errors must not consume the successful-request rate limit")
			require.Equal(t, http.StatusBadRequest, status.OutcomeSnapshot().ErrorStatus)
			if format == types.RelayFormatClaude {
				require.Contains(t, recorder.Body.String(), "event: error\n")
			} else {
				require.Contains(t, recorder.Body.String(), "data: [DONE]")
			}
		})
	}
}

func TestGeminiSSEFailureAfterPreliminaryFrameRefundsWallet(t *testing.T) {
	require.NoError(t, i18n.Init())
	user, token := setupResponsesWSRequestTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Ability{}))
	require.NoError(t, model.LOG_DB.AutoMigrate(&model.Log{}))
	require.NoError(t, model.DB.Model(user).Update("setting", `{"billing_preference":"wallet_only"}`).Error)

	previousTimeout, previousLog, previousBatch, previousRetries := constant.StreamingTimeout, constant.ErrorLogEnabled, common.BatchUpdateEnabled, common.RetryTimes
	constant.StreamingTimeout, constant.ErrorLogEnabled, common.BatchUpdateEnabled = 30, true, false
	common.RetryTimes = 1
	quotaSetting := operation_setting.GetQuotaSetting()
	previousTrust, previousMultiplier := quotaSetting.TrustQuotaUSD, quotaSetting.PreConsumeMultiplier
	quotaSetting.TrustQuotaUSD, quotaSetting.PreConsumeMultiplier = 0, 1
	settings := operation_setting.GetGeneralSetting()
	previousPing := settings.PingIntervalEnabled
	settings.PingIntervalEnabled = false
	saved := make(map[string]string)
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		switch key {
		case "billing_setting.billing_mode", "billing_setting.billing_expr", "perf_metrics_setting.enabled":
			saved[key] = value
		}
		return nil
	}))
	t.Cleanup(func() {
		constant.StreamingTimeout, constant.ErrorLogEnabled, common.BatchUpdateEnabled = previousTimeout, previousLog, previousBatch
		common.RetryTimes = previousRetries
		quotaSetting.TrustQuotaUSD, quotaSetting.PreConsumeMultiplier = previousTrust, previousMultiplier
		settings.PingIntervalEnabled = previousPing
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
	})
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": `{"gemini-test":"tiered_expr"}`,
		"billing_setting.billing_expr": `{"gemini-test":"tier(\"request\", fixed(0.0001))"}`,
		"perf_metrics_setting.enabled": "false",
	}))

	var upstreamAttempts atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamAttempts.Add(1)
		var reservedUser model.User
		var reservedToken model.Token
		assert.NoError(t, model.DB.First(&reservedUser, user.Id).Error)
		assert.NoError(t, model.DB.First(&reservedToken, token.Id).Error)
		assert.Less(t, reservedUser.Quota, user.Quota)
		assert.Less(t, reservedToken.RemainQuota, token.RemainQuota)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"candidates\":[]}\n\ndata: {\"error\":{\"code\":502,\"message\":\"Upstream unavailable\",\"status\":\"INTERNAL\"}}\n\n")
	}))
	t.Cleanup(upstream.Close)
	selected := &model.Channel{Name: "gemini-stream-error", Type: constant.ChannelTypeGemini, Key: "upstream-test", Status: common.ChannelStatusEnabled, Models: "gemini-test", Group: user.Group, BaseURL: &upstream.URL}
	require.NoError(t, model.DB.Create(selected).Error)
	require.NoError(t, model.DB.Create(&model.Ability{ChannelId: selected.Id, Model: "gemini-test", Group: user.Group, Enabled: true}).Error)
	refundUpdates := make(chan struct{}, 1)
	require.NoError(t, model.DB.Callback().Update().After("gorm:commit_or_rollback_transaction").Register("gemini-stream-refund", func(tx *gorm.DB) {
		if tx.Error == nil && tx.Statement.Table == "tokens" {
			select {
			case refundUpdates <- struct{}{}:
			default:
			}
		}
	}))
	service.InitHttpClient()
	engine := gin.New()
	engine.POST("/v1beta/models/*path", middleware.TokenAuth(), middleware.Distribute(), func(c *gin.Context) {
		c.Set(common.RequestIdKey, "gemini-stream-error-refund")
		Relay(c, types.RelayFormatGemini)
	})
	request := httptest.NewRequest(http.MethodPost, "/v1beta/models/gemini-test:streamGenerateContent?alt=sse", strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer sk-"+token.Key)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"code":502`)
	assert.Contains(t, recorder.Body.String(), "Upstream unavailable")
	assert.Equal(t, int32(1), upstreamAttempts.Load())

	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for {
		var updated model.Token
		require.NoError(t, model.DB.First(&updated, token.Id).Error)
		if updated.RemainQuota == token.RemainQuota && updated.UsedQuota == token.UsedQuota {
			break
		}
		select {
		case <-refundUpdates:
		case <-deadline.C:
			t.Fatal("upstream failure did not refund token reservation")
		}
	}
	var updatedUser model.User
	require.NoError(t, model.DB.First(&updatedUser, user.Id).Error)
	assert.Equal(t, user.Quota, updatedUser.Quota)
	assert.Equal(t, user.UsedQuota, updatedUser.UsedQuota)
	var requestLogs []model.Log
	require.NoError(t, model.LOG_DB.Where("request_id = ?", "gemini-stream-error-refund").Find(&requestLogs).Error)
	require.Len(t, requestLogs, 1)
	assert.Equal(t, model.LogTypeError, requestLogs[0].Type)
	assert.Zero(t, requestLogs[0].Quota)
	assert.Contains(t, requestLogs[0].Content, "status_code=502, Upstream unavailable")
}

func TestStreamKeepAliveCancellation(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	requestContext, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.Request = httptest.NewRequest(http.MethodPost, "/stream", nil).WithContext(requestContext)
	stop := helper.StartStreamKeepAlive(c, time.Hour)
	cancel()
	stopped := make(chan struct{})
	go func() {
		stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("keepalive did not stop after client cancellation")
	}
	_, err := c.Writer.WriteString("data: done\n\n")
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(recorder.Body.String(), "data: done\n\n"))
}

func TestClaudeSignatureObservesFinalChannelAndDeliveredBlocks(t *testing.T) {
	require.NoError(t, i18n.Init())
	user, token := setupResponsesWSRequestTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Ability{}))
	require.NoError(t, model.LOG_DB.AutoMigrate(&model.Log{}))
	require.NoError(t, model.DB.Model(user).Update("setting", `{"billing_preference":"wallet_only"}`).Error)
	service.InitHttpClient()
	const modelName = "claude-3-5-sonnet-20241022"
	previousRatios := ratio_setting.ModelRatio2JSONString()
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"claude-3-5-sonnet-20241022":1}`))
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(previousRatios)) })
	previousRetries, previousTimeout, previousDrain := common.RetryTimes, constant.StreamingTimeout, constant.ClientGoneDrainTimeout
	common.RetryTimes, constant.StreamingTimeout, constant.ClientGoneDrainTimeout = 1, 10, 10
	t.Cleanup(func() {
		common.RetryTimes, constant.StreamingTimeout, constant.ClientGoneDrainTimeout = previousRetries, previousTimeout, previousDrain
	})

	var uploads atomic.Int32
	batches := make(chan claudesignature.Batch, 16)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch claudesignature.Batch
		if !assert.NoError(t, common.DecodeJson(r.Body, &batch)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		batches <- batch
		if uploads.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer receiver.Close()
	t.Setenv("CLAUDE_SIGNATURE_INGEST_URL", receiver.URL)
	t.Setenv("CLAUDE_SIGNATURE_INGEST_KEY", "test-signature-ingest-key")
	t.Setenv("CLAUDE_SIGNATURE_SPOOL_DIR", t.TempDir())
	require.NoError(t, claudesignature.Start())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		claudesignature.Shutdown(ctx)
	}()

	var firstAttempts atomic.Int32
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		firstAttempts.Add(1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"first upstream unavailable"}}`)
	}))
	defer first.Close()
	disconnected := make(chan struct{})
	const fixtureSignedSeconds = 1766000000
	encodedSignature := func(version uint64, signedModel string, timestamp uint64) string {
		metadata := protowire.AppendString(protowire.AppendTag(nil, 6, protowire.BytesType), signedModel)
		if timestamp > 0 {
			metadata = protowire.AppendVarint(protowire.AppendTag(metadata, 21, protowire.VarintType), timestamp)
		}
		envelope := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), metadata)
		outer := protowire.AppendBytes(protowire.AppendTag(nil, 2, protowire.BytesType), envelope)
		outer = protowire.AppendVarint(protowire.AppendTag(outer, 1, protowire.VarintType), version)
		return base64.StdEncoding.EncodeToString(outer)
	}
	streamValue := encodedSignature(2, modelName, fixtureSignedSeconds)
	streamSplit := len(streamValue) / 2
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Stream    bool `json:"stream"`
			MaxTokens int  `json:"max_tokens"`
		}
		if !assert.NoError(t, common.DecodeJson(r.Body, &input)) {
			return
		}
		if !input.Stream {
			block := `{"type":"text","text":"response"}`
			reportedModel, value := modelName, ""
			switch input.MaxTokens {
			case 18:
				value = encodedSignature(4, modelName, fixtureSignedSeconds)
			case 19:
				reportedModel = "claude-opus-5"
				value = encodedSignature(2, reportedModel, fixtureSignedSeconds)
			case 20:
				value = encodedSignature(2, modelName, 0)
			}
			if value != "" {
				block += fmt.Sprintf(`,{"type":"thinking","signature":%q}`, value)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"id":"msg_fixture","type":"message","model":%q,"role":"assistant","content":[%s],"stop_reason":"end_turn","usage":{"input_tokens":2,"output_tokens":2}}`, reportedModel, block)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, payload := range []string{
			`{"type":"message_start","message":{"id":"msg_fixture","model":"` + modelName + `","usage":{"input_tokens":2}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}`,
			fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":%q}}`, streamValue[:streamSplit]),
			fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":%q}}`, streamValue[streamSplit:]),
			`{"type":"content_block_stop","index":0}`,
		} {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
		}
		w.(http.Flusher).Flush()
		if input.MaxTokens == 17 {
			select {
			case <-disconnected:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = io.WriteString(w, "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":2}}\n\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer second.Close()
	for index, upstream := range []*httptest.Server{first, second} {
		priority := int64(100 - index)
		item := &model.Channel{Name: "signature-fixture", Type: constant.ChannelTypeSub2API, Key: "test-only", Status: common.ChannelStatusEnabled,
			BaseURL: &upstream.URL, Models: modelName, Group: user.Group, Priority: &priority,
			ClaudeSignatureCapture: model.ClaudeSignatureCapture{Recording: true, CheckV2Freshness: true, BindingID: int64(index + 1), Version: 1}}
		require.NoError(t, model.DB.Create(item).Error)
		require.NoError(t, model.DB.Create(&model.Ability{ChannelId: item.Id, Group: user.Group, Model: modelName, Enabled: true, Priority: &priority}).Error)
	}
	engine := gin.New()
	engine.POST("/v1/messages", middleware.RequestId(), middleware.TokenAuth(), middleware.Distribute(), func(c *gin.Context) {
		if c.GetHeader("X-Test-Disconnect") == "1" {
			stop := context.AfterFunc(c.Request.Context(), func() { close(disconnected) })
			defer stop()
		}
		Relay(c, types.RelayFormatClaude)
	})
	gateway := httptest.NewServer(engine)
	defer gateway.Close()
	requestIDs := map[int]string{}
	startedAt := time.Now().UnixMilli()
	for _, sample := range []struct {
		tokens             int
		stream, disconnect bool
	}{{15, true, false}, {16, false, false}, {17, true, true}, {18, false, false}, {19, false, false}, {20, false, false}} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		body := fmt.Sprintf(`{"model":%q,"stream":%t,"max_tokens":%d,"messages":[{"role":"user","content":"hello"}]}`, modelName, sample.stream, sample.tokens)
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, gateway.URL+"/v1/messages", strings.NewReader(body))
		require.NoError(t, err)
		request.Header.Set("Authorization", "Bearer sk-"+token.Key)
		request.Header.Set("Content-Type", "application/json")
		if sample.disconnect {
			request.Header.Set("X-Test-Disconnect", "1")
		}
		response, err := gateway.Client().Do(request)
		require.NoError(t, err)
		requestIDs[sample.tokens] = response.Header.Get(common.RequestIdKey)
		if sample.disconnect {
			reader := bufio.NewReader(response.Body)
			for {
				line, err := reader.ReadString('\n')
				require.NoError(t, err)
				if strings.HasPrefix(line, `data: {"type":"content_block_stop"`) {
					break
				}
			}
		} else {
			data, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, response.StatusCode, string(data))
		}
		cancel()
		_ = response.Body.Close()
	}
	seen := map[string]bool{}
	retried := false
	var signed, unsigned, interrupted int64
	var signedBlocks []claudesignature.Signature
	freshness := map[string]claudesignature.V2Freshness{}
	deadline := time.NewTimer(6 * time.Second)
	defer deadline.Stop()
	for signed+unsigned+interrupted < 6 || len(signedBlocks) < 5 || !retried {
		select {
		case batch := <-batches:
			if seen[batch.ID] {
				retried = true
				continue
			}
			seen[batch.ID] = true
			for _, count := range batch.Counts {
				assert.Equal(t, int64(2), count.ID)
				signed += count.Signed
				unsigned += count.Unsigned
				interrupted += count.Interrupted
			}
			signedBlocks = append(signedBlocks, batch.Signatures...)
			for _, evidence := range batch.V2Freshness {
				require.NotContains(t, freshness, evidence.RequestID)
				freshness[evidence.RequestID] = evidence
			}
		case <-deadline.C:
			t.Fatalf("timed out receiving signature stats: signed=%d unsigned=%d interrupted=%d blocks=%d", signed, unsigned, interrupted, len(signedBlocks))
		}
	}
	assert.Equal(t, int32(6), firstAttempts.Load())
	assert.Equal(t, int64(4), signed)
	assert.Equal(t, int64(1), unsigned)
	assert.Equal(t, int64(1), interrupted)
	require.Len(t, signedBlocks, 5)
	interruptedBlock := false
	for _, block := range signedBlocks {
		assert.Equal(t, int64(2), block.ID)
		if block.RequestID == requestIDs[17] {
			interruptedBlock = true
			assert.Equal(t, streamValue, block.Value)
		}
	}
	assert.True(t, interruptedBlock, "a delivered block is retained when the client disconnects before message_stop")
	require.Len(t, freshness, 3)
	for _, sample := range []struct {
		tokens         int
		signatureModel string
		signedAt       int64
	}{{15, modelName, fixtureSignedSeconds * 1000}, {19, "claude-opus-5", fixtureSignedSeconds * 1000}, {20, modelName, 0}} {
		evidence, exists := freshness[requestIDs[sample.tokens]]
		require.True(t, exists, "expected the V2 result for request %d", sample.tokens)
		assert.Equal(t, int64(2), evidence.ID)
		assert.Equal(t, modelName, evidence.RequestedModel)
		assert.Equal(t, sample.signatureModel, evidence.SignatureModel)
		assert.Equal(t, sample.signedAt, evidence.SignedAtMS)
		assert.GreaterOrEqual(t, evidence.ReceivedAtMS, startedAt)
		assert.LessOrEqual(t, evidence.ReceivedAtMS, time.Now().UnixMilli())
	}
}
