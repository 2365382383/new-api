package model

import (
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRenameGroupUpdatesLiveReferencesAndOptions(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			dsn := os.Getenv("TEST_" + strings.ToUpper(dialect) + "_DSN")
			if dialect != "sqlite" && dsn == "" {
				t.Skip("database DSN not configured")
			}
			db := openSensitiveWordMatrixDB(t, dialect, dsn)
			withSensitiveWordMatrixDB(t, db, common.DatabaseType(dialect))
			if dialect == "sqlite" {
				require.NoError(t, db.Exec("PRAGMA synchronous = OFF").Error)
			}
			testRenameGroup(t, db)
		})
	}
}

func testRenameGroup(t *testing.T, db *gorm.DB) {
	t.Helper()
	previousRedis, previousMemory := common.RedisEnabled, common.MemoryCacheEnabled
	previousOptions := common.OptionMap
	previousDescriptions, previousPublic := setting.GroupAccessSnapshotJSON()
	common.RedisEnabled = false
	common.MemoryCacheEnabled = false
	common.OptionMap = map[string]string{}
	t.Cleanup(func() {
		common.RedisEnabled = previousRedis
		common.MemoryCacheEnabled = previousMemory
		common.OptionMap = previousOptions
		require.NoError(t, setting.UpdateGroupAccessSnapshot(previousDescriptions, previousPublic))
	})

	require.NoError(t, db.AutoMigrate(
		&Option{}, &User{}, &Token{}, &Ability{}, &Channel{},
		&SubscriptionPlan{}, &UserSubscription{}, &SystemTask{},
	))
	require.NoError(t, db.Create(&[]Option{
		{Key: "GroupRatio", Value: `{"old":1,"friend":2}`},
		{Key: "UserUsableGroups", Value: `{"old":"Old","friend":"Friend"}`},
		{Key: GroupPublicOptionKey, Value: `{"old":true,"friend":false}`},
		{Key: "TopupGroupRatio", Value: `{"old":1.1}`},
		{Key: "GroupGroupRatio", Value: `{"old":{"old":0.8},"friend":{"old":0.9}}`},
		{Key: "group_ratio_setting.group_type_map", Value: `{"old":"vendor"}`},
		{Key: "group_ratio_setting.group_special_usable_group", Value: `{"friend":{"+:old":"access"}}`},
		{Key: "AutoGroups", Value: `["old","friend"]`},
		{Key: "ModelRequestRateLimitGroup", Value: `{"old":[10,5]}`},
		{Key: RegistrationGroupPolicyOptionKey, Value: `{"enabled":true,"default_group":"old","source_overrides":{"password":"old"}}`},
	}).Error)
	require.NoError(t, db.Create(&User{Id: 1, Username: "user", Group: "old"}).Error)
	require.NoError(t, db.Create(&SubscriptionPlan{Id: 1, Title: "plan", UpgradeGroup: "old", ApplicableGroup: "old"}).Error)
	require.NoError(t, db.Create(&UserSubscription{Id: 1, UserId: 1, PlanId: 1, UpgradeGroup: "old", PrevUserGroup: "old", ApplicableGroup: "old"}).Error)
	require.NoError(t, db.Create(&Token{Id: 1, UserId: 1, Key: "sk-group-rename", Group: "old", AutoGroups: `["old","friend"]`}).Error)
	require.NoError(t, db.Create(&Token{Id: 2, UserId: 1, Key: "unrelated-case", Group: "OLD"}).Error)
	require.NoError(t, db.Create(&Token{Id: 3, UserId: 1, Key: "changes-during-rename", Group: "old"}).Error)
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

	require.NoError(t, RenameGroup(GroupRenameRequest{OldName: "old", NewName: "renamed"}))

	var token Token
	require.NoError(t, db.First(&token, 1).Error)
	require.Equal(t, "renamed", token.Group)
	require.JSONEq(t, `["renamed","friend"]`, token.AutoGroups)
	var user User
	require.NoError(t, db.First(&user, 1).Error)
	require.Equal(t, "renamed", user.Group)
	var ability Ability
	require.NoError(t, db.First(&ability).Error)
	require.Equal(t, "renamed", ability.Group)
	var channel Channel
	require.NoError(t, db.First(&channel, 1).Error)
	require.Equal(t, "renamed,friend", channel.Group)
	var plan SubscriptionPlan
	require.NoError(t, db.First(&plan, 1).Error)
	require.Equal(t, "renamed", plan.UpgradeGroup)
	require.Equal(t, "renamed", plan.ApplicableGroup)
	var subscription UserSubscription
	require.NoError(t, db.First(&subscription, 1).Error)
	require.Equal(t, "renamed", subscription.UpgradeGroup)
	require.Equal(t, "renamed", subscription.PrevUserGroup)
	require.Equal(t, "renamed", subscription.ApplicableGroup)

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

	values := map[string]string{}
	var options []Option
	require.NoError(t, db.Find(&options).Error)
	for _, option := range options {
		values[option.Key] = option.Value
	}
	require.JSONEq(t, `{"renamed":1,"friend-new":2}`, values["GroupRatio"])
	require.JSONEq(t, `{"renamed":"Old","friend-new":"Friend"}`, values["UserUsableGroups"])
	require.JSONEq(t, `{"renamed":true,"friend-new":false}`, values[GroupPublicOptionKey])
	require.JSONEq(t, `{"friend-new":{"+:renamed":"access"}}`, values["group_ratio_setting.group_special_usable_group"])
}
