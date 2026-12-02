package model

import (
	"fmt"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// QuotaData 柱状图数据
type QuotaData struct {
	Id                  int    `json:"id"`
	UserID              int    `json:"user_id" gorm:"index"`
	Username            string `json:"username" gorm:"index:idx_qdt_model_user_name,priority:2;size:64;default:''"`
	ModelName           string `json:"model_name" gorm:"index:idx_qdt_model_user_name,priority:1;size:64;default:''"`
	CreatedAt           int64  `json:"created_at" gorm:"bigint;index:idx_qdt_created_at,priority:2"`
	UseGroup            string `json:"use_group" gorm:"index;size:64;default:''"`
	TokenID             int    `json:"token_id" gorm:"index;default:0"`
	ChannelID           int    `json:"channel_id" gorm:"index;default:0"`
	NodeName            string `json:"node_name" gorm:"index;size:64;default:''"`
	TokenUsed           int    `json:"token_used" gorm:"default:0"`
	Count               int    `json:"count" gorm:"default:0"`
	Quota               int64  `json:"quota" gorm:"type:bigint;default:0"`
	CacheReadTokens     int64  `json:"cache_read_tokens" gorm:"default:0"`
	CacheCreationTokens int64  `json:"cache_creation_tokens" gorm:"default:0"`
}

const (
	quotaDataRecomputeWindowHours = 2
	quotaDataInsertBatchSize      = 500
)

var quotaDataRecomputeLock sync.Mutex

func UpdateQuotaData() {
	for {
		if common.DataExportEnabled {
			common.SysLog(common.LogText("updating dashboard data..."))
			startedAt := time.Now()
			count, err := RecomputeQuotaDataFromLogs(startedAt)
			if err != nil {
				common.SysError(common.LogText("failed to recompute dashboard data: %s", err.Error()))
			} else {
				common.SysLog(common.LogText("saved dashboard data, %d records from logs in %s", count, time.Since(startedAt).Round(time.Millisecond)))
			}
		}
		time.Sleep(time.Duration(common.DataExportInterval) * time.Minute)
	}
}

// RecomputeQuotaDataFromLogs replaces the dashboard aggregates for the current
// and previous UTC hour with an idempotent snapshot derived from usage logs.
// Dashboard freshness is intentionally bounded by DataExportInterval; request
// handlers never update this aggregate.
func RecomputeQuotaDataFromLogs(now time.Time) (int, error) {
	hourEnd := now.Unix() - now.Unix()%3600 + 3600
	return RecomputeQuotaDataWindow(hourEnd-quotaDataRecomputeWindowHours*3600, hourEnd)
}

func RecomputeQuotaDataWindow(startTime int64, endTime int64) (int, error) {
	if startTime >= endTime {
		return 0, fmt.Errorf("invalid quota data window: [%d, %d)", startTime, endTime)
	}

	quotaDataRecomputeLock.Lock()
	defer quotaDataRecomputeLock.Unlock()

	snapshot, err := aggregateQuotaDataFromLogs(startTime, endTime)
	if err != nil {
		return 0, err
	}
	err = replaceQuotaDataWindow(startTime, endTime, snapshot)
	return len(snapshot), err
}

func aggregateQuotaDataFromLogs(startTime int64, endTime int64) ([]*QuotaData, error) {
	rows, err := LOG_DB.Table("logs").
		Select(fmt.Sprintf("type, user_id, username, model_name, created_at, channel_id, token_id, %s, node_name, quota, prompt_tokens, completion_tokens, other", logGroupCol)).
		Where("type in ?", []int{LogTypeConsume, LogTypeRefund}).
		Where("created_at >= ? and created_at < ?", startTime, endTime).
		Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	aggregated := make(map[string]*QuotaData)
	for rows.Next() {
		var entry Log
		if err := LOG_DB.ScanRows(rows, &entry); err != nil {
			return nil, err
		}
		quotaData := quotaDataFromLog(entry)
		key := quotaDataKey(quotaData)
		if current, ok := aggregated[key]; ok {
			current.Count += quotaData.Count
			current.Quota += quotaData.Quota
			current.TokenUsed += quotaData.TokenUsed
			current.CacheReadTokens += quotaData.CacheReadTokens
			current.CacheCreationTokens += quotaData.CacheCreationTokens
			continue
		}
		aggregated[key] = quotaData
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	snapshot := make([]*QuotaData, 0, len(aggregated))
	for _, quotaData := range aggregated {
		snapshot = append(snapshot, quotaData)
	}
	return snapshot, nil
}

func quotaDataFromLog(entry Log) *QuotaData {
	var cacheUsage struct {
		CacheReadTokens     int64 `json:"cache_tokens"`
		CacheCreationTokens int64 `json:"cache_write_tokens"`
	}
	if entry.Other != "" {
		_ = common.UnmarshalJsonStr(entry.Other, &cacheUsage)
	}
	quotaData := &QuotaData{
		UserID:              entry.UserId,
		Username:            entry.Username,
		ModelName:           entry.ModelName,
		CreatedAt:           entry.CreatedAt - entry.CreatedAt%3600,
		UseGroup:            entry.Group,
		TokenID:             entry.TokenId,
		ChannelID:           entry.ChannelId,
		NodeName:            entry.NodeName,
		TokenUsed:           entry.PromptTokens + entry.CompletionTokens,
		Count:               1,
		Quota:               int64(entry.Quota),
		CacheReadTokens:     max(0, cacheUsage.CacheReadTokens),
		CacheCreationTokens: max(0, cacheUsage.CacheCreationTokens),
	}
	if entry.Type == LogTypeRefund {
		quotaData.Count = 0
		quotaData.Quota = -quotaData.Quota
		quotaData.TokenUsed = 0
		quotaData.CacheReadTokens = 0
		quotaData.CacheCreationTokens = 0
	}
	return quotaData
}

func quotaDataKey(quotaData *QuotaData) string {
	return fmt.Sprintf("%d\x00%s\x00%s\x00%d\x00%s\x00%d\x00%d\x00%s",
		quotaData.UserID,
		quotaData.Username,
		quotaData.ModelName,
		quotaData.CreatedAt,
		quotaData.UseGroup,
		quotaData.TokenID,
		quotaData.ChannelID,
		quotaData.NodeName,
	)
}

func replaceQuotaDataWindow(startTime int64, endTime int64, snapshot []*QuotaData) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("created_at >= ? and created_at < ?", startTime, endTime).
			Delete(&QuotaData{}).Error; err != nil {
			return err
		}
		if len(snapshot) == 0 {
			return nil
		}
		return tx.CreateInBatches(snapshot, quotaDataInsertBatchSize).Error
	})
}

func GetQuotaDataByUsername(username string, startTime int64, endTime int64) (quotaData []*QuotaData, err error) {
	var quotaDatas []*QuotaData
	// 从quota_data表中查询数据
	err = DB.Table("quota_data").
		Select("user_id, username, model_name, created_at, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used, sum(cache_read_tokens) as cache_read_tokens, sum(cache_creation_tokens) as cache_creation_tokens").
		Where("username = ? and created_at >= ? and created_at <= ?", username, startTime, endTime).
		Group("user_id, username, model_name, created_at").
		Find(&quotaDatas).Error
	return quotaDatas, err
}

func GetQuotaDataByUserId(userId int, startTime int64, endTime int64) (quotaData []*QuotaData, err error) {
	var quotaDatas []*QuotaData
	// 从quota_data表中查询数据
	err = DB.Table("quota_data").
		Select("user_id, username, model_name, created_at, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used, sum(cache_read_tokens) as cache_read_tokens, sum(cache_creation_tokens) as cache_creation_tokens").
		Where("user_id = ? and created_at >= ? and created_at <= ?", userId, startTime, endTime).
		Group("user_id, username, model_name, created_at").
		Find(&quotaDatas).Error
	return quotaDatas, err
}

func GetQuotaDataGroupByUser(startTime int64, endTime int64) (quotaData []*QuotaData, err error) {
	var quotaDatas []*QuotaData
	err = DB.Table("quota_data").
		Select("username, created_at, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used, sum(cache_read_tokens) as cache_read_tokens, sum(cache_creation_tokens) as cache_creation_tokens").
		Where("created_at >= ? and created_at <= ?", startTime, endTime).
		Group("username, created_at").
		Find(&quotaDatas).Error
	return quotaDatas, err
}

func GetAllQuotaDates(startTime int64, endTime int64, username string) (quotaData []*QuotaData, err error) {
	if username != "" {
		return GetQuotaDataByUsername(username, startTime, endTime)
	}
	var quotaDatas []*QuotaData
	// 从quota_data表中查询数据
	// only select model_name, sum(count) as count, sum(quota) as quota, model_name, created_at from quota_data group by model_name, created_at;
	//err = DB.Table("quota_data").Where("created_at >= ? and created_at <= ?", startTime, endTime).Find(&quotaDatas).Error
	err = DB.Table("quota_data").Select("model_name, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used, sum(cache_read_tokens) as cache_read_tokens, sum(cache_creation_tokens) as cache_creation_tokens, created_at").Where("created_at >= ? and created_at <= ?", startTime, endTime).Group("model_name, created_at").Find(&quotaDatas).Error
	return quotaDatas, err
}
