package model

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	ShopAwaitingPayment = "awaiting_payment"
	ShopPaymentExpired  = "expired"
	ShopPaid            = "paid"
	ShopAwaitingWork    = "awaiting_work"
	ShopProcessing      = "processing"
	ShopDelivered       = "delivered"
	ShopReview          = "review"
	shopPaymentWindow   = 30 * time.Minute
)

var (
	shopRandomCode      = regexp.MustCompile("^[0-9a-f]{48}$")
	shopOrderNo         = regexp.MustCompile("^SHOP[A-Z2-7]{26}$")
	ErrShopContactEmail = errors.New("invalid shop contact email")
	ErrShopSession      = errors.New("invalid shop session")
	ErrShopDeliveryNote = errors.New("invalid shop delivery instructions")
)

const shopSessionMaxLength = 100_000

func shopSessionHasText(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool {
		return !unicode.IsSpace(r) && r != '\ufeff'
	}) >= 0
}

type ShopOrder struct {
	Id                int      `json:"-"`
	OrderNo           string   `json:"order_no" gorm:"type:varchar(32);uniqueIndex;not null"`
	CheckoutHash      string   `json:"-" gorm:"type:varchar(64);uniqueIndex;not null"`
	GuestCodeHash     string   `json:"-" gorm:"type:varchar(64);not null"`
	UserId            int      `json:"user_id" gorm:"index;not null"`
	ContactEmail      string   `json:"contact_email" gorm:"type:varchar(254);not null"`
	ProductId         int      `json:"product_id" gorm:"not null"`
	VariantId         int      `json:"variant_id" gorm:"index:shop_order_holds,priority:1;not null"`
	ProductName       string   `json:"product_name" gorm:"type:varchar(100);not null"`
	VariantLabel      string   `json:"variant_label" gorm:"type:varchar(80);not null"`
	ProductType       string   `json:"product_type" gorm:"type:varchar(32);not null"`
	DeliveryMethod    string   `json:"delivery_method" gorm:"type:varchar(40);not null"`
	TypeVersion       int      `json:"type_version" gorm:"not null"`
	PriceMinor        int64    `json:"price_minor" gorm:"not null"`
	BuyerData         LongText `json:"-" gorm:"column:buyer_data"`
	PaymentProvider   string   `json:"payment_provider" gorm:"type:varchar(24);not null"`
	PaymentMethod     string   `json:"payment_method" gorm:"type:varchar(50);not null"`
	PaymentMerchant   string   `json:"-" gorm:"type:varchar(80);uniqueIndex:shop_provider_trade,priority:1;not null"`
	ProviderTradeNo   *string  `json:"provider_trade_no,omitempty" gorm:"type:varchar(80);uniqueIndex:shop_provider_trade,priority:2"`
	PaymentStatus     string   `json:"payment_status" gorm:"type:varchar(24);index:shop_order_holds,priority:2;not null"`
	FulfillmentStatus string   `json:"fulfillment_status" gorm:"type:varchar(24);index;not null"`
	ReviewReason      string   `json:"review_reason,omitempty" gorm:"type:varchar(24);not null"`
	CreatedAt         int64    `json:"created_at" gorm:"not null"`
	ExpiresAt         int64    `json:"expires_at" gorm:"index:shop_order_holds,priority:3;not null"`
	PaidAt            int64    `json:"paid_at" gorm:"not null"`
	DeliveryNote      string   `json:"delivery_note,omitempty" gorm:"type:text;not null"`
	HandledBy         int      `json:"handled_by,omitempty" gorm:"not null"`
	DeliveredAt       int64    `json:"delivered_at" gorm:"not null"`
}

// PaymentStatusAt reports an unpaid order as expired after the deadline.
// The stored status stays eligible for verified late payment notifications.
func (order *ShopOrder) PaymentStatusAt(now int64) string {
	if order.PaymentStatus == ShopAwaitingPayment && now >= order.ExpiresAt {
		return ShopPaymentExpired
	}
	return order.PaymentStatus
}

type ShopCheckout struct {
	ProductId      int               `json:"product_id"`
	VariantId      int               `json:"variant_id"`
	ExpectedMinor  int64             `json:"expected_minor"`
	ExpectedRegion string            `json:"expected_region"`
	CheckoutKey    string            `json:"checkout_key"`
	PaymentMethod  string            `json:"payment_method"`
	ContactEmail   string            `json:"contact_email"`
	BuyerInput     map[string]string `json:"buyer_input"`
}

type ShopOrderAccess struct {
	OrderNo      string `json:"order_no"`
	ContactEmail string `json:"contact_email"`
	// Old guest orders without a saved mailbox can still use their original code.
	GuestCode string `json:"guest_code"`
}

// NormalizeShopContactEmail accepts a single address for both lookup and
// notification. The shared mail sender treats semicolons as separators.
func NormalizeShopContactEmail(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 254 || strings.ContainsAny(value, ";\r\n") {
		return "", false
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value {
		return "", false
	}
	return value, true
}

// validShopSubscriptionSession checks the minimum structure used for manual
// fulfillment without changing or discarding any of the buyer's JSON.
func validShopSubscriptionSession(session string) bool {
	if !utf8.ValidString(session) {
		return false
	}
	// Match JavaScript's UTF-16 length, which is also used by the form counter.
	length := 0
	for _, r := range session {
		length++
		if r > 0xffff {
			length++
		}
		if length > shopSessionMaxLength {
			return false
		}
	}
	var payload map[string]json.RawMessage
	if err := common.Unmarshal([]byte(session), &payload); err != nil || payload == nil {
		return false
	}
	var accessToken, sessionToken string
	_ = common.Unmarshal(payload["accessToken"], &accessToken)
	_ = common.Unmarshal(payload["sessionToken"], &sessionToken)
	if !shopSessionHasText(accessToken) && !shopSessionHasText(sessionToken) {
		return false
	}
	var user map[string]json.RawMessage
	if err := common.Unmarshal(payload["user"], &user); err != nil || user == nil {
		return false
	}
	var email string
	return common.Unmarshal(user["email"], &email) == nil && shopSessionHasText(email)
}

// shopBuyerData validates the details used to fulfill a purchase and stores a
// canonical snapshot. Product types own their fields so the order flow can be
// reused when another product type is introduced.
func shopBuyerData(productType string, input map[string]string) (string, error) {
	switch productType {
	case ShopProductGemini:
		if len(input) != 0 {
			return "", ErrShopInput
		}
		return "", nil
	case ShopProductOpenAI:
		if len(input) != 1 {
			return "", ErrShopInput
		}
		session, ok := input["session"]
		if !ok {
			return "", ErrShopInput
		}
		if !validShopSubscriptionSession(session) {
			return "", ErrShopSession
		}
		data, err := common.Marshal(map[string]string{"session": session})
		if err != nil {
			return "", err
		}
		return string(data), nil
	default:
		return "", ErrShopInput
	}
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
		input.ExpectedMinor > ShopMaxPriceMinor || !shopRandomCode.MatchString(input.CheckoutKey) {
		return nil, ErrShopInput
	}
	email, ok := NormalizeShopContactEmail(input.ContactEmail)
	if !ok {
		return nil, ErrShopContactEmail
	}
	checkoutHash := shopCodeHash(input.CheckoutKey)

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
			buyerData, err := shopBuyerData(order.ProductType, input.BuyerInput)
			if err != nil {
				return err
			}
			if order.UserId == userId && order.VariantId == variant.Id &&
				order.PriceMinor == input.ExpectedMinor && order.PaymentMethod == input.PaymentMethod &&
				strings.EqualFold(order.ContactEmail, email) &&
				string(order.BuyerData) == buyerData &&
				(!shopProductTypes[order.ProductType].RequiresRegion || order.VariantLabel == input.ExpectedRegion) {
				return nil
			}
			return ErrShopConflict
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		policy, orderable := shopProductTypes[product.ProductType]
		if !orderable || product.DeliveryMethod != ShopDeliveryManual || !product.Listed || !variant.Enabled {
			return ErrShopUnavailable
		}
		if policy.RequiresRegion && (variant.Label == "" || variant.Label != input.ExpectedRegion) {
			return ErrShopConflict
		}
		if input.ExpectedMinor != variant.PriceMinor {
			return ErrShopPriceChange
		}
		buyerData, err := shopBuyerData(product.ProductType, input.BuyerInput)
		if err != nil {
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
		}

		order = ShopOrder{
			OrderNo: "SHOP" + rand.Text(), CheckoutHash: checkoutHash,
			UserId: userId, ContactEmail: email, ProductId: product.Id, VariantId: variant.Id,
			ProductName: product.Name, VariantLabel: variant.Label, ProductType: product.ProductType,
			DeliveryMethod: product.DeliveryMethod, TypeVersion: policy.Version, PriceMinor: variant.PriceMinor, BuyerData: LongText(buyerData),
			PaymentProvider: PaymentProviderEpay, PaymentMethod: input.PaymentMethod, PaymentMerchant: merchant,
			PaymentStatus: ShopAwaitingPayment, FulfillmentStatus: ShopAwaitingPayment,
			CreatedAt: now, ExpiresAt: now + int64(shopPaymentWindow/time.Second),
		}
		return tx.Create(&order).Error
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// GetShopOrder scopes account and guest orders before checking the guest's
// contact information. User ID zero identifies guest orders.
func GetShopOrder(ctx context.Context, access ShopOrderAccess, userId int) (*ShopOrder, error) {
	number := strings.TrimSpace(access.OrderNo)
	if !shopOrderNo.MatchString(number) || userId < 0 {
		return nil, gorm.ErrRecordNotFound
	}
	email, validEmail := NormalizeShopContactEmail(access.ContactEmail)
	legacyCode := strings.TrimSpace(access.GuestCode)
	if userId == 0 && !validEmail && !(access.ContactEmail == "" && shopRandomCode.MatchString(legacyCode)) {
		return nil, gorm.ErrRecordNotFound
	}
	var order ShopOrder
	if err := DB.WithContext(ctx).Omit("BuyerData").
		Where("order_no = ? AND user_id = ?", number, userId).Take(&order).Error; err != nil {
		return nil, err
	}
	if userId > 0 {
		return &order, nil
	}
	if validEmail && strings.EqualFold(order.ContactEmail, email) {
		return &order, nil
	}
	if order.ContactEmail == "" && access.ContactEmail == "" &&
		subtle.ConstantTimeCompare([]byte(order.GuestCodeHash), []byte(shopCodeHash(legacyCode))) == 1 {
		return &order, nil
	}
	return nil, gorm.ErrRecordNotFound
}

// ConfirmShopPayment applies a verified payment once. Paid orders that miss
// their reservation window need review before they may be fulfilled.
func ConfirmShopPayment(ctx context.Context, number, merchant, method, tradeNo string, amountMinor, now int64) error {
	if !shopOrderNo.MatchString(number) || merchant == "" || len(tradeNo) < 1 || len(tradeNo) > 80 {
		return ErrShopPayment
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order ShopOrder
		if err := lockForUpdate(tx).Omit("BuyerData").Where("order_no = ?", number).Take(&order).Error; err != nil {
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
		if order.PaymentStatusAt(now) == ShopPaymentExpired {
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
		if order.UserId == 0 && order.ContactEmail != "" {
			return queueShopOrderEmail(tx, SystemTaskTypeShopPaymentEmail, order.OrderNo)
		}
		return nil
	})
}

func ListShopOrders(ctx context.Context, userId *int, filter, number string, page *common.PageInfo, now int64, includePrivate bool) ([]ShopOrder, int64, error) {
	db := DB.WithContext(ctx).Model(&ShopOrder{})
	if userId != nil {
		db = db.Where("user_id = ?", *userId)
	}
	switch filter {
	case "", "all":
	case ShopAwaitingPayment:
		db = shopActiveReservations(db, now)
	case ShopPaymentExpired:
		db = db.Where("payment_status = ? AND expires_at <= ?", ShopAwaitingPayment, now)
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
	omitted := []string{"CheckoutHash", "GuestCodeHash", "PaymentMerchant", "BuyerData"}
	if !includePrivate {
		omitted = append(omitted, "ContactEmail", "DeliveryNote")
	}
	err := db.Omit(omitted...).
		Order("id DESC").Limit(page.GetPageSize()).Offset(page.GetStartIdx()).Find(&orders).Error
	return orders, total, err
}

func HandleShopOrder(ctx context.Context, number, action, note string, operatorId int, now int64) error {
	if !shopOrderNo.MatchString(number) || operatorId <= 0 {
		return ErrShopInput
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order ShopOrder
		if err := lockForUpdate(tx).Omit("BuyerData").Where("order_no = ?", number).Take(&order).Error; err != nil {
			return err
		}
		if order.PaymentStatus != ShopPaid || order.DeliveryMethod != ShopDeliveryManual {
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
			if order.FulfillmentStatus != ShopAwaitingWork && order.FulfillmentStatus != ShopProcessing {
				return ErrShopConflict
			}
			if order.ProductType != ShopProductOpenAI {
				note = strings.TrimSpace(note)
				if note == "" || utf8.RuneCountInString(note) > 2_000 {
					return ErrShopDeliveryNote
				}
				fields["delivery_note"] = note
			}
			fields["fulfillment_status"] = ShopDelivered
			fields["delivered_at"] = now
		default:
			return ErrShopInput
		}
		updated := tx.Model(&order).Where("fulfillment_status = ?", order.FulfillmentStatus).Updates(fields)
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return ErrShopConflict
		}
		if action == "deliver" && order.ContactEmail != "" {
			return queueShopOrderEmail(tx, SystemTaskTypeShopDeliveryEmail, order.OrderNo)
		}
		return nil
	})
}

// GetShopAdminOrder loads the private fulfillment fields only for dashboard sessions.
func GetShopAdminOrder(ctx context.Context, number string, includePrivate bool) (*ShopOrder, error) {
	if !shopOrderNo.MatchString(number) {
		return nil, gorm.ErrRecordNotFound
	}
	var order ShopOrder
	omitted := []string{"CheckoutHash", "GuestCodeHash", "PaymentMerchant"}
	if !includePrivate {
		omitted = append(omitted, "BuyerData", "ContactEmail", "DeliveryNote")
	}
	err := DB.WithContext(ctx).Omit(omitted...).
		Where("order_no = ?", number).Take(&order).Error
	return &order, err
}

// GetShopOrderSession returns the submitted ChatGPT Session for a paid OpenAI
// order. Callers must enforce the dedicated shop_order:session permission.
func GetShopOrderSession(ctx context.Context, number string) (string, error) {
	if !shopOrderNo.MatchString(number) {
		return "", gorm.ErrRecordNotFound
	}
	var order ShopOrder
	if err := DB.WithContext(ctx).
		Select("order_no", "product_type", "payment_status", "buyer_data").
		Where("order_no = ?", number).
		Take(&order).Error; err != nil {
		return "", err
	}
	if order.ProductType != ShopProductOpenAI || order.PaymentStatus != ShopPaid {
		return "", ErrShopSessionUnavailable
	}
	var data struct {
		Session string `json:"session"`
	}
	if err := common.UnmarshalJsonStr(string(order.BuyerData), &data); err != nil || !validShopSubscriptionSession(data.Session) {
		return "", ErrShopSessionUnavailable
	}
	return data.Session, nil
}
