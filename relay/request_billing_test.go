package relay

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
)

func setupSensitiveBillingTest(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousMainType, previousLogType := common.MainDatabaseType(), common.LogDatabaseType()
	previousCountToken := constant.CountToken
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, database.AutoMigrate(
		&model.User{}, &model.Token{}, &model.Log{}, &model.Option{},
		&model.SensitiveWordRule{}, &model.SensitiveWordRuleWord{}, &model.SensitiveWordRuleGroup{},
		&model.SensitiveWordPolicy{}, &model.SensitiveWordAuditEvent{},
	))
	model.DB, model.LOG_DB = database, database
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	constant.CountToken = false
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SetDatabaseTypes(previousMainType, previousLogType)
		constant.CountToken = previousCountToken
		require.NoError(t, sqlDB.Close())
	})
	return database
}

func TestPrepareRequestBillingBlocksBeforeEstimateAndReservation(t *testing.T) {
	database := setupSensitiveBillingTest(t)
	require.NoError(t, model.MigrateSensitiveWordData())
	policy := model.GetSensitiveWordPolicy()
	policy.Enabled = true
	policy.CheckPrompt = true
	require.NoError(t, model.SaveSensitiveWordPolicy(policy, 1))
	_, err := model.UpsertSensitiveWordRuleWithMode(
		0, "billing boundary", []string{"billing-sensitive-marker"},
		model.SensitiveWordScopeGlobal, nil, 1, model.SensitiveWordModeBlock,
	)
	require.NoError(t, err)
	user := &model.User{
		Username: "billing-boundary-user", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", Quota: 9_000_000,
		UsedQuota: 321, AuthVersion: 1, AffCode: "billing-boundary-aff",
	}
	require.NoError(t, database.Create(user).Error)
	token := &model.Token{
		UserId: user.Id, Key: "billing-boundary-token", Name: "billing boundary token",
		Status: common.TokenStatusEnabled, RemainQuota: 8_000_000,
	}
	require.NoError(t, database.Create(token).Error)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c.Set(common.RequestIdKey, "billing-boundary-request")
	c.Set("username", user.Username)
	c.Set("token_name", token.Name)
	request := &dto.GeneralOpenAIRequest{
		Model:    "unpriced-model-must-not-be-reached",
		Messages: []dto.Message{{Role: "user", Content: "billing-sensitive-marker"}},
	}
	info := &relaycommon.RelayInfo{
		Request: request, UserId: user.Id, TokenId: token.Id,
		UsingGroup: "default", UserGroup: "default", TokenGroup: "default",
		OriginModelName: request.Model, RelayFormat: types.RelayFormatOpenAI,
	}

	apiErr := PrepareRequestBilling(c, info)
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusUnprocessableEntity, apiErr.StatusCode)
	assert.Equal(t, types.ErrorCodeSensitiveWordsDetected, apiErr.GetErrorCode())
	assert.True(t, types.IsSkipRetryError(apiErr))
	assert.Zero(t, info.GetEstimatePromptTokens(), "estimation must not run after a local policy block")
	assert.Nil(t, info.Billing, "reservation must not run after a local policy block")

	var storedUser model.User
	var storedToken model.Token
	require.NoError(t, database.First(&storedUser, user.Id).Error)
	require.NoError(t, database.First(&storedToken, token.Id).Error)
	assert.Equal(t, user.Quota, storedUser.Quota)
	assert.Equal(t, user.UsedQuota, storedUser.UsedQuota)
	assert.Equal(t, token.RemainQuota, storedToken.RemainQuota)
	assert.Equal(t, 1, storedUser.SensitiveWordViolationCount)
}

func TestPrepareRequestBillingReusesPreChannelSensitiveDecision(t *testing.T) {
	database := setupSensitiveBillingTest(t)
	require.NoError(t, model.MigrateSensitiveWordData())
	policy := model.GetSensitiveWordPolicy()
	policy.Enabled = true
	policy.CheckPrompt = true
	require.NoError(t, model.SaveSensitiveWordPolicy(policy, 1))
	_, err := model.UpsertSensitiveWordRuleWithMode(
		0, "pre-channel cache", []string{"pre-channel-sensitive-marker"},
		model.SensitiveWordScopeGlobal, nil, 1, model.SensitiveWordModeBlock,
	)
	require.NoError(t, err)
	user := &model.User{
		Username: "pre-channel-cache-user", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", Quota: 9_000_000,
		AuthVersion: 1, AffCode: "pre-channel-cache-aff",
	}
	require.NoError(t, database.Create(user).Error)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c.Set(common.RequestIdKey, "pre-channel-cache-request")
	c.Set("username", user.Username)
	request := &dto.GeneralOpenAIRequest{
		Model:    "unpriced-model-must-not-be-reached",
		Messages: []dto.Message{{Role: "user", Content: "pre-channel-sensitive-marker"}},
	}
	common.SetContextKey(c, constant.ContextKeyUserId, user.Id)
	common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
	preChannelErr := middleware.CheckSensitiveWordRequestBeforeChannelSelection(c, types.RelayFormatOpenAI, request.Model, request)
	require.NotNil(t, preChannelErr)
	require.Equal(t, types.ErrorCodeSensitiveWordsDetected, preChannelErr.GetErrorCode())
	// A second policy read would fail closed with 503 instead of using the
	// request's original decision.
	require.NoError(t, database.Migrator().DropTable(&model.SensitiveWordPolicy{}))

	info := &relaycommon.RelayInfo{
		Request: request, UserId: user.Id, UsingGroup: "default", UserGroup: "default", TokenGroup: "default",
		OriginModelName: request.Model, RelayFormat: types.RelayFormatOpenAI,
	}
	apiErr := PrepareRequestBilling(c, info)
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusUnprocessableEntity, apiErr.StatusCode)
	assert.Equal(t, types.ErrorCodeSensitiveWordsDetected, apiErr.GetErrorCode())
	assert.Zero(t, info.GetEstimatePromptTokens())

	var auditCount int64
	require.NoError(t, database.Model(&model.SensitiveWordAuditEvent{}).
		Where("request_id = ? AND user_id = ?", c.GetString(common.RequestIdKey), user.Id).Count(&auditCount).Error)
	assert.Equal(t, int64(1), auditCount, "billing must reuse the pre-channel audit decision")
	var storedUser model.User
	require.NoError(t, database.First(&storedUser, user.Id).Error)
	assert.Equal(t, 1, storedUser.SensitiveWordViolationCount)
}

func TestSensitiveWordRequestReusesMetadataUntilIngressReplacesBody(t *testing.T) {
	setupSensitiveBillingTest(t)
	require.NoError(t, model.MigrateSensitiveWordData())
	policy := model.GetSensitiveWordPolicy()
	policy.Enabled = true
	policy.CheckPrompt = true
	require.NoError(t, model.SaveSensitiveWordPolicy(policy, 1))
	gin.SetMode(gin.TestMode)
	const format = types.RelayFormatOpenAI
	for _, patched := range []bool{false, true} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
			strings.NewReader(`{"model":"gpt-test","messages":[{"role":"user","content":"original text"}]}`))
		c.Request.Header.Set("Content-Type", "application/json")
		require.True(t, middleware.CheckSensitiveWordBeforeChannelSelection(c, "gpt-test"))
		check, ok := middleware.GetSensitiveWordRequestCheck(c)
		require.True(t, ok)
		require.True(t, check.Enabled)
		if patched {
			// Ingress closes and replaces the stored request body after a patch.
			common.CleanupBodyStorage(c)
			storage, err := common.CreateBodyStorage([]byte(`{"model":"gpt-test","messages":[{"role":"user","content":"updated text"}]}`))
			require.NoError(t, err)
			c.Set(common.KeyBodyStorage, storage)
		}
		request, err := helper.GetAndValidateRequest(c, format)
		require.NoError(t, err)
		meta, reused := check.TokenCountMeta(request)
		if patched {
			require.False(t, reused)
			require.Contains(t, request.GetTokenCountMeta().CombineText, "updated text")
		} else {
			require.True(t, reused)
			require.Contains(t, meta.CombineText, "original text")
		}
		common.CleanupBodyStorage(c)
	}
}

func TestPrepareRequestBillingFailsClosedWhenObserveAuditCannotPersist(t *testing.T) {
	database := setupSensitiveBillingTest(t)
	require.NoError(t, model.MigrateSensitiveWordData())
	policy := model.GetSensitiveWordPolicy()
	policy.Enabled = true
	policy.CheckPrompt = true
	require.NoError(t, model.SaveSensitiveWordPolicy(policy, 1))
	_, err := model.UpsertSensitiveWordRuleWithMode(
		0, "observe audit boundary", []string{"observe-audit-failure-marker"},
		model.SensitiveWordScopeGlobal, nil, 1, model.SensitiveWordModeObserve,
	)
	require.NoError(t, err)
	user := &model.User{
		Username: "observe-audit-boundary-user", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", Quota: 9_000_000,
		AuthVersion: 1, AffCode: "observe-audit-boundary-aff",
	}
	require.NoError(t, database.Create(user).Error)
	triggerName := fmt.Sprintf("observe_audit_failure_%d", user.Id)
	require.NoError(t, database.Exec(fmt.Sprintf(
		"CREATE TRIGGER %s BEFORE INSERT ON sensitive_word_audit_events BEGIN SELECT RAISE(ABORT, 'forced audit failure'); END",
		triggerName,
	)).Error)
	t.Cleanup(func() { _ = database.Exec("DROP TRIGGER " + triggerName).Error })

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c.Set(common.RequestIdKey, "observe-audit-failure-request")
	c.Set("username", user.Username)
	request := &dto.GeneralOpenAIRequest{
		Model:    "unpriced-model-must-not-be-reached",
		Messages: []dto.Message{{Role: "user", Content: "observe-audit-failure-marker"}},
	}
	info := &relaycommon.RelayInfo{
		Request: request, UserId: user.Id, UsingGroup: "default", UserGroup: "default", TokenGroup: "default",
		OriginModelName: request.Model, RelayFormat: types.RelayFormatOpenAI,
	}

	apiErr := PrepareRequestBilling(c, info)
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
	assert.True(t, types.IsSkipRetryError(apiErr))
	assert.Zero(t, info.GetEstimatePromptTokens())
	assert.Nil(t, info.Billing)
}

// A stream the upstream ends without a single event is refunded only on a
// channel that does not charge such failures, and it is logged even with
// error logs off.
func TestWaiveEmptyStreamFailure(t *testing.T) {
	require.NoError(t, i18n.Init())
	database := setupRelayChannelDB(t)
	require.NoError(t, database.AutoMigrate(&model.Log{}, &model.User{}))
	previousLogDB, previousRedis := model.LOG_DB, common.RedisEnabled
	previousErrorLog, previousTimeout := constant.ErrorLogEnabled, constant.StreamingTimeout
	model.LOG_DB, common.RedisEnabled = database, false
	constant.ErrorLogEnabled, constant.StreamingTimeout = false, 30
	t.Cleanup(func() {
		model.LOG_DB, common.RedisEnabled = previousLogDB, previousRedis
		constant.ErrorLogEnabled, constant.StreamingTimeout = previousErrorLog, previousTimeout
	})

	stream := func(body string, noCharge bool) (*gin.Context, *relaycommon.RelayInfo) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		info := &relaycommon.RelayInfo{IsStream: true, DisablePing: true, ChannelMeta: &relaycommon.ChannelMeta{}}
		info.ChannelSetting.NoChargeEmptyFailure = noCharge
		helper.StreamScannerHandler(c, &http.Response{Body: io.NopCloser(strings.NewReader(body))}, info, func(string, *helper.StreamResult) {})
		return c, info
	}

	t.Run("no-charge channel fails with the upstream message and logs it", func(t *testing.T) {
		c, info := stream(`{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`+"\n", true)

		apiErr := WaiveEmptyStreamFailure(c, info)

		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		assert.Equal(t, types.ErrorCodeEmptyResponse, apiErr.GetErrorCode())
		assert.Contains(t, apiErr.Error(), "Overloaded")
		assert.False(t, types.IsSkipRetryError(apiErr), "nothing reached the client, so another channel may answer")
		service.RecordRelayErrorLog(c, 1, apiErr, info)
		var log model.Log
		require.NoError(t, database.Where("type = ?", model.LogTypeError).Last(&log).Error)
		var other map[string]any
		require.NoError(t, common.UnmarshalJsonStr(log.Other, &other))
		assert.Equal(t, true, other["empty_failure"])
	})

	t.Run("charging channel settles as before with the log marked", func(t *testing.T) {
		c, info := stream("", false)

		assert.Nil(t, WaiveEmptyStreamFailure(c, info))
		other := service.GenerateTextOtherInfo(c, info, 1, 1, 1, 0, 0, 0, 1).Snapshot()
		assert.Equal(t, true, other["empty_failure"])
		assert.Equal(t, "error", other["stream_status"].(map[string]any)["status"])
	})

	t.Run("stream with an event is charged", func(t *testing.T) {
		c, info := stream("data: {\"type\":\"message_start\"}\n", true)

		assert.Nil(t, WaiveEmptyStreamFailure(c, info))
	})

	t.Run("final chunk already sent to the client stops retries", func(t *testing.T) {
		c, info := stream("", true)
		helper.Done(c)

		apiErr := WaiveEmptyStreamFailure(c, info)

		require.NotNil(t, apiErr)
		assert.True(t, types.IsSkipRetryError(apiErr))
	})
}
