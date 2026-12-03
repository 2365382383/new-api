package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRenameGroupUpdatesLiveReferencesAndOptions(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/group-rename.db"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec("PRAGMA journal_mode = MEMORY").Error)
	require.NoError(t, db.Exec("PRAGMA synchronous = OFF").Error)
	previousDB := DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	previousRedis, previousMemory := common.RedisEnabled, common.MemoryCacheEnabled
	previousOptions := common.OptionMap
	previousDescriptions, previousPublic := setting.GroupAccessSnapshotJSON()
	DB = db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.RedisEnabled = false
	common.MemoryCacheEnabled = false
	common.OptionMap = map[string]string{}
	initCol()
	t.Cleanup(func() {
		DB = previousDB
		common.SetDatabaseTypes(previousMain, previousLog)
		common.RedisEnabled = previousRedis
		common.MemoryCacheEnabled = previousMemory
		common.OptionMap = previousOptions
		_ = setting.UpdateGroupAccessSnapshot(previousDescriptions, previousPublic)
		initCol()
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

	err = RenameGroup(GroupRenameRequest{OldName: "renamed", NewName: "friend"})
	require.ErrorIs(t, err, ErrGroupRenameExists)
	var unchanged User
	require.NoError(t, db.First(&unchanged, 1).Error)
	require.Equal(t, "renamed", unchanged.Group)

	values := map[string]string{}
	var options []Option
	require.NoError(t, db.Find(&options).Error)
	for _, option := range options {
		values[option.Key] = option.Value
	}
	require.JSONEq(t, `{"renamed":1,"friend":2}`, values["GroupRatio"])
	require.JSONEq(t, `{"renamed":"Old","friend":"Friend"}`, values["UserUsableGroups"])
	require.JSONEq(t, `{"renamed":true,"friend":false}`, values[GroupPublicOptionKey])
	require.JSONEq(t, `{"friend":{"+:renamed":"access"}}`, values["group_ratio_setting.group_special_usable_group"])
}
