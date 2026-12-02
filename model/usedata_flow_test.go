package model

import (
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func seedFlowQuotaData(t *testing.T, quotaData QuotaData) {
	t.Helper()
	require.NoError(t, DB.Create(&quotaData).Error)
}

func seedFlowLookupData(t *testing.T) {
	t.Helper()
	require.NoError(t, DB.Create(&Channel{Id: 1, Name: "east"}).Error)
	require.NoError(t, DB.Create(&Channel{Id: 2, Name: "west"}).Error)
	require.NoError(t, DB.Create(&Token{Id: 11, UserId: 1, Key: "sk-primary", Name: "primary"}).Error)
	require.NoError(t, DB.Create(&Token{Id: 22, UserId: 2, Key: "sk-backup", Name: "backup"}).Error)
	require.NoError(t, DB.Delete(&Token{Id: 11}).Error)
}

func TestGetFlowQuotaDataUsesQuotaDataRoleSpecificDimensions(t *testing.T) {
	truncateTables(t)
	seedFlowLookupData(t)

	seedFlowQuotaData(t, QuotaData{
		UserID:    1,
		Username:  "alice",
		NodeName:  "node-a",
		TokenID:   11,
		UseGroup:  "vip",
		ModelName: "gpt-a",
		ChannelID: 1,
		CreatedAt: 1000,
		Count:     2,
		Quota:     100,
		TokenUsed: 40,
	})
	seedFlowQuotaData(t, QuotaData{
		UserID:    1,
		Username:  "alice",
		NodeName:  "node-a",
		TokenID:   11,
		UseGroup:  "vip",
		ModelName: "gpt-a",
		ChannelID: 1,
		CreatedAt: 1100,
		Count:     1,
		Quota:     50,
		TokenUsed: 20,
	})
	seedFlowQuotaData(t, QuotaData{
		UserID:    1,
		Username:  "alice",
		NodeName:  "node-a",
		TokenID:   11,
		UseGroup:  "vip",
		ModelName: "gpt-a",
		ChannelID: 2,
		CreatedAt: 1200,
		Count:     1,
		Quota:     25,
		TokenUsed: 10,
	})
	seedFlowQuotaData(t, QuotaData{
		UserID:    2,
		Username:  "bob",
		NodeName:  "node-b",
		TokenID:   22,
		UseGroup:  "default",
		ModelName: "gpt-b",
		ChannelID: 1,
		CreatedAt: 1300,
		Count:     3,
		Quota:     70,
		TokenUsed: 30,
	})
	seedFlowQuotaData(t, QuotaData{
		UserID:    1,
		Username:  "alice",
		ModelName: "legacy",
		CreatedAt: 1400,
		Count:     99,
		Quota:     999,
		TokenUsed: 999,
	})

	rootRows, err := GetFlowQuotaData(900, 2000, "", 0, common.RoleRootUser)
	require.NoError(t, err)
	require.Len(t, rootRows, 3)
	// Token 11 was soft-deleted, so its name is intentionally left empty for the
	// frontend to render a localized "deleted (id)" label instead.
	require.Equal(t, FlowQuotaData{
		UserID:      1,
		Username:    "alice",
		NodeName:    "node-a",
		TokenID:     11,
		TokenName:   "",
		UseGroup:    "vip",
		ChannelID:   1,
		ChannelName: "east",
		ModelName:   "gpt-a",
		TokenUsed:   60,
		Count:       3,
		Quota:       150,
	}, *rootRows[0])
	// A token that still exists resolves to its current name.
	require.Equal(t, 22, rootRows[1].TokenID)
	require.Equal(t, "backup", rootRows[1].TokenName)

	adminRows, err := GetFlowQuotaData(900, 2000, "alice", 0, common.RoleAdminUser)
	require.NoError(t, err)
	require.Len(t, adminRows, 2)
	require.Equal(t, 0, adminRows[0].TokenID)
	require.Empty(t, adminRows[0].TokenName)
	require.Empty(t, adminRows[0].NodeName)
	require.Equal(t, "alice", adminRows[0].Username)
	require.Equal(t, "vip", adminRows[0].UseGroup)
	require.Equal(t, "east", adminRows[0].ChannelName)
	require.EqualValues(t, 150, adminRows[0].Quota)

	selfRows, err := GetFlowQuotaData(900, 2000, "", 1, common.RoleCommonUser)
	require.NoError(t, err)
	require.Len(t, selfRows, 1)
	require.Empty(t, selfRows[0].Username)
	require.Equal(t, 0, selfRows[0].ChannelID)
	require.Empty(t, selfRows[0].ChannelName)
	require.Empty(t, selfRows[0].TokenName)
	require.Equal(t, "vip", selfRows[0].UseGroup)
	require.EqualValues(t, 175, selfRows[0].Quota)
}

func TestRecomputeQuotaDataFromLogsReplacesWindowIdempotently(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.Create(&QuotaData{
		UserID: 9, Username: "outside", ModelName: "old-model", CreatedAt: 20000,
		Count: 1, Quota: 9, TokenUsed: 9,
	}).Error)
	require.NoError(t, DB.Create(&QuotaData{
		UserID: 1, Username: "alice", ModelName: "gpt-a", CreatedAt: 3600,
		UseGroup: "vip", TokenID: 11, ChannelID: 1, NodeName: "node-a",
		Count: 99, Quota: 999, TokenUsed: 999,
	}).Error)

	logs := []Log{
		{
			UserId: 1, Username: "alice", ModelName: "gpt-a", CreatedAt: 3661,
			Type: LogTypeConsume, Quota: 100, PromptTokens: 40, TokenId: 11,
			ChannelId: 1, Group: "vip", NodeName: "node-a",
			Other: `{"cache_tokens":30,"cache_write_tokens":10}`,
		},
		{
			UserId: 1, Username: "alice", ModelName: "gpt-a", CreatedAt: 3700,
			Type: LogTypeConsume, Quota: 50, PromptTokens: 20, TokenId: 11,
			ChannelId: 1, Group: "vip", NodeName: "node-a",
			Other: `{"cache_tokens":5,"cache_write_tokens":2}`,
		},
		{
			UserId: 1, Username: "alice", ModelName: "gpt-a", CreatedAt: 4000,
			Type: LogTypeConsume, Quota: 25, PromptTokens: 10, TokenId: 11,
			ChannelId: 1, Group: "default", NodeName: "node-a",
		},
		{
			UserId: 1, Username: "alice", ModelName: "gpt-a", CreatedAt: 3700,
			Type: LogTypeRefund, Quota: 20, TokenId: 11, ChannelId: 1,
			Group: "vip", NodeName: "node-a",
		},
		{
			UserId: 1, Username: "alice", ModelName: "gpt-a", CreatedAt: 10801,
			Type: LogTypeConsume, Quota: 77, Group: "outside", NodeName: "node-b",
		},
	}
	require.NoError(t, LOG_DB.Create(&logs).Error)

	_, err := RecomputeQuotaDataWindow(3600, 10800)
	require.NoError(t, err)
	_, err = RecomputeQuotaDataWindow(3600, 10800)
	require.NoError(t, err)

	var rows []QuotaData
	require.NoError(t, DB.Order("created_at asc, quota desc").Find(&rows).Error)
	require.Len(t, rows, 3)
	vip := rows[0]
	require.Equal(t, int64(3600), vip.CreatedAt)
	require.Equal(t, "vip", vip.UseGroup)
	require.Equal(t, "node-a", vip.NodeName)
	require.Equal(t, 2, vip.Count)
	require.EqualValues(t, 130, vip.Quota)
	require.Equal(t, 60, vip.TokenUsed)
	require.EqualValues(t, 35, vip.CacheReadTokens)
	require.EqualValues(t, 12, vip.CacheCreationTokens)

	require.Equal(t, "default", rows[1].UseGroup)
	require.Equal(t, 1, rows[1].Count)
	require.EqualValues(t, 25, rows[1].Quota)

	require.Equal(t, int64(20000), rows[2].CreatedAt)
	require.EqualValues(t, 9, rows[2].Quota)
}

func TestRecomputeQuotaDataDatabaseMatrix(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		env    string
		dbType common.DatabaseType
	}{
		{name: "sqlite", dbType: common.DatabaseTypeSQLite},
		{name: "mysql", env: "TEST_MYSQL_DSN", dbType: common.DatabaseTypeMySQL},
		{name: "postgres", env: "TEST_POSTGRES_DSN", dbType: common.DatabaseTypePostgreSQL},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.env != "" && strings.TrimSpace(os.Getenv(testCase.env)) == "" {
				t.Skip(testCase.env + " is not configured")
			}
			var db *gorm.DB
			if testCase.name == "sqlite" {
				db = DB
				require.NoError(t, db.Where("1 = 1").Delete(&Log{}).Error)
				require.NoError(t, db.Where("1 = 1").Delete(&QuotaData{}).Error)
			} else {
				db = openIsolatedUsageLogIndexTestDB(t, testCase.name, os.Getenv(testCase.env))
			}
			require.NoError(t, db.AutoMigrate(&Log{}, &QuotaData{}))

			previousDB, previousLogDB := DB, LOG_DB
			previousMainType, previousLogType := common.MainDatabaseType(), common.LogDatabaseType()
			DB, LOG_DB = db, db
			common.SetDatabaseTypes(testCase.dbType, testCase.dbType)
			initCol()
			t.Cleanup(func() {
				DB, LOG_DB = previousDB, previousLogDB
				common.SetDatabaseTypes(previousMainType, previousLogType)
				initCol()
			})

			require.NoError(t, db.Create(&Log{
				UserId: 1, Username: "alice", ModelName: "gpt-a", CreatedAt: 3661,
				Type: LogTypeConsume, Quota: 125, PromptTokens: 50, TokenId: 11,
				ChannelId: 1, Group: "vip", NodeName: "node-a",
				Other: `{"cache_tokens":35,"cache_write_tokens":12}`,
			}).Error)
			require.NoError(t, db.Create(&QuotaData{
				UserID: 1, Username: "alice", ModelName: "gpt-a", CreatedAt: 3600,
				UseGroup: "vip", TokenID: 11, ChannelID: 1, NodeName: "node-a",
				Count: 99, Quota: 999,
			}).Error)

			_, err := RecomputeQuotaDataWindow(3600, 7200)
			require.NoError(t, err)
			_, err = RecomputeQuotaDataWindow(3600, 7200)
			require.NoError(t, err)

			var rows []QuotaData
			require.NoError(t, db.Find(&rows).Error)
			require.Len(t, rows, 1)
			require.Equal(t, 1, rows[0].Count)
			require.EqualValues(t, 125, rows[0].Quota)
			require.Equal(t, 50, rows[0].TokenUsed)
			require.EqualValues(t, 35, rows[0].CacheReadTokens)
			require.EqualValues(t, 12, rows[0].CacheCreationTokens)
			require.Equal(t, "node-a", rows[0].NodeName)
		})
	}
}
