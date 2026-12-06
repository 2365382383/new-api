package service

import (
	"context"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Matrix tests delete their fixtures, so require an explicitly named local test database.
func requireLocalBillingTestDatabase(t *testing.T, kind, dsn string) {
	t.Helper()
	var host, name string
	if kind == "mysql" {
		config, err := mysqldriver.ParseDSN(dsn)
		require.NoError(t, err)
		require.Equal(t, "tcp", config.Net)
		host, _, err = net.SplitHostPort(config.Addr)
		require.NoError(t, err)
		name = config.DBName
	} else {
		parsed, err := url.Parse(dsn)
		require.NoError(t, err)
		require.Contains(t, []string{"postgres", "postgresql"}, parsed.Scheme)
		host = parsed.Hostname()
		name = strings.TrimPrefix(parsed.Path, "/")
	}
	ip := net.ParseIP(host)
	require.True(t, host == "localhost" || ip != nil && ip.IsLoopback(), "test database must be local")
	require.True(t, strings.HasPrefix(name, "billing_test"), "database name must start with billing_test")
}

func TestLocalBillingTestDatabaseDSNs(t *testing.T) {
	requireLocalBillingTestDatabase(t, "mysql", "root:local-test@tcp(127.0.0.1:32787)/billing_test?parseTime=True")
	requireLocalBillingTestDatabase(t, "postgres", "postgres://postgres:local-test@127.0.0.1:32786/billing_test?sslmode=disable")
}

func TestMixedTaskBillingDatabaseMatrix(t *testing.T) {
	for _, database := range []struct {
		name string
		kind common.DatabaseType
		dsn  string
	}{
		{name: "sqlite", kind: common.DatabaseTypeSQLite},
		{name: "mysql", kind: common.DatabaseTypeMySQL, dsn: os.Getenv("TEST_MYSQL_DSN")},
		{name: "postgres", kind: common.DatabaseTypePostgreSQL, dsn: os.Getenv("TEST_POSTGRES_DSN")},
	} {
		t.Run(database.name, func(t *testing.T) {
			if database.name != "sqlite" && database.dsn == "" {
				t.Skip("test database DSN not configured")
			}
			previousDB, previousLogDB := model.DB, model.LOG_DB
			previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
			if database.name != "sqlite" {
				requireLocalBillingTestDatabase(t, database.name, database.dsn)
				var dialector gorm.Dialector
				if database.name == "mysql" {
					dialector = mysql.Open(database.dsn)
				} else {
					dialector = postgres.Open(database.dsn)
				}
				db, err := gorm.Open(dialector, &gorm.Config{})
				require.NoError(t, err)
				model.DB, model.LOG_DB = db, db
				sqlDB, err := db.DB()
				require.NoError(t, err)
				t.Cleanup(func() { _ = sqlDB.Close() })
			}
			common.SetDatabaseTypes(database.kind, database.kind)
			model.InitColumnNamesForTest()
			t.Cleanup(func() {
				model.DB, model.LOG_DB = previousDB, previousLogDB
				common.SetDatabaseTypes(previousMain, previousLog)
				model.InitColumnNamesForTest()
			})
			for range 2 {
				require.NoError(t, model.DB.AutoMigrate(&model.User{}, &model.Token{}, &model.Channel{},
					&model.Task{}, &model.SubscriptionPlan{}, &model.UserSubscription{},
					&model.SubscriptionPreConsumeRecord{}, &model.BillingOperation{}, &model.Log{}, &model.Midjourney{}))
			}
			truncate(t)
			const userID, tokenID, channelID, planID, subscriptionID = 9311, 9312, 9313, 9314, 9315
			seedUser(t, userID, 100)
			seedToken(t, tokenID, userID, "matrix-mixed-task", 100)
			seedChannel(t, channelID)
			seedSubscriptionPlan(t, planID, true)
			seedSubscriptionWithPlan(t, subscriptionID, userID, planID, 100, 80, true)
			info := &relaycommon.RelayInfo{RequestId: "matrix-mixed-task", UserId: userID,
				TokenId: tokenID, TokenKey: "matrix-mixed-task", ForcePreConsume: true,
				UsingGroup: "default", OriginModelName: "matrix-model",
				UserSetting: dto.UserSetting{BillingPreference: "subscription_first"},
				ChannelMeta: &relaycommon.ChannelMeta{ChannelId: channelID}}
			require.Nil(t, PreConsumeBilling(newBillingTestContext(0), 50, info))
			require.Equal(t, BillingSourceMixed, info.BillingSource)
			task := makeTask(userID, channelID, 35, tokenID, BillingSourceMixed, 0)
			task.PrivateData.BillingAllocations = model.NewTaskBillingAllocationsFromRelay(info.BillingAllocations)
			require.NoError(t, InsertTaskForBilling(context.Background(), info, task))
			require.NoError(t, SettleTaskBilling(newBillingTestContext(0), info, task, 35, model.TaskStatusBillingPending))
			require.EqualValues(t, 85, getUserQuota(t, userID))
			require.EqualValues(t, 65, getTokenRemainQuota(t, tokenID))
			require.EqualValues(t, 100, getSubscriptionUsed(t, subscriptionID))
			require.True(t, RefundTaskQuota(context.Background(), task, "failed"))
			require.True(t, RefundTaskQuota(context.Background(), task, "duplicate"))
			require.EqualValues(t, 100, getUserQuota(t, userID))
			require.EqualValues(t, 100, getTokenRemainQuota(t, tokenID))
			require.EqualValues(t, 80, getSubscriptionUsed(t, subscriptionID))
			mj := &model.Midjourney{UserId: userID, ChannelId: channelID, MjId: "matrix-mj"}
			mjInfo := &relaycommon.RelayInfo{UserId: userID, TokenId: tokenID, TokenKey: "matrix-mixed-task",
				ChannelMeta: &relaycommon.ChannelMeta{ChannelId: channelID}}
			prepared, err := PrepareMidjourneyTaskBilling(mjInfo, mj, 10, true)
			require.NoError(t, err)
			require.True(t, prepared)
			require.NoError(t, mj.Insert())
			charged, err := SettleMidjourneyTaskBilling(mjInfo, mj, prepared)
			require.NoError(t, err)
			require.True(t, charged)
			require.EqualValues(t, 90, getUserQuota(t, userID))
			require.EqualValues(t, 90, getTokenRemainQuota(t, tokenID))
			model.UpdateUserUsedQuotaAndRequestCount(userID, 10)
			model.UpdateChannelUsedQuota(channelID, 10)
			require.True(t, RefundMidjourneyQuota(context.Background(), mj, "failed"))
			require.EqualValues(t, 100, getUserQuota(t, userID))
			require.EqualValues(t, 100, getTokenRemainQuota(t, tokenID))
			require.NoError(t, model.DB.Delete(mj).Error)
		})
	}
}
