package controller

import (
	"errors"
	"mime"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"unicode/utf8"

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
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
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
	products, total, err := model.ListShopProducts(c.Request.Context(), true, page)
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
	products, total, err := model.ListShopProducts(c.Request.Context(), false, page)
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
	input.ContactEmail = strings.TrimSpace(input.ContactEmail)
	if input.ContactEmail != "" {
		address, err := mail.ParseAddress(input.ContactEmail)
		if err != nil || len(input.ContactEmail) > 254 || address.Address != input.ContactEmail {
			common.ApiErrorT(c, "Enter a valid email address")
			return
		}
	}
	client := shopCheckoutClient()
	if client == nil || !shopPaymentMethodEnabled(input.PaymentMethod) {
		common.ApiErrorT(c, "This payment method is unavailable")
		return
	}
	order, err := model.CreateShopOrder(c.Request.Context(), input, userId, client.Config.PartnerID, common.GetTimestamp())
	if err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, newShopBuyerOrder(order))
}

type shopOrderAccess struct {
	OrderNo   string `json:"order_no"`
	GuestCode string `json:"guest_code"`
}

type shopBuyerOrder struct {
	OrderNo           string `json:"order_no"`
	ProductName       string `json:"product_name"`
	VariantLabel      string `json:"variant_label"`
	Category          string `json:"category"`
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

func newShopBuyerOrder(order *model.ShopOrder) shopBuyerOrder {
	return shopBuyerOrder{
		OrderNo: order.OrderNo, ProductName: order.ProductName, VariantLabel: order.VariantLabel,
		Category: order.Category, PriceMinor: order.PriceMinor, PaymentMethod: order.PaymentMethod,
		PaymentStatus: order.PaymentStatus, FulfillmentStatus: order.FulfillmentStatus,
		CreatedAt: order.CreatedAt, ExpiresAt: order.ExpiresAt, PaidAt: order.PaidAt,
		DeliveredAt: order.DeliveredAt, DeliveryNote: order.DeliveryNote,
	}
}

func LookupShopGuestOrder(c *gin.Context) {
	var input shopOrderAccess
	if !shopJSON(c, &input) {
		return
	}
	order, err := model.GetShopOrder(c.Request.Context(), strings.TrimSpace(input.OrderNo), 0, strings.TrimSpace(input.GuestCode))
	if err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, newShopBuyerOrder(order))
}

func GetShopAccountOrder(c *gin.Context) {
	order, err := model.GetShopOrder(c.Request.Context(), c.Param("order_no"), c.GetInt("id"), "")
	if err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, newShopBuyerOrder(order))
}

func ListShopAccountOrders(c *gin.Context) {
	page := shopPage(c)
	userId := c.GetInt("id")
	orders, total, err := model.ListShopOrders(c.Request.Context(), &userId, "", "", page)
	if err != nil {
		shopError(c, err)
		return
	}
	buyerOrders := make([]shopBuyerOrder, 0, len(orders))
	for i := range orders {
		buyerOrders = append(buyerOrders, newShopBuyerOrder(&orders[i]))
	}
	page.SetItems(buyerOrders)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
}

func ListShopAdminOrders(c *gin.Context) {
	page := shopPage(c)
	filter := c.DefaultQuery("status", model.ShopAwaitingWork)
	orders, total, err := model.ListShopOrders(c.Request.Context(), nil, filter, strings.TrimSpace(c.Query("order_no")), page)
	if err != nil {
		shopError(c, err)
		return
	}
	page.SetItems(orders)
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
	input.Note = strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(input.Note) > 2_000 || (input.Action == "deliver" && input.Note == "") {
		common.ApiErrorT(c, "Enter delivery instructions")
		return
	}
	err := model.HandleShopOrder(c.Request.Context(), c.Param("order_no"), input.Action, input.Note, c.GetInt("id"), common.GetTimestamp())
	if err != nil {
		shopError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
