package controller

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

type shopPayMethod struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

var shopMoney = regexp.MustCompile("^[0-9]{1,8}(\\.[0-9]{1,2})?$")

func shopPaymentURL(raw string) *url.URL {
	value, err := url.Parse(raw)
	if err != nil || value.Host == "" || value.User != nil || value.Fragment != "" ||
		(value.Scheme != "https" && value.Scheme != "http") {
		return nil
	}
	return value
}

func shopCheckoutClient() *epay.Client {
	if !isEpayTopUpEnabled() || shopPaymentURL(service.GetCallbackAddress()) == nil ||
		shopPaymentURL(paymentReturnPath("/shop")) == nil {
		return nil
	}
	client := GetEpayClient()
	if client == nil || len(client.Config.PartnerID) > 80 || shopPaymentURL(client.BaseUrl.String()) == nil {
		return nil
	}
	return client
}

func isShopEpayMethod(method string) bool {
	switch method {
	case "", model.PaymentMethodStripe, model.PaymentMethodCreem, model.PaymentMethodWaffo,
		model.PaymentMethodWaffoPancake, model.PaymentMethodBalance:
		return false
	default:
		return len(method) <= 50
	}
}

func shopPaymentMethodEnabled(method string) bool {
	return isShopEpayMethod(method) && operation_setting.ContainsPayMethod(method)
}

func shopPaymentMethods() []shopPayMethod {
	methods := make([]shopPayMethod, 0)
	if shopCheckoutClient() == nil {
		return methods
	}
	seen := make(map[string]bool)
	for _, method := range operation_setting.PayMethods {
		paymentType, name := method["type"], strings.TrimSpace(method["name"])
		if !isShopEpayMethod(paymentType) || seen[paymentType] {
			continue
		}
		seen[paymentType] = true
		if name == "" {
			name = paymentType
		}
		methods = append(methods, shopPayMethod{Type: paymentType, Name: name})
	}
	return methods
}

func StartShopPayment(c *gin.Context) {
	var input model.ShopOrderAccess
	if !shopJSON(c, &input) {
		return
	}

	userId := 0
	if input.ContactEmail == "" && input.GuestCode == "" {
		var ok bool
		userId, ok = shopBuyer(c)
		if !ok {
			return
		}
	}
	order, err := model.GetShopOrder(c.Request.Context(), input, userId)
	if err != nil {
		shopError(c, err)
		return
	}
	if order.PaymentStatus != model.ShopAwaitingPayment || common.GetTimestamp() >= order.ExpiresAt {
		common.ApiErrorT(c, "This order can no longer be paid")
		return
	}
	client := shopCheckoutClient()
	if client == nil || client.Config.PartnerID != order.PaymentMerchant || !shopPaymentMethodEnabled(order.PaymentMethod) {
		common.ApiErrorT(c, "This payment method is unavailable")
		return
	}

	callback := strings.TrimRight(service.GetCallbackAddress(), "/")
	notifyURL := shopPaymentURL(callback + "/api/shop/epay/notify")
	orderParam := "order"
	if order.UserId == 0 {
		orderParam = "guest_order"
	}
	returnParams := url.Values{orderParam: {order.OrderNo}}
	returnURL := shopPaymentURL(paymentReturnPath("/shop?" + returnParams.Encode()))
	if notifyURL == nil || returnURL == nil {
		common.ApiErrorT(c, "This payment method is unavailable")
		return
	}
	checkoutURL, form, err := client.Purchase(&epay.PurchaseArgs{
		Type: order.PaymentMethod, ServiceTradeNo: order.OrderNo, Name: order.OrderNo,
		Money:  fmt.Sprintf("%d.%02d", order.PriceMinor/100, order.PriceMinor%100),
		Device: epay.PC, NotifyUrl: notifyURL, ReturnUrl: returnURL,
	})
	if err != nil {
		logger.LogError(c.Request.Context(), "Unable to start shop payment")
		common.ApiErrorT(c, "Failed to start payment")
		return
	}
	common.ApiSuccess(c, gin.H{"url": checkoutURL, "form": form})
}

func ShopEpayNotify(c *gin.Context) {
	req := c.Request
	var values url.Values
	if req.Method == http.MethodPost {
		req.Body = http.MaxBytesReader(c.Writer, req.Body, 8<<10)
		if err := req.ParseForm(); err == nil {
			values = req.PostForm
		}
	} else if len(req.URL.RawQuery) <= 8<<10 {
		parsed, err := url.ParseQuery(req.URL.RawQuery)
		if err == nil {
			values = parsed
		}
	}

	params := make(map[string]string, len(values))
	for key, entries := range values {
		if len(entries) != 1 {
			c.String(http.StatusOK, "fail")
			return
		}
		params[key] = entries[0]
	}
	// Admit already-issued payments even if checkout has since been disabled.
	client := GetEpayClient()
	if client == nil || params["pid"] != client.Config.PartnerID {
		c.String(http.StatusOK, "fail")
		return
	}
	verified, err := client.Verify(params)
	if err != nil || !verified.VerifyStatus || verified.TradeStatus != epay.StatusTradeSuccess ||
		!shopMoney.MatchString(verified.Money) {
		c.String(http.StatusOK, "fail")
		return
	}
	units, fraction, _ := strings.Cut(verified.Money, ".")
	whole, _ := strconv.ParseInt(units, 10, 64)
	cents, _ := strconv.ParseInt((fraction + "00")[:2], 10, 64)
	if err := model.ConfirmShopPayment(req.Context(), verified.ServiceTradeNo, params["pid"],
		verified.Type, verified.TradeNo, whole*100+cents, common.GetTimestamp()); err != nil {
		logger.LogWarn(req.Context(), "Shop payment needs reconciliation")
		c.String(http.StatusOK, "fail")
		return
	}
	c.String(http.StatusOK, "success")
}
