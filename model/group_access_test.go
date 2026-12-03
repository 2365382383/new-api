package model

import (
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGroupAccessMigrationAndUpdates(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			dsn := os.Getenv("TEST_" + strings.ToUpper(dialect) + "_DSN")
			if dialect != "sqlite" && dsn == "" {
				t.Skip("database DSN not configured")
			}
			db := openSensitiveWordMatrixDB(t, dialect, dsn)
			withSensitiveWordMatrixDB(t, db, common.DatabaseType(dialect))
			previousOptions := common.OptionMap
			previousDescriptions, previousPublic := setting.GroupAccessSnapshotJSON()
			common.OptionMap = map[string]string{}
			t.Cleanup(func() {
				common.OptionMap = previousOptions
				require.NoError(t, setting.UpdateGroupAccessSnapshot(previousDescriptions, previousPublic))
			})
			require.NoError(t, db.AutoMigrate(&Option{}))
			require.NoError(t, db.Create(&[]Option{
				{Key: "UserUsableGroups", Value: `{"public":"current description","auto":"automatic"}`},
				{Key: "GroupRatio", Value: `{"public":1,"private":1}`},
			}).Error)
			// New code loading legacy data is safe before activation.
			require.NoError(t, setting.UpdateGroupAccessSnapshot(`{"public":"current description","auto":"automatic"}`, nil))
			assert.Equal(t, map[string]string{"public": "current description", "auto": "automatic"}, setting.GetPublicUserUsableGroupsCopy())
			for range 2 {
				require.NoError(t, MigrateGroupAccess())
			}
			var options []Option
			require.NoError(t, db.Find(&options).Error)
			values := map[string]string{}
			for _, item := range options {
				values[item.Key] = item.Value
			}
			assert.JSONEq(t, `{"public":true,"auto":true,"private":false}`, values[GroupPublicOptionKey])
			assert.Equal(t, `{"public":"current description","auto":"automatic"}`, values["UserUsableGroups"])
			assert.Contains(t, values, groupAccessBackupOptionKey)
			assert.NotContains(t, setting.GetPublicUserUsableGroupsCopy(), "private")

			public := false
			require.NoError(t, PatchGroupAccess(GroupAccessPatch{Name: "public", Public: &public}))
			assert.NotContains(t, setting.GetPublicUserUsableGroupsCopy(), "public")
			assert.Equal(t, "current description", setting.GetUserUsableGroupsCopy()["public"])
			description := "private description"
			require.NoError(t, PatchGroupAccess(GroupAccessPatch{Name: "private", Description: &description}))
			assert.NotContains(t, setting.GetPublicUserUsableGroupsCopy(), "private")
			require.NoError(t, LoadOptionsFromDatabase())
			assert.NotContains(t, setting.GetPublicUserUsableGroupsCopy(), "public")
			assert.NotContains(t, setting.GetPublicUserUsableGroupsCopy(), "private")
			assert.Equal(t, description, setting.GetUserUsableGroupsCopy()["private"])
			require.ErrorIs(t, UpdateGroupAccess(GroupAccessUpdate{
				Descriptions: map[string]string{}, Public: map[string]bool{},
				ExpectedDescriptions: map[string]string{}, ExpectedPublic: map[string]bool{},
			}), ErrGroupAccessConflict)
			require.Error(t, UpdateOption("UserUsableGroups", `{}`))

			require.NoError(t, RollbackGroupAccess())
			require.Error(t, db.Where(&Option{Key: GroupPublicOptionKey}).First(&Option{}).Error)
			assert.NotContains(t, common.OptionMap, GroupPublicOptionKey)
			assert.Equal(t, map[string]string{"public": "current description", "auto": "automatic"}, setting.GetPublicUserUsableGroupsCopy())
		})
	}
}
