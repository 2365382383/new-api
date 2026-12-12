package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	SystemTaskTypeShopDeliveryEmail = "shop_delivery_email"
	SystemTaskTypeShopPaymentEmail  = "shop_payment_email"
)

type ShopOrderEmailPayload struct {
	OrderNo string `json:"order_no"`
}

// queueShopOrderEmail commits with the corresponding order transition.
func queueShopOrderEmail(tx *gorm.DB, taskType, orderNo string) error {
	taskId, err := GenerateSystemTaskID()
	if err != nil {
		return err
	}
	payload, err := common.Marshal(ShopOrderEmailPayload{OrderNo: orderNo})
	if err != nil {
		return err
	}
	key := taskType + ":" + orderNo
	return tx.Create(&SystemTask{
		TaskID: taskId, Type: taskType,
		ActiveKey: &key, Status: SystemTaskStatusPending, Payload: string(payload),
	}).Error
}

func GetShopOrderForEmail(ctx context.Context, orderNo, taskType string) (*ShopOrder, error) {
	var order ShopOrder
	query := DB.WithContext(ctx).Select("order_no", "product_name", "product_type", "contact_email", "user_id").
		Where("order_no = ? AND payment_status = ?", orderNo, ShopPaid)
	if taskType == SystemTaskTypeShopPaymentEmail {
		query = query.Where("user_id = ?", 0)
	} else {
		query = query.Where("fulfillment_status = ?", ShopDelivered)
	}
	err := query.Take(&order).Error
	return &order, err
}
