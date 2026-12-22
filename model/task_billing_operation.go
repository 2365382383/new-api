package model

import (
	"context"
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// ensureTaskBillingRoot bootstraps legacy task rows before the main billing
// transaction. It never changes a balance, so the task-only lock cannot form
// a cycle with the root-first settlement path.
func ensureTaskBillingRoot(task *Task) error {
	if task == nil || task.ID <= 0 {
		return errors.New("invalid task billing root request")
	}
	requestID := fmt.Sprintf("task:%d", task.ID)
	return withBillingTransactionForUser(context.Background(), task.UserId, func(tx *gorm.DB) error {
		var root BillingOperation
		found := tx.Where("task_id = ? AND phase = ?", task.ID, "initial").Limit(1).Find(&root)
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected == 0 {
			found = tx.Where("request_id = ? AND phase = ?", requestID, "initial").Limit(1).Find(&root)
		}
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected == 1 {
			if root.TaskId != 0 {
				if root.TaskId != int64(task.ID) {
					return errors.New("task billing root does not match task")
				}
				return nil
			}
		}
		var current Task
		if err := lockForUpdate(tx).Where("id = ?", task.ID).First(&current).Error; err != nil {
			return err
		}
		found = tx.Where("task_id = ? AND phase = ?", task.ID, "initial").Limit(1).Find(&root)
		if found.RowsAffected == 0 {
			found = tx.Where("request_id = ? AND phase = ?", requestID, "initial").Limit(1).Find(&root)
		}
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected == 1 {
			if root.TaskId == 0 {
				if root.UserId != current.UserId {
					return errors.New("task billing root owner does not match task")
				}
				if err := tx.Model(&root).Updates(map[string]any{"task_id": current.ID, "updated_at": common.GetTimestamp()}).Error; err != nil {
					return err
				}
			}
			return nil
		}
		fundingSource, walletAmount, subscriptionAmount, tokenAmount, subscriptionID, err := taskBillingRootSnapshot(&current)
		if err != nil {
			return err
		}
		root = BillingOperation{RequestId: requestID, Phase: "initial", State: BillingReserved,
			TaskId: current.ID, UserId: current.UserId, ChannelId: current.ChannelId, TokenId: current.PrivateData.TokenId,
			SubscriptionId: subscriptionID, FundingSource: fundingSource,
			WalletAmount: walletAmount, SubscriptionAmount: subscriptionAmount, TokenAmount: tokenAmount,
			PreConsumed: int64(current.Quota), Actual: int64(current.Quota), CreatedAt: common.GetTimestamp(), UpdatedAt: common.GetTimestamp()}
		return tx.Create(&root).Error
	})
}

func lockTaskBillingOperation(tx *gorm.DB, taskID int64) (*BillingOperation, error) {
	if taskID <= 0 {
		return nil, errors.New("invalid task billing operation id")
	}
	var root BillingOperation
	requestID := fmt.Sprintf("task:%d", taskID)
	if err := lockForUpdate(tx).Where("task_id = ? AND phase = ?", taskID, "initial").First(&root).Error; err == nil {
		return &root, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if err := lockForUpdate(tx).Where("request_id = ? AND phase = ?", requestID, "initial").First(&root).Error; err != nil {
		return nil, err
	}
	return &root, nil
}

func taskBillingRootSnapshot(task *Task) (fundingSource string, walletAmount, subscriptionAmount, tokenAmount int64, subscriptionID int, err error) {
	if task == nil || task.Quota < 0 || task.Quota > common.MaxChargeQuota {
		err = errors.New("invalid task quota snapshot")
		return
	}
	quota := int64(task.Quota)
	fundingSource = task.PrivateData.BillingSource
	if task.PrivateData.TokenId > 0 {
		tokenAmount = quota
	}
	switch fundingSource {
	case "", "wallet":
		fundingSource = "wallet"
		walletAmount = quota
	case "subscription":
		subscriptionID = task.PrivateData.SubscriptionId
		if quota > 0 && subscriptionID <= 0 {
			err = errors.New("task subscription billing snapshot has no subscription ID")
			return
		}
		subscriptionAmount = quota
	case "mixed":
		if len(task.PrivateData.BillingAllocations) == 0 {
			walletAmount = quota
			return
		}
		var allocated int64
		for _, allocation := range task.PrivateData.BillingAllocations {
			if allocation.Quota < 0 {
				err = errors.New("negative task billing allocation")
				return
			}
			amount := int64(allocation.Quota)
			switch allocation.Source {
			case "wallet":
				walletAmount, err = common.AddWalletQuota(walletAmount, amount)
			case "subscription":
				if amount > 0 && allocation.SubscriptionId <= 0 ||
					subscriptionID > 0 && allocation.SubscriptionId > 0 && subscriptionID != allocation.SubscriptionId {
					err = errors.New("invalid mixed subscription allocation")
					return
				}
				if allocation.SubscriptionId > 0 {
					subscriptionID = allocation.SubscriptionId
				}
				subscriptionAmount, err = common.AddWalletQuota(subscriptionAmount, amount)
			default:
				err = fmt.Errorf("unsupported task billing allocation source %q", allocation.Source)
				return
			}
			if err != nil {
				return
			}
			allocated, err = common.AddWalletQuota(allocated, amount)
			if err != nil {
				return
			}
		}
		if allocated != quota {
			err = errors.New("mixed task billing allocations do not match task quota")
		}
	default:
		err = fmt.Errorf("unsupported task billing source %q", fundingSource)
	}
	return
}

// MarkTaskBillingReviewRequired records an unresolved outcome without
// interpreting a poller failure or timeout as an upstream failure. Balances
// and usage counters remain untouched.
func MarkTaskBillingReviewRequired(task *Task, fromStatus TaskStatus) (bool, error) {
	if task == nil || task.ID <= 0 || task.Quota < 0 {
		return false, errors.New("invalid task billing review request")
	}
	if err := ensureTaskBillingRoot(task); err != nil {
		return false, err
	}
	var updated *Task
	err := withBillingTransactionForUser(context.Background(), task.UserId, func(tx *gorm.DB) error {
		root, err := lockTaskBillingOperation(tx, int64(task.ID))
		if err != nil {
			return err
		}
		var current Task
		if err := lockForUpdate(tx).Where("id = ?", task.ID).First(&current).Error; err != nil {
			return err
		}
		if current.UserId != task.UserId || current.Quota != task.Quota {
			return errors.New("task billing snapshot changed; reload before review")
		}
		if current.Status != fromStatus || current.BillingReviewPending {
			return nil
		}
		current.Status = task.Status
		current.Progress = task.Progress
		current.FinishTime = task.FinishTime
		current.FailReason = task.FailReason
		current.PrivateData = task.PrivateData
		current.Data = task.Data
		current.BillingReviewPending = true
		current.UpdatedAt = common.GetTimestamp()
		if err := tx.Model(&current).Updates(map[string]any{
			"status": current.Status, "progress": current.Progress, "finish_time": current.FinishTime,
			"fail_reason": current.FailReason, "private_data": current.PrivateData, "data": current.Data,
			"billing_review_pending": true, "updated_at": current.UpdatedAt,
		}).Error; err != nil {
			return err
		}
		if root.State == BillingSettled || root.State == BillingReserved {
			if err := tx.Model(root).Updates(map[string]any{
				"state": BillingReviewRequired, "updated_at": common.GetTimestamp(),
			}).Error; err != nil {
				return err
			}
		}
		updated = &current
		return nil
	})
	if err == nil && updated != nil {
		*task = *updated
	}
	return updated != nil, err
}

// CommitTaskTerminalState preserves the explicit legacy no-refund timeout
// policy while making its status/quota marker update transactional.
func CommitTaskTerminalState(task *Task, fromStatus TaskStatus, clearQuota bool) (bool, error) {
	if task == nil || task.ID <= 0 {
		return false, errors.New("invalid terminal task state")
	}
	var updated *Task
	err := withBillingTransaction(context.Background(), func(tx *gorm.DB) error {
		var current Task
		if err := lockForUpdate(tx).Where("id = ?", task.ID).First(&current).Error; err != nil {
			return err
		}
		if current.Status != fromStatus {
			return nil
		}
		current.Status = task.Status
		current.Progress = task.Progress
		current.FinishTime = task.FinishTime
		current.FailReason = task.FailReason
		current.PrivateData = task.PrivateData
		current.Data = task.Data
		if clearQuota {
			current.Quota = 0
		}
		current.UpdatedAt = common.GetTimestamp()
		if err := tx.Model(&current).Updates(map[string]any{
			"status": current.Status, "progress": current.Progress, "finish_time": current.FinishTime,
			"fail_reason": current.FailReason, "private_data": current.PrivateData,
			"data": current.Data, "quota": current.Quota, "updated_at": current.UpdatedAt,
		}).Error; err != nil {
			return err
		}
		updated = &current
		return nil
	})
	if err == nil && updated != nil {
		*task = *updated
	}
	return updated != nil, err
}

func applyTaskBillingAllocationDeltas(task *Task, walletDelta, subscriptionDelta int64, subscriptionID int) error {
	if task.PrivateData.BillingSource != "mixed" {
		return nil
	}
	allocations := task.PrivateData.BillingAllocations
	if walletDelta != 0 {
		found := false
		for i := range allocations {
			if allocations[i].Source != "wallet" {
				continue
			}
			quota, err := common.AddWalletQuota(int64(allocations[i].Quota), walletDelta)
			if err != nil || quota < 0 || int64(int(quota)) != quota {
				return errors.New("mixed wallet allocation overflow")
			}
			allocations[i].Quota = int(quota)
			found = true
			break
		}
		if !found {
			if walletDelta < 0 || int64(int(walletDelta)) != walletDelta {
				return errors.New("mixed wallet allocation is missing")
			}
			allocations = append(allocations, BillingAllocation{Source: "wallet", Quota: int(walletDelta)})
		}
	}
	if subscriptionDelta != 0 {
		if subscriptionID <= 0 {
			return errors.New("mixed subscription allocation is missing")
		}
		found := false
		for i := range allocations {
			allocation := &allocations[i]
			if allocation.Source != "subscription" || allocation.SubscriptionId != subscriptionID {
				continue
			}
			quota, err := common.AddWalletQuota(int64(allocation.Quota), subscriptionDelta)
			if err != nil || quota < 0 || int64(int(quota)) != quota {
				return errors.New("mixed subscription allocation overflow")
			}
			used, err := common.AddWalletQuota(allocation.SubscriptionAmountUsedAfterConsume, subscriptionDelta)
			if err != nil {
				return err
			}
			allocation.Quota = int(quota)
			allocation.SubscriptionAmountUsedAfterConsume = max(used, 0)
			found = true
			break
		}
		if !found {
			return errors.New("mixed subscription allocation does not match the billed subscription")
		}
	}
	compacted := allocations[:0]
	for _, allocation := range allocations {
		if allocation.Quota > 0 {
			compacted = append(compacted, allocation)
		}
	}
	task.PrivateData.BillingAllocations = compacted
	return nil
}

// Only confirmed failed, non-legacy tasks are recoverable without querying
// their upstream provider. Successful or ambiguous tasks require review.
func ListConfirmedFailedTasksWithPendingRefund(limit int) ([]Task, error) {
	var tasks []Task
	err := DB.Where("status = ? AND quota > 0 AND billing_review_pending = ? AND submit_time >= ?", TaskStatusFailure, false, TaskRefundLegacyCutoff).
		Order("id asc").Limit(limit).Find(&tasks).Error
	return tasks, err
}

func ListBillingReviewTasks(limit int) ([]Task, error) {
	var tasks []Task
	err := DB.Where("billing_review_pending = ?", true).Order("updated_at asc").Limit(limit).Find(&tasks).Error
	return tasks, err
}
