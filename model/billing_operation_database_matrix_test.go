package model

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type preBillingMidjourney struct {
	ID                      int `gorm:"primaryKey"`
	UserId                  int
	MjId                    string
	Status                  string
	Progress                string
	SubmitTime              int64
	Quota                   int
	BillingReviewPending    bool
	BillingFailureConfirmed bool
	BillingRequestID        string
}

func TestBillingTransactionRetriesMySQLDeadlock(t *testing.T) {
	attempts := 0
	err := withBillingTransaction(context.Background(), func(*gorm.DB) error {
		attempts++
		if attempts < billingTransactionAttempts {
			return &mysql.MySQLError{Number: 1213, Message: "deadlock found when trying to get lock"}
		}
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, billingTransactionAttempts, attempts)
}

func TestBillingUserQueueHonorsCancellationAndUserIsolation(t *testing.T) {
	firstStarted := make(chan struct{})
	firstRelease := make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- withBillingUserQueue(context.Background(), 501, func() error {
			close(firstStarted)
			<-firstRelease
			return nil
		})
	}()
	<-firstStarted

	otherUserEntered := make(chan struct{})
	otherUserDone := make(chan error, 1)
	go func() {
		otherUserDone <- withBillingUserQueue(context.Background(), 502, func() error {
			close(otherUserEntered)
			return nil
		})
	}()
	<-otherUserEntered
	require.NoError(t, <-otherUserDone)

	ctx, cancel := context.WithCancel(context.Background())
	queuedDone := make(chan error, 1)
	queuedCallbackEntered := make(chan struct{})
	go func() {
		queuedDone <- withBillingUserQueue(ctx, 501, func() error {
			close(queuedCallbackEntered)
			return nil
		})
	}()
	cancel()
	require.ErrorIs(t, <-queuedDone, context.Canceled)
	select {
	case <-queuedCallbackEntered:
		t.Fatal("cancelled user queue callback must not run")
	default:
	}

	close(firstRelease)
	require.NoError(t, <-firstDone)
}

func TestBillingSettlementConcurrentHotAccount(t *testing.T) {
	db := openSensitiveWordMatrixDB(t, "sqlite", "")
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(8)
	previous, previousLog := DB, LOG_DB
	oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
	DB, LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	initCol()
	t.Cleanup(func() {
		DB, LOG_DB = previous, previousLog
		common.SetDatabaseTypes(oldMain, oldLog)
		initCol()
	})
	require.NoError(t, db.AutoMigrate(&User{}, &Token{}, &Channel{}, &BillingOperation{}))
	user := User{Username: "billing-hot-account", Quota: 1_000_000, Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&user).Error)
	token := Token{UserId: user.Id, Key: "billing-hot-token", Status: common.TokenStatusEnabled, RemainQuota: 1_000_000, ExpiredTime: -1}
	require.NoError(t, db.Create(&token).Error)
	channel := Channel{Id: 901, Name: "billing-hot-channel", Key: "billing-hot"}
	require.NoError(t, db.Create(&channel).Error)

	const operationCount = 4
	requestIDs := make([]string, operationCount)
	for i := range requestIDs {
		requestIDs[i] = fmt.Sprintf("hot-account-%d", i)
		op := &BillingOperation{RequestId: requestIDs[i], UserId: user.Id, ChannelId: channel.Id,
			TokenId: token.Id, FundingSource: "wallet", PreConsumed: 100}
		require.NoError(t, CreateBillingReservation(op, func(tx *gorm.DB) error {
			reserved, err := TryReserveUserQuotaTx(tx, user.Id, 100)
			require.NoError(t, err)
			require.True(t, reserved)
			reserved, err = TryReserveTokenQuotaTx(tx, token.Id, 100, false)
			require.NoError(t, err)
			require.True(t, reserved)
			op.WalletAmount, op.TokenAmount = 100, 100
			return nil
		}))
		require.NoError(t, RequestBillingSettlement(requestIDs[i], 25, 0, 25, 125, true))
	}

	var waitGroup sync.WaitGroup
	errorsCh := make(chan error, operationCount)
	for _, requestID := range requestIDs {
		requestID := requestID
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			errorsCh <- RecoverBillingSettlement(requestID)
		}()
	}
	waitGroup.Wait()
	close(errorsCh)
	for err := range errorsCh {
		require.NoError(t, err)
	}

	var persistedUser User
	require.NoError(t, db.First(&persistedUser, user.Id).Error)
	require.EqualValues(t, 999_500, persistedUser.Quota)
	require.EqualValues(t, 500, persistedUser.UsedQuota)
	require.EqualValues(t, operationCount, persistedUser.RequestCount)
	var persistedToken Token
	require.NoError(t, db.First(&persistedToken, token.Id).Error)
	require.EqualValues(t, 999_500, persistedToken.RemainQuota)
	require.EqualValues(t, 500, persistedToken.UsedQuota)
	var persistedChannel Channel
	require.NoError(t, db.First(&persistedChannel, channel.Id).Error)
	require.EqualValues(t, 500, persistedChannel.UsedQuota)
	var settled int64
	require.NoError(t, db.Model(&BillingOperation{}).Where("phase = ? AND state = ?", "settle", BillingSettled).Count(&settled).Error)
	require.EqualValues(t, operationCount, settled)
}

func TestBillingLegacyRootConcurrentInitialization(t *testing.T) {
	db := openSensitiveWordMatrixDB(t, "sqlite", "")
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(8)
	previous, previousLog := DB, LOG_DB
	oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
	DB, LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	initCol()
	t.Cleanup(func() {
		DB, LOG_DB = previous, previousLog
		common.SetDatabaseTypes(oldMain, oldLog)
		initCol()
	})
	require.NoError(t, db.AutoMigrate(&User{}, &BillingOperation{}))
	user := User{Username: "billing-legacy-root-race", Quota: 1_000, Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&user).Error)

	const operationCount = 4
	var waitGroup sync.WaitGroup
	errorsCh := make(chan error, operationCount)
	for i := 0; i < operationCount; i++ {
		phase := fmt.Sprintf("legacy-consume:%d", i)
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			errorsCh <- ApplyLegacyBillingDelta("legacy-root-race", phase, user.Id, 0, 0, 0, 10, 0, false, false)
		}()
	}
	waitGroup.Wait()
	close(errorsCh)
	for err := range errorsCh {
		require.NoError(t, err)
	}

	var rootCount int64
	require.NoError(t, db.Model(&BillingOperation{}).Where("request_id = ? AND phase = ?", "legacy-root-race", "initial").Count(&rootCount).Error)
	require.EqualValues(t, 1, rootCount)
	var phaseCount int64
	require.NoError(t, db.Model(&BillingOperation{}).Where("request_id = ? AND phase LIKE ?", "legacy-root-race", "legacy-consume:%").Count(&phaseCount).Error)
	require.EqualValues(t, operationCount, phaseCount)
	require.EqualValues(t, 960, getUserQuotaFromDB(t, user.Id))
}

func (preBillingMidjourney) TableName() string { return "midjourneys" }

func TestBatchQuotaDatabaseMatrix(t *testing.T) {
	for _, driver := range []struct {
		name    string
		dialect common.DatabaseType
		dsn     string
	}{
		{"sqlite", common.DatabaseTypeSQLite, ""},
		{"mysql", common.DatabaseTypeMySQL, os.Getenv("TEST_MYSQL_DSN")},
		{"postgres", common.DatabaseTypePostgreSQL, os.Getenv("TEST_POSTGRES_DSN")},
	} {
		t.Run(driver.name, func(t *testing.T) {
			if driver.name != "sqlite" && driver.dsn == "" {
				t.Skip("isolated test DSN is not configured")
			}
			db := openSensitiveWordMatrixDB(t, driver.name, driver.dsn)
			require.NoError(t, db.AutoMigrate(&User{}, &Token{}, &Channel{}))
			versionQuery := "SELECT version()"
			if driver.name == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)

			previousDB, previousStores := DB, batchUpdateStores
			previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
			previousRedis, previousBatch := common.RedisEnabled, common.BatchUpdateEnabled
			DB = db
			common.SetDatabaseTypes(driver.dialect, previousLog)
			common.RedisEnabled, common.BatchUpdateEnabled = false, true
			batchUpdateStores = make([]map[int]int64, BatchUpdateTypeCount)
			for i := range batchUpdateStores {
				batchUpdateStores[i] = make(map[int]int64)
			}
			t.Cleanup(func() {
				DB, batchUpdateStores = previousDB, previousStores
				common.SetDatabaseTypes(previousMain, previousLog)
				common.RedisEnabled, common.BatchUpdateEnabled = previousRedis, previousBatch
			})

			writes := make(map[string]int)
			failUserUpdate := false
			require.NoError(t, db.Callback().Update().After("gorm:update").Register("test_batch_writes", func(tx *gorm.DB) {
				if tx.Error != nil || tx.Statement.SQL.Len() == 0 {
					return
				}
				writes[tx.Statement.Table]++
				if failUserUpdate && tx.Statement.Table == "users" {
					_ = tx.AddError(errors.New("temporary batch write failure"))
				}
			}))

			t.Run("deleted rows leave the queue", func(t *testing.T) {
				user := User{Username: "deleted-batch-user", AffCode: "batch-deleted", Quota: 100}
				require.NoError(t, db.Create(&user).Error)
				token := Token{UserId: user.Id, Key: "deleted-batch-token", RemainQuota: 100}
				require.NoError(t, db.Create(&token).Error)
				channel := Channel{Name: "deleted-batch-channel", Key: "batch-channel"}
				require.NoError(t, db.Create(&channel).Error)

				require.NoError(t, DecreaseUserQuota(user.Id, 10, false))
				UpdateUserUsedQuotaAndRequestCount(user.Id, 10)
				require.NoError(t, DecreaseTokenQuota(token.Id, token.Key, 10))
				UpdateChannelUsedQuota(channel.Id, 10)
				require.NoError(t, db.Delete(&user).Error)
				require.NoError(t, token.Delete())
				require.NoError(t, db.Delete(&channel).Error)

				clear(writes)
				batchUpdate()
				require.Equal(t, map[string]int{"users": 1, "tokens": 1, "channels": 1}, writes)
				clear(writes)
				batchUpdate()
				require.Empty(t, writes)
			})

			t.Run("one user write rolls back and retries as a unit", func(t *testing.T) {
				user := User{Username: "retry-batch-user", AffCode: "batch-retry", Quota: 5_000_000_000, UsedQuota: 55, RequestCount: 2}
				require.NoError(t, db.Create(&user).Error)
				require.NoError(t, DecreaseUserQuota(user.Id, 13, false))
				UpdateUserUsedQuotaAndRequestCount(user.Id, 13)

				clear(writes)
				failUserUpdate = true
				batchUpdate()
				failUserUpdate = false
				require.Equal(t, 1, writes["users"])
				var stored User
				require.NoError(t, db.First(&stored, user.Id).Error)
				require.Equal(t, user.Quota, stored.Quota)
				require.Equal(t, user.UsedQuota, stored.UsedQuota)
				require.Equal(t, user.RequestCount, stored.RequestCount)

				clear(writes)
				batchUpdate()
				require.Equal(t, 1, writes["users"])
				require.NoError(t, db.First(&stored, user.Id).Error)
				require.Equal(t, user.Quota-13, stored.Quota)
				require.Equal(t, user.UsedQuota+13, stored.UsedQuota)
				require.Equal(t, user.RequestCount+1, stored.RequestCount)
				clear(writes)
				batchUpdate()
				require.Empty(t, writes)
			})

			for _, tc := range []struct {
				name                              string
				quota, usedQuota                  int64
				requestCount                      int
				quotaDelta, usedDelta, countDelta int64
			}{
				{"wallet overflow", common.MaxWalletQuota, 100, 1, 1, 1, 1},
				{"wallet underflow", common.MinWalletQuota, 100, 1, -1, 1, 1},
				{"usage overflow", 100, common.MaxWalletQuota, 1, -1, 1, 1},
				{"usage underflow", 100, common.MinWalletQuota, 1, 1, -1, 1},
				{"count overflow", 100, 100, math.MaxInt32, -1, 1, 1},
			} {
				t.Run(tc.name, func(t *testing.T) {
					user := User{Username: tc.name, AffCode: tc.name, Quota: tc.quota, UsedQuota: tc.usedQuota, RequestCount: tc.requestCount}
					require.NoError(t, db.Create(&user).Error)
					err := updateUserQuotaAndUsageTx(db, user.Id, tc.quotaDelta, tc.usedDelta, tc.countDelta)
					require.ErrorIs(t, err, common.ErrWalletQuotaOverflow)
					var stored User
					require.NoError(t, db.First(&stored, user.Id).Error)
					require.Equal(t, user.Quota, stored.Quota)
					require.Equal(t, user.UsedQuota, stored.UsedQuota)
					require.Equal(t, user.RequestCount, stored.RequestCount)
				})
			}
		})
	}
}

func TestBillingOperationDatabaseMatrix(t *testing.T) {
	for _, driver := range []struct {
		name    string
		dialect common.DatabaseType
		dsn     string
	}{
		{"sqlite", common.DatabaseTypeSQLite, ""},
		{"mysql", common.DatabaseTypeMySQL, os.Getenv("TEST_MYSQL_DSN")},
		{"postgres", common.DatabaseTypePostgreSQL, os.Getenv("TEST_POSTGRES_DSN")},
	} {
		t.Run(driver.name, func(t *testing.T) {
			if driver.name != "sqlite" && driver.dsn == "" {
				t.Skip("isolated TEST_" + driver.name + "_DSN is not configured")
			}
			db := openSensitiveWordMatrixDB(t, driver.name, driver.dsn)
			previous, previousLog := DB, LOG_DB
			oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
			DB, LOG_DB = db, db
			common.SetDatabaseTypes(driver.dialect, driver.dialect)
			initCol()
			t.Cleanup(func() {
				DB, LOG_DB = previous, previousLog
				common.SetDatabaseTypes(oldMain, oldLog)
				initCol()
			})
			// Simulate upgrade from a database that predates the operation table.
			require.NoError(t, db.AutoMigrate(&User{}, &Token{}, &Channel{}, &Task{}, &preBillingMidjourney{}))
			legacyMidjourney := preBillingMidjourney{UserId: 999, MjId: "before-p32", Status: "SUCCESS", Progress: "100%", SubmitTime: 1, Quota: 25, BillingRequestID: "historical-mj"}
			require.NoError(t, db.Create(&legacyMidjourney).Error)
			user := User{Username: "billing-upgrade", Quota: 100, Status: common.UserStatusEnabled}
			require.NoError(t, db.Create(&user).Error)
			token := Token{UserId: user.Id, Key: "billing-upgrade-key", Status: common.TokenStatusEnabled,
				RemainQuota: 100, ExpiredTime: -1}
			require.NoError(t, db.Create(&token).Error)
			require.NoError(t, db.AutoMigrate(&BillingOperation{}, &Midjourney{}))
			require.NoError(t, db.AutoMigrate(&BillingOperation{}, &Midjourney{}), "migration must tolerate repeated startup")
			require.True(t, db.Migrator().HasIndex(&BillingOperation{}, "idx_billing_operations_phase_state"))
			var migratedMidjourney Midjourney
			require.NoError(t, db.First(&migratedMidjourney, legacyMidjourney.ID).Error)
			require.Equal(t, "before-p32", migratedMidjourney.MjId)
			var oldRow preBillingMidjourney
			require.NoError(t, db.First(&oldRow, legacyMidjourney.ID).Error)
			require.Equal(t, "historical-mj", oldRow.BillingRequestID)

			op := &BillingOperation{RequestId: "test-billing-upgrade", UserId: user.Id, ChannelId: 301, TokenId: token.Id,
				FundingSource: "wallet", PreConsumed: 30}
			require.NoError(t, CreateBillingReservation(op, func(tx *gorm.DB) error {
				wallet, err := TryReserveUserQuotaTx(tx, user.Id, 30)
				require.NoError(t, err)
				require.True(t, wallet)
				tokenReserved, err := TryReserveTokenQuotaTx(tx, token.Id, 30, false)
				require.NoError(t, err)
				require.True(t, tokenReserved)
				op.WalletAmount, op.TokenAmount = 30, 30
				return nil
			}))
			require.Error(t, CreateBillingReservation(&BillingOperation{RequestId: op.RequestId, UserId: user.Id}, func(*gorm.DB) error {
				t.Fatal("duplicate reservation must not reach the financial callback")
				return nil
			}))
			require.EqualValues(t, 70, getUserQuotaFromDB(t, user.Id))
			require.EqualValues(t, 70, getTokenFromDB(t, token.Id).RemainQuota)
			require.NoError(t, RequestBillingRefund(op.RequestId))
			require.NoError(t, RefundBillingOperation(op.RequestId))
			require.NoError(t, RefundBillingOperation(op.RequestId))
			require.EqualValues(t, 100, getUserQuotaFromDB(t, user.Id))
			require.EqualValues(t, 100, getTokenFromDB(t, token.Id).RemainQuota)

			// A missing channel must roll the completed charge, usage and state
			// back together; after it is created, a replay remains idempotent.
			op = &BillingOperation{RequestId: "test-billing-settlement", UserId: user.Id, ChannelId: 301,
				TokenId: token.Id, FundingSource: "wallet", PreConsumed: 30}
			require.NoError(t, CreateBillingReservation(op, func(tx *gorm.DB) error {
				wallet, err := TryReserveUserQuotaTx(tx, user.Id, 30)
				require.NoError(t, err)
				require.True(t, wallet)
				tokenReserved, err := TryReserveTokenQuotaTx(tx, token.Id, 30, false)
				require.NoError(t, err)
				require.True(t, tokenReserved)
				op.WalletAmount, op.TokenAmount = 30, 30
				return nil
			}))
			require.Error(t, ApplyBillingAdjustment(op.RequestId, "settle", 0, 0, 0, false, true, 30, true))
			var used User
			require.NoError(t, db.First(&used, user.Id).Error)
			require.Zero(t, used.UsedQuota)
			require.Zero(t, used.RequestCount)
			require.EqualValues(t, 70, used.Quota)
			channel := Channel{Id: 301, Name: "billing-test", Key: "test"}
			require.NoError(t, db.Create(&channel).Error)
			require.NoError(t, ApplyBillingAdjustment(op.RequestId, "settle", 0, 0, 0, false, true, 30, true))
			require.NoError(t, ApplyBillingAdjustment(op.RequestId, "settle", 0, 0, 0, false, true, 30, true))
			require.NoError(t, db.First(&used, user.Id).Error)
			require.EqualValues(t, 30, used.UsedQuota)
			require.EqualValues(t, 1, used.RequestCount)
			require.NoError(t, db.First(&channel, channel.Id).Error)
			require.EqualValues(t, 30, channel.UsedQuota)

			ordinaryIntent := &BillingOperation{RequestId: "test-billing-ordinary-intent", UserId: user.Id,
				ChannelId: channel.Id, TokenId: token.Id, FundingSource: "wallet", PreConsumed: 10}
			require.NoError(t, CreateBillingReservation(ordinaryIntent, func(tx *gorm.DB) error {
				reserved, err := TryReserveUserQuotaTx(tx, user.Id, 10)
				require.NoError(t, err)
				require.True(t, reserved)
				reserved, err = TryReserveTokenQuotaTx(tx, token.Id, 10, false)
				require.NoError(t, err)
				require.True(t, reserved)
				ordinaryIntent.WalletAmount, ordinaryIntent.TokenAmount = 10, 10
				return nil
			}))
			require.NoError(t, RequestBillingSettlement(ordinaryIntent.RequestId, 0, 0, 0, 10, true))
			var pendingOrdinary BillingOperation
			require.NoError(t, db.Where("request_id = ? AND phase = ?", ordinaryIntent.RequestId, "initial").First(&pendingOrdinary).Error)
			require.Equal(t, BillingSettlementRequested, pendingOrdinary.State)
			require.NoError(t, RecoverBillingSettlement(ordinaryIntent.RequestId))
			require.NoError(t, RecoverBillingSettlement(ordinaryIntent.RequestId))
			require.NoError(t, db.Where("request_id = ? AND phase = ?", ordinaryIntent.RequestId, "initial").First(&pendingOrdinary).Error)
			require.Equal(t, BillingSettled, pendingOrdinary.State)

			reviewOp := &BillingOperation{RequestId: "test-billing-recovery-review", Phase: "initial",
				State: BillingSettlementRequested, UserId: user.Id, TokenId: token.Id,
				FundingSource: "wallet", WalletAmount: 40, TokenAmount: 40, PreConsumed: 40, LeaseUntil: 999}
			require.NoError(t, db.Create(reviewOp).Error)
			require.NoError(t, MarkBillingRecoveryReviewRequired(reviewOp.RequestId))
			require.NoError(t, MarkBillingRecoveryReviewRequired(reviewOp.RequestId))
			var reviewed BillingOperation
			require.NoError(t, db.Where("request_id = ? AND phase = ?", reviewOp.RequestId, "initial").First(&reviewed).Error)
			require.Equal(t, BillingReviewRequired, reviewed.State)
			require.Zero(t, reviewed.LeaseUntil)
			require.EqualValues(t, 40, reviewed.WalletAmount)
			require.EqualValues(t, 40, reviewed.PreConsumed)
			pending, err := ListPendingBillingSettlements(100)
			require.NoError(t, err)
			require.Empty(t, pending)

			reservedOp := &BillingOperation{RequestId: "test-billing-recovery-reserved", Phase: "initial",
				State: BillingReserved, UserId: user.Id, FundingSource: "wallet", WalletAmount: 10, PreConsumed: 10}
			require.NoError(t, db.Create(reservedOp).Error)
			require.NoError(t, MarkBillingRecoveryReviewRequired(reservedOp.RequestId))
			var unchanged BillingOperation
			require.NoError(t, db.Where("request_id = ? AND phase = ?", reservedOp.RequestId, "initial").First(&unchanged).Error)
			require.Equal(t, BillingReserved, unchanged.State)

			settleUser := User{Username: "billing-task", AffCode: "billing-task-" + driver.name, Quota: 100, Status: common.UserStatusEnabled}
			require.NoError(t, db.Create(&settleUser).Error)
			settleToken := Token{UserId: settleUser.Id, Key: "billing-task-key", Status: common.TokenStatusEnabled,
				RemainQuota: 100, ExpiredTime: -1}
			require.NoError(t, db.Create(&settleToken).Error)
			taskOp := &BillingOperation{RequestId: "test-billing-task-settlement", UserId: settleUser.Id,
				ChannelId: channel.Id, TokenId: settleToken.Id, FundingSource: "wallet", PreConsumed: 30}
			require.NoError(t, CreateBillingReservation(taskOp, func(tx *gorm.DB) error {
				wallet, err := TryReserveUserQuotaTx(tx, settleUser.Id, 30)
				require.NoError(t, err)
				require.True(t, wallet)
				tokenReserved, err := TryReserveTokenQuotaTx(tx, settleToken.Id, 30, false)
				require.NoError(t, err)
				require.True(t, tokenReserved)
				taskOp.WalletAmount, taskOp.TokenAmount = 30, 30
				return nil
			}))
			task := &Task{TaskID: "known-result", UserId: settleUser.Id, ChannelId: channel.Id,
				Quota: 24, Status: TaskStatusSuccess, Progress: "100%", FinishTime: common.GetTimestamp()}
			require.NoError(t, InsertTaskWithBillingIntent(context.Background(), taskOp.RequestId, task, 24))
			assertTaskPending := func() {
				var persisted Task
				require.NoError(t, db.First(&persisted, task.ID).Error)
				require.Equal(t, TaskStatusBillingPending, persisted.Status)
				require.Zero(t, persisted.Quota)
				var pending BillingOperation
				require.NoError(t, db.Where("request_id = ? AND phase = ?", taskOp.RequestId, "initial").First(&pending).Error)
				require.Equal(t, BillingSettlementRequested, pending.State)
				require.EqualValues(t, task.ID, pending.TaskId)
			}
			assertTaskPending()
			callback := "test:billing_task_settlement_failure_" + driver.name
			failWallet := true
			require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callback, func(tx *gorm.DB) {
				if failWallet && tx.Statement.Table == "users" {
					tx.AddError(errors.New("forced task settlement wallet failure"))
				}
			}))
			require.Error(t, RecoverBillingTaskSettlement(taskOp.RequestId))
			assertTaskPending()
			var pendingUser User
			require.NoError(t, db.First(&pendingUser, settleUser.Id).Error)
			require.EqualValues(t, 70, pendingUser.Quota)
			require.Zero(t, pendingUser.UsedQuota)
			failWallet = false
			require.NoError(t, RecoverBillingTaskSettlement(taskOp.RequestId))
			require.NoError(t, RecoverBillingTaskSettlement(taskOp.RequestId))
			require.NoError(t, db.Callback().Update().Remove(callback))
			var settledTask Task
			require.NoError(t, db.First(&settledTask, task.ID).Error)
			require.Equal(t, TaskStatus(TaskStatusSuccess), settledTask.Status)
			require.Equal(t, 24, settledTask.Quota)
			require.NoError(t, db.First(&pendingUser, settleUser.Id).Error)
			require.EqualValues(t, 76, pendingUser.Quota)
			require.EqualValues(t, 24, pendingUser.UsedQuota)
			require.EqualValues(t, 1, pendingUser.RequestCount)
			require.EqualValues(t, 76, getTokenFromDB(t, settleToken.Id).RemainQuota)
			var settledRoot BillingOperation
			require.NoError(t, db.Where("request_id = ? AND phase = ?", taskOp.RequestId, "initial").First(&settledRoot).Error)
			require.Equal(t, BillingSettled, settledRoot.State)
			var settlePhases int64
			require.NoError(t, db.Model(&BillingOperation{}).Where("request_id = ? AND phase = ?", taskOp.RequestId, "settle").Count(&settlePhases).Error)
			require.EqualValues(t, 1, settlePhases)

		})
	}
}
