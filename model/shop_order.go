package model

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"regexp"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	ShopAwaitingPayment = "awaiting_payment"
	ShopPaid            = "paid"
	ShopAwaitingWork    = "awaiting_work"
	ShopProcessing      = "processing"
	ShopDelivered       = "delivered"
	ShopReview          = "review"
	shopHoldDuration    = 20 * time.Minute
)

var (
	shopRandomCode = regexp.MustCompile("^[0-9a-f]{48}$")
	shopOrderNo    = regexp.MustCompile("^SHOP[A-Z2-7]{26}$")
)

type ShopOrder struct {
	Id                int     `json:"-"`
	OrderNo           string  `json:"order_no" gorm:"type:varchar(32);uniqueIndex;not null"`
	CheckoutHash      string  `json:"-" gorm:"type:varchar(64);uniqueIndex;not null"`
	GuestCodeHash     string  `json:"-" gorm:"type:varchar(64);not null"`
	UserId            int     `json:"user_id" gorm:"index;not null"`
	ContactEmail      string  `json:"contact_email" gorm:"type:varchar(254);not null"`
	ProductId         int     `json:"product_id" gorm:"not null"`
	VariantId         int     `json:"variant_id" gorm:"index:shop_order_holds,priority:1;not null"`
	ProductName       string  `json:"product_name" gorm:"type:varchar(100);not null"`
	VariantLabel      string  `json:"variant_label" gorm:"type:varchar(80);not null"`
	Category          string  `json:"category" gorm:"type:varchar(40);not null"`
	Kind              string  `json:"kind" gorm:"type:varchar(32);not null"`
	TypeVersion       int     `json:"type_version" gorm:"not null"`
	PriceMinor        int64   `json:"price_minor" gorm:"not null"`
	PaymentProvider   string  `json:"payment_provider" gorm:"type:varchar(24);not null"`
	PaymentMethod     string  `json:"payment_method" gorm:"type:varchar(50);not null"`
	PaymentMerchant   string  `json:"-" gorm:"type:varchar(80);uniqueIndex:shop_provider_trade,priority:1;not null"`
	ProviderTradeNo   *string `json:"provider_trade_no,omitempty" gorm:"type:varchar(80);uniqueIndex:shop_provider_trade,priority:2"`
	PaymentStatus     string  `json:"payment_status" gorm:"type:varchar(24);index:shop_order_holds,priority:2;not null"`
	FulfillmentStatus string  `json:"fulfillment_status" gorm:"type:varchar(24);index;not null"`
	ReviewReason      string  `json:"review_reason,omitempty" gorm:"type:varchar(24);not null"`
	CreatedAt         int64   `json:"created_at" gorm:"not null"`
	ExpiresAt         int64   `json:"expires_at" gorm:"index:shop_order_holds,priority:3;not null"`
	PaidAt            int64   `json:"paid_at" gorm:"not null"`
	DeliveryNote      string  `json:"delivery_note,omitempty" gorm:"type:text;not null"`
	HandledBy         int     `json:"handled_by,omitempty" gorm:"not null"`
	DeliveredAt       int64   `json:"delivered_at" gorm:"not null"`
}

type ShopCheckout struct {
	ProductId     int    `json:"product_id"`
	VariantId     int    `json:"variant_id"`
	ExpectedMinor int64  `json:"expected_minor"`
	CheckoutKey   string `json:"checkout_key"`
	GuestCode     string `json:"guest_code"`
	PaymentMethod string `json:"payment_method"`
	ContactEmail  string `json:"contact_email"`
}

func shopActiveReservations(db *gorm.DB, now int64) *gorm.DB {
	return db.Model(&ShopOrder{}).Where("payment_status = ? AND expires_at > ?", ShopAwaitingPayment, now)
}

func shopReservationCount(db *gorm.DB, variantId int, now int64) (int64, error) {
	var count int64
	err := shopActiveReservations(db, now).Where("variant_id = ?", variantId).Count(&count).Error
	return count, err
}

func shopCodeHash(code string) string {
	hash := sha256.Sum256([]byte(code))
	return hex.EncodeToString(hash[:])
}

func CreateShopOrder(ctx context.Context, input ShopCheckout, userId int, merchant string, now int64) (*ShopOrder, error) {
	if input.ProductId <= 0 || input.VariantId <= 0 || input.ExpectedMinor <= 0 ||
		input.ExpectedMinor > ShopMaxPriceMinor || !shopRandomCode.MatchString(input.CheckoutKey) ||
		(userId == 0 && !shopRandomCode.MatchString(input.GuestCode)) || (userId != 0 && input.GuestCode != "") {
		return nil, ErrShopInput
	}
	checkoutHash, guestHash := shopCodeHash(input.CheckoutKey), ""
	if userId == 0 {
		guestHash = shopCodeHash(input.GuestCode)
	}

	var order ShopOrder
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var product ShopProduct
		if err := lockForUpdate(tx).First(&product, input.ProductId).Error; err != nil {
			return err
		}
		var variant ShopVariant
		if err := lockForUpdate(tx).Where("product_id = ?", product.Id).First(&variant, input.VariantId).Error; err != nil {
			return err
		}

		err := tx.Where("checkout_hash = ?", checkoutHash).Take(&order).Error
		if err == nil {
			if order.UserId == userId && order.GuestCodeHash == guestHash && order.VariantId == variant.Id &&
				order.PriceMinor == input.ExpectedMinor && order.PaymentMethod == input.PaymentMethod &&
				order.ContactEmail == input.ContactEmail {
				return nil
			}
			return ErrShopConflict
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		policy := shopTypes[product.Kind]
		if !policy.Orderable || !product.Listed || !variant.Enabled {
			return ErrShopUnavailable
		}
		if input.ExpectedMinor != variant.PriceMinor {
			return ErrShopPriceChange
		}
		if variant.Stock != nil {
			held, err := shopReservationCount(tx, variant.Id, now)
			if err != nil {
				return err
			}
			if int64(*variant.Stock) <= held {
				return ErrShopStock
			}
		}

		order = ShopOrder{
			OrderNo: "SHOP" + rand.Text(), CheckoutHash: checkoutHash, GuestCodeHash: guestHash,
			UserId: userId, ContactEmail: input.ContactEmail, ProductId: product.Id, VariantId: variant.Id,
			ProductName: product.Name, VariantLabel: variant.Label, Category: product.Category,
			Kind: product.Kind, TypeVersion: policy.Version, PriceMinor: variant.PriceMinor,
			PaymentProvider: PaymentProviderEpay, PaymentMethod: input.PaymentMethod, PaymentMerchant: merchant,
			PaymentStatus: ShopAwaitingPayment, FulfillmentStatus: ShopAwaitingPayment,
			CreatedAt: now, ExpiresAt: now + int64(shopHoldDuration/time.Second),
		}
		return tx.Create(&order).Error
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// GetShopOrder always scopes access by owner. Guest codes are independent of
// the order number and are never returned by the store.
func GetShopOrder(ctx context.Context, number string, userId int, guestCode string) (*ShopOrder, error) {
	if !shopOrderNo.MatchString(number) ||
		(userId == 0 && !shopRandomCode.MatchString(guestCode)) || (userId != 0 && guestCode != "") {
		return nil, gorm.ErrRecordNotFound
	}
	var order ShopOrder
	if err := DB.WithContext(ctx).Where("order_no = ? AND user_id = ?", number, userId).Take(&order).Error; err != nil {
		return nil, err
	}
	if userId == 0 && subtle.ConstantTimeCompare([]byte(order.GuestCodeHash), []byte(shopCodeHash(guestCode))) != 1 {
		return nil, gorm.ErrRecordNotFound
	}
	return &order, nil
}

// ConfirmShopPayment applies a verified payment once. Paid orders that miss
// their reservation window need review before they may be fulfilled.
func ConfirmShopPayment(ctx context.Context, number, merchant, method, tradeNo string, amountMinor, now int64) error {
	if !shopOrderNo.MatchString(number) || merchant == "" || len(tradeNo) < 1 || len(tradeNo) > 80 {
		return ErrShopPayment
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order ShopOrder
		if err := lockForUpdate(tx).Where("order_no = ?", number).Take(&order).Error; err != nil {
			return err
		}
		if order.PaymentProvider != PaymentProviderEpay || order.PaymentMerchant != merchant ||
			order.PaymentMethod != method || order.PriceMinor != amountMinor {
			return ErrShopPayment
		}
		if order.PaymentStatus == ShopPaid {
			if order.ProviderTradeNo != nil && *order.ProviderTradeNo == tradeNo {
				return nil
			}
			return ErrShopPayment
		}
		if order.PaymentStatus != ShopAwaitingPayment {
			return ErrShopPayment
		}
		status, review := ShopAwaitingWork, ""
		if now >= order.ExpiresAt {
			status, review = ShopReview, "late_payment"
		} else {
			var variant ShopVariant
			if err := lockForUpdate(tx).First(&variant, order.VariantId).Error; err != nil {
				return err
			}
			if variant.Stock != nil {
				if *variant.Stock <= 0 {
					status, review = ShopReview, "stock"
				} else if err := tx.Model(&variant).Update("stock", gorm.Expr("stock - 1")).Error; err != nil {
					return err
				}
			}
		}
		updated := tx.Model(&order).Where("payment_status = ?", ShopAwaitingPayment).Updates(map[string]any{
			"payment_status": ShopPaid, "provider_trade_no": tradeNo, "paid_at": now,
			"fulfillment_status": status, "review_reason": review,
		})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return ErrShopConflict
		}
		return nil
	})
}

func ListShopOrders(ctx context.Context, userId *int, filter, number string, page *common.PageInfo) ([]ShopOrder, int64, error) {
	db := DB.WithContext(ctx).Model(&ShopOrder{})
	if userId != nil {
		db = db.Where("user_id = ?", *userId)
	}
	switch filter {
	case "", "all":
	case ShopAwaitingPayment:
		db = db.Where("payment_status = ?", ShopAwaitingPayment)
	case ShopAwaitingWork, ShopProcessing, ShopDelivered, ShopReview:
		db = db.Where("payment_status = ? AND fulfillment_status = ?", ShopPaid, filter)
	default:
		return nil, 0, ErrShopInput
	}
	if number != "" {
		if !shopOrderNo.MatchString(number) {
			return nil, 0, ErrShopInput
		}
		db = db.Where("order_no = ?", number)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	orders := make([]ShopOrder, 0)
	err := db.Omit("CheckoutHash", "GuestCodeHash", "PaymentMerchant").
		Order("id DESC").Limit(page.GetPageSize()).Offset(page.GetStartIdx()).Find(&orders).Error
	return orders, total, err
}

func HandleShopOrder(ctx context.Context, number, action, note string, operatorId int, now int64) error {
	if !shopOrderNo.MatchString(number) || operatorId <= 0 {
		return ErrShopInput
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order ShopOrder
		if err := lockForUpdate(tx).Where("order_no = ?", number).Take(&order).Error; err != nil {
			return err
		}
		if order.PaymentStatus != ShopPaid {
			return ErrShopConflict
		}

		fields := map[string]any{"handled_by": operatorId}
		switch action {
		case "review":
			if order.FulfillmentStatus != ShopReview {
				return ErrShopConflict
			}
			var variant ShopVariant
			if err := lockForUpdate(tx).First(&variant, order.VariantId).Error; err != nil {
				return err
			}
			if variant.Stock != nil {
				held, err := shopReservationCount(tx, variant.Id, now)
				if err != nil {
					return err
				}
				if int64(*variant.Stock) <= held {
					return ErrShopStock
				}
				if err := tx.Model(&variant).Update("stock", gorm.Expr("stock - 1")).Error; err != nil {
					return err
				}
			}
			fields["fulfillment_status"] = ShopAwaitingWork
		case "start":
			if order.FulfillmentStatus != ShopAwaitingWork {
				return ErrShopConflict
			}
			fields["fulfillment_status"] = ShopProcessing
		case "deliver":
			if order.FulfillmentStatus != ShopProcessing {
				return ErrShopConflict
			}
			fields["fulfillment_status"] = ShopDelivered
			fields["delivery_note"] = note
			fields["delivered_at"] = now
		default:
			return ErrShopInput
		}
		return tx.Model(&order).Updates(fields).Error
	})
}
