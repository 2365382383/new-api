package model

import (
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/request_plugin_setting"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRenameGroupUpdatesLiveReferencesAndOptions(t *testing.T) {
	server := useUserCacheMiniRedis(t)
	common.SyncFrequency = 60
	t.Setenv("BILLING_REDIS_FAST_PATH", "true")
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			dsn := os.Getenv("TEST_" + strings.ToUpper(dialect) + "_DSN")
			if dialect != "sqlite" && dsn == "" {
				t.Skip("database DSN not configured")
			}
			server.FlushAll()
			db := openSensitiveWordMatrixDB(t, dialect, dsn)
			withSensitiveWordMatrixDB(t, db, common.DatabaseType(dialect))
			if dialect == "sqlite" {
				require.NoError(t, db.Exec("PRAGMA synchronous = OFF").Error)
			}
			var version string
			query := "SELECT version()"
			if dialect == "sqlite" {
				query = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(query).Scan(&version).Error)
			t.Log(version)
			testRenameGroup(t, db)
		})
	}
}

func testRenameGroup(t *testing.T, db *gorm.DB) {
	t.Helper()
	previousMemory := common.MemoryCacheEnabled
	previousOptions := common.OptionMap
	previousDescriptions, previousPublic := setting.GroupAccessSnapshotJSON()
	setting.ModelRequestRateLimitMutex.Lock()
	previousRateLimits := setting.ModelRequestRateLimitGroup
	setting.ModelRequestRateLimitMutex.Unlock()
	previousRuntime := []optionMapEntry{
		{key: "GroupRatio", value: ratio_setting.GroupRatio2JSONString()},
		{key: "GroupGroupRatio", value: ratio_setting.GroupGroupRatio2JSONString()},
		{key: "TopupGroupRatio", value: common.TopupGroupRatio2JSONString()},
		{key: "AutoGroups", value: setting.AutoGroups2JsonString()},
	}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		switch key {
		case "group_ratio_setting.group_type_map", "group_ratio_setting.group_special_usable_group",
			operation_setting.AmountDiscountEligibleGroupsOptionKey, operation_setting.AmountDiscountOptionKey,
			request_plugin_setting.InstancesOption:
			previousRuntime = append(previousRuntime, optionMapEntry{key: key, value: value})
		}
		return nil
	}))
	common.MemoryCacheEnabled = false
	common.OptionMap = map[string]string{}
	t.Cleanup(func() {
		common.MemoryCacheEnabled = previousMemory
		require.NoError(t, updateOptionMapBatch(previousRuntime))
		setting.ModelRequestRateLimitMutex.Lock()
		setting.ModelRequestRateLimitGroup = previousRateLimits
		setting.ModelRequestRateLimitMutex.Unlock()
		common.OptionMap = previousOptions
		require.NoError(t, setting.UpdateGroupAccessSnapshot(previousDescriptions, previousPublic))
	})

	require.NoError(t, db.AutoMigrate(
		&Option{}, &User{}, &Token{}, &Ability{}, &Channel{},
		&SubscriptionPlan{}, &UserSubscription{}, &SystemTask{},
		&SensitiveWordRule{}, &SensitiveWordRuleWord{}, &SensitiveWordRuleGroup{}, &SensitiveWordPolicy{},
		&PlaygroundImageBatch{},
	))
	require.NoError(t, db.Create(&[]Option{
		{Key: "GroupRatio", Value: `{"old":1,"friend":2}`},
		{Key: "group_ratio_setting.group_ratio", Value: `{"old":1,"friend":2}`},
		{Key: "UserUsableGroups", Value: `{"old":"Old","friend":"Friend"}`},
		{Key: GroupPublicOptionKey, Value: `{"old":true,"friend":false}`},
		{Key: "TopupGroupRatio", Value: `{"old":1.1}`},
		{Key: "GroupGroupRatio", Value: `{"old":{"old":0.8},"friend":{"old":0.9}}`},
		{Key: "group_ratio_setting.group_type_map", Value: `{"old":"vendor"}`},
		{Key: "group_ratio_setting.group_group_ratio", Value: `{"old":{"old":0.8},"friend":{"old":0.9}}`},
		{Key: "group_ratio_setting.group_special_usable_group", Value: `{"friend":{"+:old":"access"},"other":{"old":"direct","-:friend":"hidden"}}`},
		{Key: "AutoGroups", Value: `["old","friend"]`},
		{Key: "ModelRequestRateLimitGroup", Value: `{"old":[10,5]}`},
		{Key: RegistrationGroupPolicyOptionKey, Value: `{"enabled":true,"default_group":"old","source_overrides":{"password":"old"}}`},
		{Key: operation_setting.AmountDiscountEligibleGroupsOptionKey, Value: `[" old ","friend","renamed"]`},
		{Key: request_plugin_setting.InstancesOption, Value: `[{"id":"scoped","groups":["old","renamed","friend"],"config":{"group":"old"}},{"id":"global","global":true}]`},
	}).Error)
	require.NoError(t, db.Create(&User{Id: 1, Username: "user", Group: "old", Quota: 1000}).Error)
	require.NoError(t, db.Create(&SubscriptionPlan{Id: 1, Title: "plan", UpgradeGroup: "old", ApplicableGroup: "old"}).Error)
	require.NoError(t, db.Create(&UserSubscription{Id: 1, UserId: 1, PlanId: 1, UpgradeGroup: "old", PrevUserGroup: "old", ApplicableGroup: "old"}).Error)
	const tokenKey = "sk-group-rename"
	require.NoError(t, db.Create(&Token{Id: 1, UserId: 1, Key: tokenKey, Group: "old", RemainQuota: 500, AutoGroups: `["old","friend"]`}).Error)
	require.NoError(t, db.Create(&Token{Id: 2, UserId: 1, Key: "unrelated-case", Group: "OLD"}).Error)
	require.NoError(t, db.Create(&Token{Id: 3, UserId: 1, Key: "changes-during-rename", Group: "old"}).Error)
	coldToken := Token{Id: 5, UserId: 1, Key: "cold-group-rename", Group: "old", RemainQuota: 500}
	require.NoError(t, db.Create(&coldToken).Error)
	// Reproduce an edit committed after the old implementation's token snapshot.
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("test_group_rename_token_move", func(tx *gorm.DB) {
		if tx.Statement.Table == "options" {
			updateErr := tx.Session(&gorm.Session{NewDB: true}).Model(&Token{}).
				Where("id = ? AND "+commonGroupCol+" = ?", 3, "old").Update("group", "friend").Error
			if updateErr != nil {
				tx.AddError(updateErr)
			}
		}
	}))
	require.NoError(t, db.Create(&Ability{Group: "old", Model: "model", ChannelId: 1, Enabled: true}).Error)
	require.NoError(t, db.Create(&Channel{Id: 1, Key: "key", Group: "old,friend", Models: "model", Status: common.ChannelStatusEnabled}).Error)
	require.NoError(t, db.Create(&Channel{Id: 2, Key: "other", Group: "cold,OLDER", Models: "other", Status: common.ChannelStatusEnabled}).Error)
	policy := defaultSensitiveWordPolicy()
	require.NoError(t, db.Create(&policy).Error)
	require.NoError(t, db.Create(&SensitiveWordRule{ID: 1, Scope: SensitiveWordScopeGroup, Version: 5}).Error)
	require.NoError(t, db.Create(&[]SensitiveWordRuleGroup{{RuleID: 1, GroupName: "old"}, {RuleID: 1, GroupName: "friend"}, {RuleID: 1, GroupName: "renamed"}}).Error)
	require.NoError(t, db.Create(&[]PlaygroundImageBatch{
		{ID: 1, BatchID: "generate", UserID: 1, ClientBatchID: "gen-1", Mode: PlaygroundImageModeGenerate, RequestGroup: "old", RequestPayload: `{"group":"old","prompt":"old","n":1}`},
		{ID: 2, BatchID: "edit", UserID: 1, ClientBatchID: "edit-1", Mode: PlaygroundImageModeEdit, RequestGroup: "old", RequestPayload: `{"fields":{"group":["old"],"prompt":["old"]}}`},
		{ID: 3, BatchID: "other", UserID: 1, ClientBatchID: "other-1", Mode: PlaygroundImageModeGenerate, RequestGroup: "OLD", RequestPayload: `{"group":"OLD"}`},
	}).Error)

	previousBatchEnabled, previousBatchStores := common.BatchUpdateEnabled, batchUpdateStores
	common.BatchUpdateEnabled = true
	batchUpdateStores = make([]map[int]int64, BatchUpdateTypeCount)
	for i := range batchUpdateStores {
		batchUpdateStores[i] = make(map[int]int64)
	}
	t.Cleanup(func() {
		common.BatchUpdateEnabled, batchUpdateStores = previousBatchEnabled, previousBatchStores
	})
	reserved, reserveErr := TryReserveUserQuota(1, 100)
	require.NoError(t, reserveErr)
	require.True(t, reserved)
	reserved, reserveErr = TryReserveTokenQuota(1, tokenKey, 100, false)
	require.NoError(t, reserveErr)
	require.True(t, reserved)
	UpdateUserUsedQuotaAndRequestCount(1, 100)
	UpdateChannelUsedQuota(1, 100)

	// A second writer reaches the database after the rename has read every
	// candidate ID. The row lock must order its validation after the rename.
	renameScanned, proceed, writeStarted := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var paused, watchWrite atomic.Bool
	releaseScan := true
	defer func() {
		if releaseScan {
			close(proceed)
		}
	}()
	require.NoError(t, db.Callback().Query().After("gorm:query").Register("test_group_rename_pause", func(tx *gorm.DB) {
		if tx.Statement.Table == "playground_image_batches" && paused.CompareAndSwap(false, true) {
			watchWrite.Store(true)
			close(renameScanned)
			<-proceed
		}
	}))
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("test_group_rename_write_started", func(tx *gorm.DB) {
		// The second case also lets the test exercise the old implementation.
		if !watchWrite.Load() {
			return
		}
		var writing bool
		switch row := tx.Statement.Dest.(type) {
		case *Option:
			writing = row.Key == groupRenameHistoryOptionKey
		case *Token:
			writing = row.Key == "concurrent-group-binding"
		}
		if writing && watchWrite.CompareAndSwap(true, false) {
			close(writeStarted)
		}
	}))
	renamed, inserted := make(chan error, 1), make(chan error, 1)
	go func() { renamed <- RenameGroup(GroupRenameRequest{OldName: "old", NewName: "renamed", ActorID: 41}) }()
	select {
	case <-renameScanned:
	case err := <-renamed:
		t.Fatalf("rename exited before reading its candidate IDs: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("rename did not read its candidate IDs")
	}
	// A request can still reserve quota while the rename is in progress.
	reserved, reserveErr = TryReserveUserQuota(1, 50)
	require.NoError(t, reserveErr)
	require.True(t, reserved)
	reserved, reserveErr = TryReserveTokenQuota(1, tokenKey, 50, false)
	require.NoError(t, reserveErr)
	require.True(t, reserved)
	UpdateUserUsedQuotaAndRequestCount(1, 50)
	UpdateChannelUsedQuota(1, 50)
	go func() { inserted <- (&Token{UserId: 1, Key: "concurrent-group-binding", Group: "old"}).Insert() }()
	select {
	case <-writeStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("concurrent token write did not reach the database")
	}
	close(proceed)
	releaseScan = false
	require.NoError(t, <-renamed)
	require.ErrorContains(t, <-inserted, "old → renamed")
	require.NoError(t, db.Callback().Query().Remove("test_group_rename_pause"))
	require.NoError(t, db.Callback().Create().Remove("test_group_rename_write_started"))

	staleToken := Token{UserId: 1, Key: "stale-group-binding", Group: "auto", AutoGroups: `["old"]`}
	require.ErrorContains(t, staleToken.Insert(), "old → renamed")
	freshToken := Token{Id: 4, UserId: 1, Key: "fresh-group-binding", Group: "auto", AutoGroups: `["renamed"]`}
	require.NoError(t, freshToken.Insert())
	freshToken.AutoGroups = `["old"]`
	require.ErrorContains(t, freshToken.Update(), "old → renamed")
	require.ErrorContains(t, UpdateOption("AutoGroups", `["old","friend"]`), "old → renamed")
	require.ErrorContains(t, (&Channel{Group: "old", Models: "model"}).Insert(), "old → renamed")
	require.NoError(t, (&Channel{Id: 1, Group: "old,friend", Models: "model", Status: common.ChannelStatusEnabled}).UpdateAbilities(nil))

	var token Token
	require.NoError(t, db.First(&token, 1).Error)
	require.Equal(t, "renamed", token.Group)
	require.JSONEq(t, `["renamed","friend"]`, token.AutoGroups)
	var user User
	require.NoError(t, db.First(&user, 1).Error)
	require.Equal(t, "renamed", user.Group)
	require.EqualValues(t, 1000, user.Quota, "the original database balance is still waiting for the batch update")
	require.EqualValues(t, 500, token.RemainQuota)
	cachedUser, cacheErr := GetUserCache(user.Id)
	require.NoError(t, cacheErr)
	require.Equal(t, "renamed", cachedUser.Group)
	require.EqualValues(t, 850, cachedUser.Quota)
	cachedToken, cacheErr := ValidateUserToken(tokenKey)
	require.NoError(t, cacheErr)
	require.Equal(t, "renamed", cachedToken.Group)
	require.JSONEq(t, `["renamed","friend"]`, cachedToken.AutoGroups)
	require.EqualValues(t, 350, cachedToken.RemainQuota)
	require.EqualValues(t, 150, cachedToken.UsedQuota)

	_, cacheErr = cacheInitToken(coldToken)
	require.NoError(t, cacheErr)
	reloaded, cacheErr := ValidateUserToken(coldToken.Key)
	require.NoError(t, cacheErr)
	require.Equal(t, "renamed", reloaded.Group, "a delayed read must not repopulate the old group")

	for _, phase := range []string{"before batch persistence", "after batch persistence"} {
		reserved, reserveErr = TryReserveUserQuota(user.Id, 900)
		require.NoError(t, reserveErr)
		require.False(t, reserved, phase)
		reserved, reserveErr = TryReserveTokenQuota(token.Id, tokenKey, 400, false)
		require.NoError(t, reserveErr)
		require.False(t, reserved, phase)
		if phase == "before batch persistence" {
			batchUpdate()
		}
	}
	require.NoError(t, db.First(&user, user.Id).Error)
	require.EqualValues(t, 850, user.Quota)
	require.EqualValues(t, 150, user.UsedQuota)
	require.EqualValues(t, 2, user.RequestCount)
	require.NoError(t, db.First(&token, token.Id).Error)
	require.EqualValues(t, 350, token.RemainQuota)
	require.EqualValues(t, 150, token.UsedQuota)
	var abilityGroups []string
	require.NoError(t, db.Model(&Ability{}).Where("channel_id = ?", 1).Pluck(commonGroupCol, &abilityGroups).Error)
	require.ElementsMatch(t, []string{"renamed", "friend"}, abilityGroups)
	var channel Channel
	require.NoError(t, db.First(&channel, 1).Error)
	require.Equal(t, "renamed,friend", channel.Group)
	require.EqualValues(t, 150, channel.UsedQuota)
	var unrelatedChannel Channel
	require.NoError(t, db.First(&unrelatedChannel, 2).Error)
	require.Equal(t, "cold,OLDER", unrelatedChannel.Group)
	var plan SubscriptionPlan
	require.NoError(t, db.First(&plan, 1).Error)
	require.Equal(t, "renamed", plan.UpgradeGroup)
	require.Equal(t, "renamed", plan.ApplicableGroup)
	var subscription UserSubscription
	require.NoError(t, db.First(&subscription, 1).Error)
	require.Equal(t, "renamed", subscription.UpgradeGroup)
	require.Equal(t, "renamed", subscription.PrevUserGroup)
	require.Equal(t, "renamed", subscription.ApplicableGroup)
	var sensitiveGroups []string
	require.NoError(t, db.Model(&SensitiveWordRuleGroup{}).Where("rule_id = ?", 1).Pluck("group_name", &sensitiveGroups).Error)
	require.ElementsMatch(t, []string{"renamed", "friend"}, sensitiveGroups)
	var savedPolicy SensitiveWordPolicy
	require.NoError(t, db.First(&savedPolicy, policy.ID).Error)
	require.Equal(t, policy.Version+1, savedPolicy.Version)
	require.Equal(t, 41, savedPolicy.UpdatedBy)

	var batches []PlaygroundImageBatch
	require.NoError(t, db.Order("id").Find(&batches).Error)
	require.Len(t, batches, 3)
	require.Equal(t, "renamed", batches[0].RequestGroup)
	require.JSONEq(t, `{"group":"renamed","prompt":"old","n":1}`, batches[0].RequestPayload)
	require.Equal(t, "renamed", batches[1].RequestGroup)
	require.JSONEq(t, `{"fields":{"group":["renamed"],"prompt":["old"]}}`, batches[1].RequestPayload)
	require.Equal(t, "OLD", batches[2].RequestGroup)

	err := RenameGroup(GroupRenameRequest{OldName: "renamed", NewName: "friend"})
	require.ErrorIs(t, err, ErrGroupRenameExists)
	var unchanged User
	require.NoError(t, db.First(&unchanged, 1).Error)
	require.Equal(t, "renamed", unchanged.Group)

	var unrelated, moved Token
	require.NoError(t, db.First(&unrelated, 2).Error)
	require.Equal(t, "OLD", unrelated.Group)
	require.NoError(t, db.First(&moved, 3).Error)
	require.Equal(t, "friend", moved.Group)

	require.NoError(t, RenameGroup(GroupRenameRequest{OldName: "friend", NewName: "friend-new"}))
	var afterSecondRename Token
	require.NoError(t, db.First(&afterSecondRename, 1).Error)
	require.Equal(t, "renamed", afterSecondRename.Group)
	require.JSONEq(t, `["renamed","friend-new"]`, afterSecondRename.AutoGroups)
	cachedToken, cacheErr = ValidateUserToken(tokenKey)
	require.NoError(t, cacheErr)
	require.JSONEq(t, `["renamed","friend-new"]`, cachedToken.AutoGroups)
	require.EqualValues(t, 350, cachedToken.RemainQuota)
	afterSecondRename.Status = common.TokenStatusDisabled
	require.NoError(t, afterSecondRename.SelectUpdate())
	_, cacheErr = ValidateUserToken(tokenKey)
	require.ErrorIs(t, cacheErr, ErrTokenInvalid)

	values := map[string]string{}
	var options []Option
	require.NoError(t, db.Find(&options).Error)
	for _, option := range options {
		values[option.Key] = option.Value
	}
	require.JSONEq(t, `{"renamed":1,"friend-new":2}`, values["GroupRatio"])
	require.JSONEq(t, `{"renamed":"Old","friend-new":"Friend"}`, values["UserUsableGroups"])
	require.JSONEq(t, `{"renamed":true,"friend-new":false}`, values[GroupPublicOptionKey])
	require.JSONEq(t, `{"friend-new":{"+:renamed":"access"},"other":{"renamed":"direct","-:friend-new":"hidden"}}`, values["group_ratio_setting.group_special_usable_group"])
	require.JSONEq(t, values["GroupRatio"], values["group_ratio_setting.group_ratio"])
	require.JSONEq(t, values["GroupGroupRatio"], values["group_ratio_setting.group_group_ratio"])
	require.JSONEq(t, `["friend-new","renamed"]`, values[operation_setting.AmountDiscountEligibleGroupsOptionKey])
	require.ElementsMatch(t, []string{"friend-new", "renamed"}, operation_setting.GetAmountDiscountPolicy().EligibleGroups)
	require.JSONEq(t, `[{"id":"scoped","groups":["renamed","friend-new"],"config":{"group":"old"}},{"id":"global","global":true}]`, values[request_plugin_setting.InstancesOption])
	require.Equal(t, []string{"renamed", "friend-new"}, request_plugin_setting.GetInstances()[0].Groups)
	var renamedRule SensitiveWordRule
	require.NoError(t, db.First(&renamedRule, 1).Error)
	require.EqualValues(t, 7, renamedRule.Version)
}
