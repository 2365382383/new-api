package router

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestShopCheckoutAndFulfillment(t *testing.T) {
	databases := []struct {
		name string
		mode common.DatabaseType
	}{
		{"sqlite", common.DatabaseTypeSQLite},
		{"mysql", common.DatabaseTypeMySQL},
		{"postgres", common.DatabaseTypePostgreSQL},
	}
	for _, database := range databases {
		t.Run(database.name, func(t *testing.T) {
			var dialect gorm.Dialector
			switch database.mode {
			case common.DatabaseTypeSQLite:
				dialect = sqlite.Open(filepath.Join(t.TempDir(), "shop.db"))
			case common.DatabaseTypeMySQL:
				dsn := os.Getenv("TEST_SHOP_MYSQL_DSN")
				if dsn == "" {
					t.Skip("isolated MySQL database not configured")
				}
				dialect = mysql.Open(dsn)
			case common.DatabaseTypePostgreSQL:
				dsn := os.Getenv("TEST_SHOP_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("isolated PostgreSQL database not configured")
				}
				dialect = postgres.Open(dsn)
			}
			runShopCheckout(t, dialect, database.mode)
		})
	}
}

type shopTestResponse[T any] struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}

func shopTestRequest[T any](t *testing.T, engine *gin.Engine, method, path, bearer string, body any, wantSuccess bool) T {
	t.Helper()
	encoded, err := common.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequest(method, path, strings.NewReader(string(encoded)))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	var response shopTestResponse[T]
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response), "%s %s", method, path)
	require.Equal(t, wantSuccess, response.Success, "%s %s: %s", method, path, response.Message)
	assert.NotContains(t, rec.Body.String(), "guest_code_hash")
	return response.Data
}

func runShopCheckout(t *testing.T, dialect gorm.Dialector, mode common.DatabaseType) {
	t.Helper()
	const configKey = "shop-fixture"
	original, originalLog := model.DB, model.LOG_DB
	mainMode, logMode := common.MainDatabaseType(), common.LogDatabaseType()
	originalRedis := common.RedisEnabled
	originalLimit, originalLimitNum := common.CriticalRateLimitEnable, common.CriticalRateLimitNum
	previousPayAddress, previousID, previousKey, previousMethods := operation_setting.PayAddress,
		operation_setting.EpayId, operation_setting.EpayKey, operation_setting.PayMethods
	previousAddress := system_setting.ServerAddress
	previousPayment := *operation_setting.GetPaymentSetting()
	t.Cleanup(func() {
		model.DB, model.LOG_DB = original, originalLog
		common.SetDatabaseTypes(mainMode, logMode)
		model.InitColumnNamesForTest()
		common.RedisEnabled = originalRedis
		common.CriticalRateLimitEnable, common.CriticalRateLimitNum = originalLimit, originalLimitNum
		operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey, operation_setting.PayMethods =
			previousPayAddress, previousID, previousKey, previousMethods
		system_setting.ServerAddress = previousAddress
		*operation_setting.GetPaymentSetting() = previousPayment
	})

	db, err := gorm.Open(dialect, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sql, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sql.Close()) })
	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(mode, mode)
	model.InitColumnNamesForTest()
	common.RedisEnabled = false
	common.CriticalRateLimitEnable, common.CriticalRateLimitNum = true, 200

	migrate := func() error {
		return db.AutoMigrate(&model.User{}, &model.UserSession{}, &model.UserAccessToken{}, &model.AuditLog{},
			&model.ShopProduct{}, &model.ShopVariant{}, &model.ShopOrder{})
	}
	require.NoError(t, migrate())

	operation_setting.PayAddress = "https://sandbox.example.test"
	operation_setting.EpayId = "shop-merchant"
	operation_setting.EpayKey = configKey
	operation_setting.PayMethods = []map[string]string{{"type": "alipay", "name": "Alipay"}, {"type": "stripe"}}
	system_setting.ServerAddress = "https://shop.example.test"
	payment := operation_setting.GetPaymentSetting()
	payment.ComplianceConfirmed = true
	payment.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
	payment.EpaySignType = operation_setting.EpaySignTypeMD5

	admin := model.User{Username: "shop-admin", AffCode: "SHAD", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, AuthVersion: 1}
	buyer := model.User{Username: "shop-buyer", AffCode: "SHBY", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AuthVersion: 1, Quota: 12345}
	require.NoError(t, db.Create(&admin).Error)
	require.NoError(t, db.Create(&buyer).Error)
	require.NoError(t, migrate(), "migrating existing users and empty shop a second time")
	adminSession, err := service.CreateLoginSession(admin.Id, "password", "127.0.0.1", "test")
	require.NoError(t, err)
	buyerSession, err := service.CreateLoginSession(buyer.Id, "password", "127.0.0.1", "test")
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetApiRouter(engine)
	request := func(method, path, token string, body any, success bool) {
		shopTestRequest[any](t, engine, method, path, token, body, success)
	}
	request(http.MethodGet, "/api/shop/admin/products", buyerSession.AccessToken, nil, false)
	one := 1
	item := model.ShopProductInput{
		Kind: model.ShopTypeManualDigital, Category: "Gemini", Name: "Gemini trial", Listed: true,
		Variants: []model.ShopVariantInput{{PriceMinor: 1990, Stock: &one, Enabled: true}},
	}
	product := shopTestRequest[model.ShopProduct](t, engine, http.MethodPost, "/api/shop/admin/products",
		adminSession.AccessToken, item, true)
	require.Len(t, product.Variants, 1)
	variant := product.Variants[0]
	preview := item
	preview.Kind, preview.Category, preview.Name = model.ShopTypeSubscriptionPreview, "GPT", "GPT preview"
	previewProduct := shopTestRequest[model.ShopProduct](t, engine, http.MethodPost, "/api/shop/admin/products",
		adminSession.AccessToken, preview, true)
	require.Len(t, previewProduct.Variants, 1)
	type catalogResponse struct {
		Products struct{ Items []model.ShopProduct } `json:"products"`
		Methods  []struct{ Type string }             `json:"payment_methods"`
	}
	catalog := shopTestRequest[catalogResponse](t, engine, http.MethodGet, "/api/shop/catalog", "", nil, true)
	require.Len(t, catalog.Methods, 1)
	assert.Equal(t, "alipay", catalog.Methods[0].Type)
	require.Len(t, catalog.Products.Items, 2)
	assert.Nil(t, catalog.Products.Items[0].Variants[0].Stock)
	assert.False(t, catalog.Products.Items[1].Orderable)

	checkout := model.ShopCheckout{
		ProductId: product.Id, VariantId: variant.Id, ExpectedMinor: 1990, PaymentMethod: "alipay",
		CheckoutKey: strings.Repeat("a", 48), GuestCode: strings.Repeat("c", 48),
	}
	invalid := checkout
	invalid.ExpectedMinor = 1
	request(http.MethodPost, "/api/shop/orders", "", invalid, false)
	invalid = checkout
	invalid.ProductId, invalid.VariantId = previewProduct.Id, previewProduct.Variants[0].Id
	request(http.MethodPost, "/api/shop/orders", "", invalid, false)
	order := shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/orders", "", checkout, true)
	require.NotEmpty(t, order.OrderNo)
	retry := shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/orders", "", checkout, true)
	assert.Equal(t, order.OrderNo, retry.OrderNo)

	otherOrder := checkout
	otherOrder.CheckoutKey, otherOrder.GuestCode = strings.Repeat("b", 48), strings.Repeat("d", 48)
	request(http.MethodPost, "/api/shop/orders", "", otherOrder, false)
	catalog = shopTestRequest[catalogResponse](t, engine, http.MethodGet, "/api/shop/catalog", "", nil, true)
	assert.True(t, catalog.Products.Items[0].Variants[0].SoldOut)

	access := map[string]string{"order_no": order.OrderNo, "guest_code": checkout.GuestCode}
	badAccess := map[string]string{"order_no": order.OrderNo, "guest_code": otherOrder.GuestCode}
	request(http.MethodPost, "/api/shop/lookup", "", badAccess, false)
	request(http.MethodPost, "/api/shop/payment", "", badAccess, false)
	request(http.MethodGet, "/api/shop/orders/"+order.OrderNo, buyerSession.AccessToken, nil, false)
	request(http.MethodPost, "/api/shop/admin/orders/"+order.OrderNo, adminSession.AccessToken, map[string]string{"action": "start"}, false)

	checkoutForm := shopTestRequest[struct {
		URL  string
		Form map[string]string
	}](t, engine, http.MethodPost, "/api/shop/payment", "", access, true)
	assert.Equal(t, "19.90", checkoutForm.Form["money"])
	assert.Equal(t, order.OrderNo, checkoutForm.Form["out_trade_no"])
	assert.Equal(t, "https://sandbox.example.test/submit.php", checkoutForm.URL)
	assert.NotContains(t, checkoutForm.Form["return_url"], checkout.GuestCode)

	// Existing snapshots remain payable after a price change and delisting.
	item.Name, item.Listed = "Renamed", false
	item.Variants[0].Id, item.Variants[0].PriceMinor = variant.Id, 2990
	request(http.MethodPut, "/api/shop/admin/products/"+strconv.Itoa(product.Id), adminSession.AccessToken, item, true)
	pay := func(amount, trade string) string {
		signed, err := epay.GenerateParamsWithError(map[string]string{
			"pid": "shop-merchant", "out_trade_no": order.OrderNo, "trade_no": trade,
			"trade_status": epay.StatusTradeSuccess, "money": amount, "type": "alipay",
		}, configKey)
		require.NoError(t, err)
		values := url.Values{}
		for key, value := range signed {
			values.Set(key, value)
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/shop/epay/notify", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		engine.ServeHTTP(rec, req)
		return rec.Body.String()
	}
	require.Equal(t, "fail", pay("29.90", "guest-payment"))
	require.Equal(t, "success", pay("19.90", "guest-payment"))
	require.Equal(t, "success", pay("19.90", "guest-payment"))
	require.Equal(t, "fail", pay("19.90", "another-payment"))

	var savedVariant model.ShopVariant
	require.NoError(t, db.First(&savedVariant, variant.Id).Error)
	require.NotNil(t, savedVariant.Stock)
	assert.Zero(t, *savedVariant.Stock)
	reqOrder := "/api/shop/admin/orders/" + order.OrderNo
	request(http.MethodPost, reqOrder, adminSession.AccessToken, map[string]string{"action": "start"}, true)
	request(http.MethodPost, reqOrder, adminSession.AccessToken, map[string]string{"action": "deliver", "note": "Activation invitation sent."}, true)
	delivered := shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/lookup", "", access, true)
	assert.Equal(t, model.ShopDelivered, delivered.FulfillmentStatus)
	assert.Equal(t, "Activation invitation sent.", delivered.DeliveryNote)
	assert.Equal(t, "Gemini trial", delivered.ProductName)
	assert.EqualValues(t, 1990, delivered.PriceMinor)

	item.Listed = true
	item.Variants[0].Stock, item.Variants[0].ExpectedStock, item.Variants[0].ChangeStock = &one, savedVariant.Stock, true
	request(http.MethodPut, "/api/shop/admin/products/"+strconv.Itoa(product.Id), adminSession.AccessToken, item, true)
	accountCheckout := otherOrder
	accountCheckout.GuestCode, accountCheckout.ExpectedMinor = "", 2990
	accountOrder := shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/orders", buyerSession.AccessToken, accountCheckout, true)
	request(http.MethodGet, "/api/shop/orders/"+accountOrder.OrderNo, buyerSession.AccessToken, nil, true)
	request(http.MethodGet, "/api/shop/orders/"+accountOrder.OrderNo, adminSession.AccessToken, nil, false)
	require.NoError(t, db.Model(&model.ShopOrder{}).Where("order_no = ?", accountOrder.OrderNo).
		Update("expires_at", common.GetTimestamp()-1).Error)
	order = accountOrder
	require.Equal(t, "success", pay("29.90", "late-payment"))
	status := shopTestRequest[model.ShopOrder](t, engine, http.MethodGet, "/api/shop/orders/"+order.OrderNo, buyerSession.AccessToken, nil, true)
	assert.Equal(t, model.ShopReview, status.FulfillmentStatus)
	request(http.MethodPost, "/api/shop/admin/orders/"+order.OrderNo, adminSession.AccessToken, map[string]string{"action": "review"}, true)
	require.NoError(t, db.First(&buyer, buyer.Id).Error)
	assert.EqualValues(t, 12345, buyer.Quota)
}
