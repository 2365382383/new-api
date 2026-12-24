package controller

import (
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func shopPage(c *gin.Context) *common.PageInfo {
	page := common.GetPageQuery(c)
	page.Page = min(max(1, page.Page), 1_000_000)
	page.PageSize = max(1, page.PageSize)
	return page
}

func shopJSON(c *gin.Context, input any) bool {
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" {
		common.ApiErrorT(c, "Invalid parameters")
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
	if err := c.ShouldBindJSON(input); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return false
	}
	return true
}

func shopError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrShopInput):
		common.ApiErrorT(c, "Invalid shop details")
	case errors.Is(err, model.ErrShopContactEmail):
		common.ApiErrorT(c, "Enter a valid email address")
	case errors.Is(err, model.ErrShopSession):
		common.ApiErrorT(c, "Invalid ChatGPT Session format")
	case errors.Is(err, model.ErrShopSessionUnavailable):
		common.ApiErrorT(c, "This order does not have an available ChatGPT Session")
	case errors.Is(err, model.ErrShopDeliveryNote):
		common.ApiErrorT(c, "Enter delivery instructions")
	case errors.Is(err, model.ErrShopRegion):
		common.ApiErrorT(c, "Enter a region")
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, model.ErrShopUnavailable):
		common.ApiErrorT(c, "The shop item or order could not be found")
	case errors.Is(err, model.ErrShopPriceChange):
		common.ApiErrorT(c, "The price changed. Refresh the shop and try again.")
	case errors.Is(err, model.ErrShopStock):
		common.ApiErrorT(c, "There is no available stock for this item")
	case errors.Is(err, model.ErrShopConflict):
		common.ApiErrorT(c, "This item or order has changed. Refresh and try again.")
	default:
		// Database drivers can include customer data in error strings.
		logger.LogError(c.Request.Context(), "Shop operation failed")
		common.ApiErrorT(c, "The shop is temporarily unavailable")
	}
}

func GetShopCatalog(c *gin.Context) {
	page := shopPage(c)
	products, total, err := model.ListShopProducts(c.Request.Context(), true, "", page)
	if err != nil {
		shopError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(products)
	common.ApiSuccess(c, gin.H{"products": page, "payment_methods": shopPaymentMethods()})
}

func GetShopAdminProducts(c *gin.Context) {
	page := shopPage(c)
	products, total, err := model.ListShopProducts(c.Request.Context(), false, c.Query("product_type"), page)
	if err != nil {
		shopError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(products)
	common.ApiSuccess(c, page)
}

func SaveShopAdminProduct(c *gin.Context) {
	id := 0
	if c.Request.Method == http.MethodPut {
		value, err := strconv.Atoi(c.Param("id"))
		if err != nil || value <= 0 {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		id = value
	}
	var input model.ShopProductInput
	if !shopJSON(c, &input) {
		return
	}
	product, err := model.SaveShopProduct(c.Request.Context(), id, input)
	if err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, product)
}

func SetShopAdminProductListing(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	var input struct {
		Listed *bool `json:"listed"`
	}
	if !shopJSON(c, &input) {
		return
	}
	if input.Listed == nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err := model.SetShopProductListing(c.Request.Context(), id, *input.Listed); err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// Shop writes with an Authorization header must have a current browser
// session. Falling back to guest would assign an order to the wrong owner.
func shopBuyer(c *gin.Context) (int, bool) {
	if identity, ok := middleware.GetSessionAuthIdentity(c); ok {
		return identity.UserID, true
	}
	if c.GetHeader("Authorization") != "" {
		common.ApiErrorT(c, "Please sign in again to view your shop orders")
		return 0, false
	}
	return 0, true
}

func CreateShopOrder(c *gin.Context) {
	userId, ok := shopBuyer(c)
	if !ok {
		return
	}
	var input model.ShopCheckout
	if !shopJSON(c, &input) {
		return
	}
	client := shopCheckoutClient()
	if client == nil || !shopPaymentMethodEnabled(input.PaymentMethod) {
		common.ApiErrorT(c, "This payment method is unavailable")
		return
	}
	now := common.GetTimestamp()
	order, err := model.CreateShopOrder(c.Request.Context(), input, userId, client.Config.PartnerID, now)
	if err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, newShopBuyerOrder(order, now))
}

type shopBuyerOrder struct {
	OrderNo           string `json:"order_no"`
	ProductName       string `json:"product_name"`
	VariantLabel      string `json:"variant_label"`
	ProductType       string `json:"product_type"`
	DeliveryMethod    string `json:"delivery_method"`
	PriceMinor        int64  `json:"price_minor"`
	PaymentMethod     string `json:"payment_method"`
	PaymentStatus     string `json:"payment_status"`
	FulfillmentStatus string `json:"fulfillment_status"`
	CreatedAt         int64  `json:"created_at"`
	ExpiresAt         int64  `json:"expires_at"`
	PaidAt            int64  `json:"paid_at"`
	DeliveredAt       int64  `json:"delivered_at"`
	DeliveryNote      string `json:"delivery_note,omitempty"`
}

func newShopBuyerOrder(order *model.ShopOrder, now int64) shopBuyerOrder {
	deliveryNote := ""
	if order.ProductType != model.ShopProductOpenAI &&
		order.PaymentStatus == model.ShopPaid && order.FulfillmentStatus == model.ShopDelivered {
		deliveryNote = order.DeliveryNote
	}
	return shopBuyerOrder{
		OrderNo: order.OrderNo, ProductName: order.ProductName, VariantLabel: order.VariantLabel,
		ProductType: order.ProductType, DeliveryMethod: order.DeliveryMethod,
		PriceMinor: order.PriceMinor, PaymentMethod: order.PaymentMethod,
		PaymentStatus: order.PaymentStatusAt(now), FulfillmentStatus: order.FulfillmentStatus,
		CreatedAt: order.CreatedAt, ExpiresAt: order.ExpiresAt, PaidAt: order.PaidAt,
		DeliveredAt: order.DeliveredAt, DeliveryNote: deliveryNote,
	}
}

func LookupShopGuestOrder(c *gin.Context) {
	var input model.ShopOrderAccess
	if !shopJSON(c, &input) {
		return
	}
	order, err := model.GetShopOrder(c.Request.Context(), input, 0)
	if err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, newShopBuyerOrder(order, common.GetTimestamp()))
}

func GetShopAccountOrder(c *gin.Context) {
	order, err := model.GetShopOrder(c.Request.Context(), model.ShopOrderAccess{OrderNo: c.Param("order_no")}, c.GetInt("id"))
	if err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, newShopBuyerOrder(order, common.GetTimestamp()))
}

func ListShopAccountOrders(c *gin.Context) {
	page := shopPage(c)
	userId := c.GetInt("id")
	now := common.GetTimestamp()
	orders, total, err := model.ListShopOrders(c.Request.Context(), &userId, "", "", page, now, true)
	if err != nil {
		shopError(c, err)
		return
	}
	buyerOrders := make([]shopBuyerOrder, 0, len(orders))
	for i := range orders {
		buyerOrders = append(buyerOrders, newShopBuyerOrder(&orders[i], now))
	}
	page.SetItems(buyerOrders)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
}

// CheckShopAdminOrderSessionAccess lets automation verify the dedicated
// shop_order:session permission before enabling session-file notifications.
func CheckShopAdminOrderSessionAccess(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"ready": true})
}

func GetShopAdminOrderSession(c *gin.Context) {
	number := strings.TrimSpace(c.Param("order_no"))
	session, err := model.GetShopOrderSession(c.Request.Context(), number)
	if err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"order_no":  number,
		"file_name": number + "-session.json",
		"session":   session,
	})
}

type shopAdminOrder struct {
	shopBuyerOrder
	UserId          int               `json:"user_id"`
	ContactEmail    *string           `json:"contact_email,omitempty"`
	ProviderTradeNo *string           `json:"provider_trade_no,omitempty"`
	ReviewReason    string            `json:"review_reason,omitempty"`
	HandledBy       int               `json:"handled_by,omitempty"`
	BuyerData       map[string]string `json:"buyer_data,omitempty"`
}

func newShopAdminOrder(order *model.ShopOrder, includePrivate bool, now int64) shopAdminOrder {
	result := shopAdminOrder{
		shopBuyerOrder: newShopBuyerOrder(order, now), UserId: order.UserId,
		ProviderTradeNo: order.ProviderTradeNo,
		ReviewReason:    order.ReviewReason, HandledBy: order.HandledBy,
	}
	if !includePrivate {
		result.DeliveryNote = ""
		return result
	}
	result.ContactEmail = &order.ContactEmail
	result.DeliveryNote = order.DeliveryNote
	return result
}

func GetShopAdminOrder(c *gin.Context) {
	ctx := c.Request.Context()
	_, includePrivate := middleware.GetSessionAuthIdentity(c)
	order, err := model.GetShopAdminOrder(ctx, c.Param("order_no"), includePrivate)
	if err != nil {
		shopError(c, err)
		return
	}
	result := newShopAdminOrder(order, includePrivate, common.GetTimestamp())
	if includePrivate && order.BuyerData != "" {
		if err := common.UnmarshalJsonStr(string(order.BuyerData), &result.BuyerData); err != nil {
			logger.LogWarn(ctx, "Invalid stored shop buyer data")
			result.BuyerData = nil
		}
	}
	common.ApiSuccess(c, result)
}

func ListShopAdminOrders(c *gin.Context) {
	page := shopPage(c)
	filter := c.DefaultQuery("status", model.ShopAwaitingWork)
	now := common.GetTimestamp()
	_, includePrivate := middleware.GetSessionAuthIdentity(c)
	orders, total, err := model.ListShopOrders(c.Request.Context(), nil, filter, strings.TrimSpace(c.Query("order_no")), page, now, includePrivate)
	if err != nil {
		shopError(c, err)
		return
	}
	items := make([]shopAdminOrder, 0, len(orders))
	for i := range orders {
		items = append(items, newShopAdminOrder(&orders[i], includePrivate, now))
	}
	page.SetItems(items)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
}

func HandleShopAdminOrder(c *gin.Context) {
	var input struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if !shopJSON(c, &input) {
		return
	}
	err := model.HandleShopOrder(c.Request.Context(), c.Param("order_no"), input.Action, input.Note, c.GetInt("id"), common.GetTimestamp())
	if err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
