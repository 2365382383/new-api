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

func serveShopTestRequest(t *testing.T, engine *gin.Engine, method, path, bearer string, body any) *httptest.ResponseRecorder {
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
	return rec
}

func shopTestRequest[T any](t *testing.T, engine *gin.Engine, method, path, bearer string, body any, wantSuccess bool) T {
	t.Helper()
	rec := serveShopTestRequest(t, engine, method, path, bearer, body)
	var response shopTestResponse[T]
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response), "%s %s", method, path)
	require.Equal(t, wantSuccess, response.Success, "%s %s: %s", method, path, response.Message)
	assert.NotContains(t, rec.Body.String(), "guest_code_hash")
	return response.Data
}

func shopTestPAT(t *testing.T, userID int, scope string) string {
	t.Helper()
	suffix, err := common.GenerateRandomCharsKey(43)
	require.NoError(t, err)
	raw := model.AccessTokenPrefix + suffix
	token := &model.UserAccessToken{Name: scope, TokenHash: model.AccessTokenFingerprint(raw)}
	require.NoError(t, token.SetScopes([]string{scope}))
	require.NoError(t, model.CreateUserAccessToken(userID, token, service.AccessTokenMaxPerUser))
	return raw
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
			&model.ShopProduct{}, &model.ShopVariant{}, &model.ShopOrder{}, &model.SystemTask{})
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
	// The previous shop schema used MySQL TEXT for buyer_data. Simulate that
	// column on the otherwise identical order schema and retain an old order.
	if mode == common.DatabaseTypeMySQL {
		require.NoError(t, db.Exec("ALTER TABLE shop_orders MODIFY COLUMN buyer_data TEXT").Error)
	}
	oldOrder := model.ShopOrder{
		OrderNo: "SHOP" + strings.Repeat("A", 26), CheckoutHash: strings.Repeat("0", 64),
		ContactEmail: "old@example.test", ProductName: "Old GPT order",
		ProductType: model.ShopProductOpenAI, DeliveryMethod: model.ShopDeliveryManual,
		BuyerData: model.LongText(`{"session":"old-order-data"}`), PaymentMerchant: "old-merchant",
	}
	require.NoError(t, db.Create(&oldOrder).Error)
	for range 2 {
		require.NoError(t, migrate(), "migrating existing orders and users")
	}
	var migrated model.ShopOrder
	require.NoError(t, db.First(&migrated, oldOrder.Id).Error)
	require.Equal(t, oldOrder.BuyerData, migrated.BuyerData)
	for _, index := range []string{"idx_shop_orders_order_no", "idx_shop_orders_checkout_hash", "shop_provider_trade"} {
		require.True(t, db.Migrator().HasIndex(&model.ShopOrder{}, index), "existing index %s", index)
	}
	if mode == common.DatabaseTypeMySQL {
		var columnType string
		require.NoError(t, db.Raw("SELECT DATA_TYPE FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?", "shop_orders", "buyer_data").Scan(&columnType).Error)
		require.Equal(t, "longtext", strings.ToLower(columnType))
	}
	require.NoError(t, db.Delete(&oldOrder).Error)
	adminSession, err := service.CreateLoginSession(admin.Id, "password", "127.0.0.1", "test")
	require.NoError(t, err)
	buyerSession, err := service.CreateLoginSession(buyer.Id, "password", "127.0.0.1", "test")
	require.NoError(t, err)
	shopScopes := []string{"shop_product:read", "shop_product:write", "shop_order:read", "shop_order:write", "shop_order:session"}
	_, err = service.NormalizeAccessTokenScopes(admin.Id, admin.Role, shopScopes)
	require.NoError(t, err)
	for _, scope := range shopScopes {
		_, err = service.NormalizeAccessTokenScopes(buyer.Id, buyer.Role, []string{scope})
		require.ErrorIs(t, err, service.ErrAccessTokenScopeForbidden)
	}
	productReader := shopTestPAT(t, admin.Id, "shop_product:read")
	productWriter := shopTestPAT(t, admin.Id, "shop_product:write")
	orderReader := shopTestPAT(t, admin.Id, "shop_order:read")
	orderWriter := shopTestPAT(t, admin.Id, "shop_order:write")
	sessionReader := shopTestPAT(t, admin.Id, "shop_order:session")

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetApiRouter(engine)
	request := func(method, path, token string, body any, success bool) {
		shopTestRequest[any](t, engine, method, path, token, body, success)
	}
	requireForbidden := func(method, path, token string, body any, code string) {
		t.Helper()
		response := serveShopTestRequest(t, engine, method, path, token, body)
		require.Equal(t, http.StatusForbidden, response.Code, "%s %s", method, path)
		assert.Contains(t, response.Body.String(), `"code":"`+code+`"`)
	}
	request(http.MethodGet, "/api/shop/admin/products", buyerSession.AccessToken, nil, false)
	// Even a stored grant cannot elevate a token owned by a regular user.
	buyerWithShopScope := shopTestPAT(t, buyer.Id, "shop_product:read")
	requireForbidden(http.MethodGet, "/api/shop/admin/products", buyerWithShopScope, nil, "AUTH_INSUFFICIENT_PRIVILEGE")
	requireForbidden(http.MethodGet, "/api/shop/admin/orders", productReader, nil, "ACCESS_TOKEN_SCOPE_DENIED")
	requireForbidden(http.MethodGet, "/api/shop/orders", orderReader, nil, "AUTH_SESSION_REQUIRED")
	requireForbidden(http.MethodGet, "/api/shop/admin/order-session-access", orderReader, nil, "ACCESS_TOKEN_SCOPE_DENIED")
	sessionAccess := shopTestRequest[struct{ Ready bool }](t, engine, http.MethodGet, "/api/shop/admin/order-session-access", sessionReader, nil, true)
	assert.True(t, sessionAccess.Ready)
	one := 1
	item := model.ShopProductInput{
		ProductType: model.ShopProductGemini, DeliveryMethod: model.ShopDeliveryManual, Name: "Gemini trial", Listed: true,
		Variants: []model.ShopVariantInput{{PriceMinor: 1990, Stock: &one, Enabled: true}},
	}
	invalidProduct := item
	invalidProduct.DeliveryMethod = "automatic"
	request(http.MethodPost, "/api/shop/admin/products", adminSession.AccessToken, invalidProduct, false)
	requireForbidden(http.MethodPost, "/api/shop/admin/products", productReader, item, "ACCESS_TOKEN_SCOPE_DENIED")
	product := shopTestRequest[model.ShopProduct](t, engine, http.MethodPost, "/api/shop/admin/products",
		productWriter, item, true)
	require.Len(t, product.Variants, 1)
	variant := product.Variants[0]
	type catalogResponse struct {
		Products struct{ Items []model.ShopProduct } `json:"products"`
		Methods  []struct{ Type string }             `json:"payment_methods"`
	}
	catalog := shopTestRequest[catalogResponse](t, engine, http.MethodGet, "/api/shop/catalog", "", nil, true)
	require.Len(t, catalog.Methods, 1)
	assert.Equal(t, "alipay", catalog.Methods[0].Type)
	require.Len(t, catalog.Products.Items, 1)
	assert.Nil(t, catalog.Products.Items[0].Variants[0].Stock)

	checkout := model.ShopCheckout{
		ProductId: product.Id, VariantId: variant.Id, ExpectedMinor: 1990, PaymentMethod: "alipay",
		CheckoutKey: strings.Repeat("a", 48), ContactEmail: "guest@example.test",
	}
	invalid := checkout
	invalid.ContactEmail = ""
	request(http.MethodPost, "/api/shop/orders", "", invalid, false)
	request(http.MethodPost, "/api/shop/orders", buyerSession.AccessToken, invalid, false)
	invalid = checkout
	invalid.ExpectedMinor = 1
	request(http.MethodPost, "/api/shop/orders", "", invalid, false)
	subscription := model.ShopProductInput{
		ProductType: model.ShopProductOpenAI, DeliveryMethod: model.ShopDeliveryManual, Name: "GPT Plus", Listed: true,
		Variants: []model.ShopVariantInput{
			{Label: "United States", PriceMinor: 13800, Enabled: true},
			{Label: "Japan", PriceMinor: 15800, Enabled: true},
			{Label: "Unavailable region", PriceMinor: 12800, Enabled: false},
		},
	}
	configured := shopTestRequest[model.ShopProduct](t, engine, http.MethodPost, "/api/shop/admin/products",
		adminSession.AccessToken, subscription, true)
	require.Len(t, configured.Variants, 3)
	adminCatalog := shopTestRequest[struct {
		Items []model.ShopProduct
		Total int
	}](t, engine, http.MethodGet, "/api/shop/admin/products?product_type=openai&page_size=1", productReader, nil, true)
	require.Len(t, adminCatalog.Items, 1)
	assert.Equal(t, 1, adminCatalog.Total)
	assert.Equal(t, configured.Id, adminCatalog.Items[0].Id)
	assert.Equal(t, model.ShopDeliveryManual, adminCatalog.Items[0].DeliveryMethod)
	request(http.MethodGet, "/api/shop/admin/products?product_type=subscription", adminSession.AccessToken, nil, false)
	catalog = shopTestRequest[catalogResponse](t, engine, http.MethodGet, "/api/shop/catalog", "", nil, true)
	require.Len(t, catalog.Products.Items, 2)
	assert.Len(t, catalog.Products.Items[1].Variants, 2)
	order := shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/orders", "", checkout, true)
	require.NotEmpty(t, order.OrderNo)
	assert.EqualValues(t, 30*60, order.ExpiresAt-order.CreatedAt)
	retry := shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/orders", "", checkout, true)
	assert.Equal(t, order.OrderNo, retry.OrderNo)

	otherOrder := checkout
	otherOrder.CheckoutKey, otherOrder.ContactEmail = strings.Repeat("b", 48), "buyer@example.test"
	request(http.MethodPost, "/api/shop/orders", "", otherOrder, false)
	catalog = shopTestRequest[catalogResponse](t, engine, http.MethodGet, "/api/shop/catalog", "", nil, true)
	assert.True(t, catalog.Products.Items[0].Variants[0].SoldOut)

	access := map[string]string{"order_no": order.OrderNo, "contact_email": strings.ToUpper(checkout.ContactEmail)}
	badAccess := map[string]string{"order_no": order.OrderNo, "contact_email": otherOrder.ContactEmail}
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
	assert.Equal(t, "https://shop.example.test/shop?guest_order="+order.OrderNo, checkoutForm.Form["return_url"])
	assert.NotContains(t, checkoutForm.Form["return_url"], checkout.ContactEmail)

	// Existing snapshots remain payable after a price change and delisting.
	productPath := "/api/shop/admin/products/" + strconv.Itoa(product.Id)
	request(http.MethodPatch, productPath, buyerSession.AccessToken, map[string]bool{"listed": false}, false)
	request(http.MethodPatch, productPath, adminSession.AccessToken, map[string]bool{}, false)
	for range 2 {
		request(http.MethodPatch, productPath, productWriter, map[string]bool{"listed": false}, true)
	}
	item.Name = "Renamed"
	item.Variants[0].Id, item.Variants[0].PriceMinor = variant.Id, 2990
	updated := shopTestRequest[model.ShopProduct](t, engine, http.MethodPut, productPath, productWriter, item, true)
	assert.False(t, updated.Listed)
	catalog = shopTestRequest[catalogResponse](t, engine, http.MethodGet, "/api/shop/catalog", "", nil, true)
	require.Len(t, catalog.Products.Items, 1)
	assert.Equal(t, configured.Id, catalog.Products.Items[0].Id)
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
	request(http.MethodPost, reqOrder, adminSession.AccessToken, map[string]string{"action": "deliver"}, false)
	const fulfillmentNote = "Activation invitation sent.\nOpen the invitation to accept it."
	request(http.MethodPost, reqOrder, orderWriter, map[string]string{"action": "deliver", "note": fulfillmentNote}, true)
	request(http.MethodPost, reqOrder, adminSession.AccessToken, map[string]string{"action": "deliver", "note": "Duplicate action."}, false)
	delivered := shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/lookup", "", access, true)
	assert.Equal(t, model.ShopDelivered, delivered.FulfillmentStatus)
	assert.Equal(t, fulfillmentNote, delivered.DeliveryNote)
	assert.Equal(t, "Gemini trial", delivered.ProductName)
	assert.EqualValues(t, 1990, delivered.PriceMinor)
	assert.Empty(t, delivered.ContactEmail)
	listedByPAT := shopTestRequest[struct {
		Items []map[string]any `json:"items"`
	}](t, engine, http.MethodGet, "/api/shop/admin/orders?status=delivered&order_no="+order.OrderNo, orderReader, nil, true)
	require.Len(t, listedByPAT.Items, 1)
	detailByPAT := shopTestRequest[map[string]any](t, engine, http.MethodGet, reqOrder, orderReader, nil, true)
	for _, read := range []map[string]any{listedByPAT.Items[0], detailByPAT} {
		assert.Equal(t, order.OrderNo, read["order_no"])
		assert.Equal(t, model.ShopDelivered, read["fulfillment_status"])
		assert.NotContains(t, read, "contact_email")
		assert.NotContains(t, read, "delivery_note")
		assert.NotContains(t, read, "buyer_data")
	}
	detailByAdmin := shopTestRequest[model.ShopOrder](t, engine, http.MethodGet, reqOrder, adminSession.AccessToken, nil, true)
	assert.Equal(t, checkout.ContactEmail, detailByAdmin.ContactEmail)
	assert.Equal(t, fulfillmentNote, detailByAdmin.DeliveryNote)

	item.Variants[0].Stock, item.Variants[0].ExpectedStock, item.Variants[0].ChangeStock = &one, savedVariant.Stock, true
	request(http.MethodPut, productPath, adminSession.AccessToken, item, true)
	request(http.MethodPatch, productPath, adminSession.AccessToken, map[string]bool{"listed": true}, true)
	accountCheckout := otherOrder
	accountCheckout.ExpectedMinor = 2990
	accountOrder := shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/orders", buyerSession.AccessToken, accountCheckout, true)
	accountPayment := shopTestRequest[struct{ Form map[string]string }](t, engine, http.MethodPost, "/api/shop/payment",
		buyerSession.AccessToken, model.ShopOrderAccess{OrderNo: accountOrder.OrderNo}, true)
	assert.Equal(t, "https://shop.example.test/shop?order="+accountOrder.OrderNo, accountPayment.Form["return_url"])
	request(http.MethodGet, "/api/shop/orders/"+accountOrder.OrderNo, buyerSession.AccessToken, nil, true)
	request(http.MethodGet, "/api/shop/orders/"+accountOrder.OrderNo, adminSession.AccessToken, nil, false)
	memberAccess := model.ShopOrderAccess{OrderNo: accountOrder.OrderNo, ContactEmail: accountCheckout.ContactEmail}
	request(http.MethodPost, "/api/shop/lookup", "", memberAccess, false)
	request(http.MethodPost, "/api/shop/payment", "", memberAccess, false)
	request(http.MethodPost, "/api/shop/payment", adminSession.AccessToken, model.ShopOrderAccess{OrderNo: accountOrder.OrderNo}, false)
	require.NoError(t, db.Model(&model.ShopOrder{}).Where("order_no = ?", accountOrder.OrderNo).
		Update("expires_at", common.GetTimestamp()-1).Error)
	accountOrderPath := "/api/shop/orders/" + accountOrder.OrderNo
	expired := shopTestRequest[model.ShopOrder](t, engine, http.MethodGet, accountOrderPath, buyerSession.AccessToken, nil, true)
	assert.Equal(t, "expired", expired.PaymentStatus)
	request(http.MethodPost, "/api/shop/payment", buyerSession.AccessToken, model.ShopOrderAccess{OrderNo: accountOrder.OrderNo}, false)
	type adminOrderPage struct {
		Items []model.ShopOrder
		Total int
	}
	awaiting := shopTestRequest[adminOrderPage](t, engine, http.MethodGet,
		"/api/shop/admin/orders?status=awaiting_payment", adminSession.AccessToken, nil, true)
	assert.Zero(t, awaiting.Total)
	expiredOrders := shopTestRequest[adminOrderPage](t, engine, http.MethodGet,
		"/api/shop/admin/orders?status=expired", adminSession.AccessToken, nil, true)
	require.Len(t, expiredOrders.Items, 1)
	assert.Equal(t, accountOrder.OrderNo, expiredOrders.Items[0].OrderNo)
	assert.Equal(t, "expired", expiredOrders.Items[0].PaymentStatus)
	catalog = shopTestRequest[catalogResponse](t, engine, http.MethodGet, "/api/shop/catalog", "", nil, true)
	assert.False(t, catalog.Products.Items[0].Variants[0].SoldOut)
	order = accountOrder
	require.Equal(t, "success", pay("29.90", "late-payment"))
	status := shopTestRequest[model.ShopOrder](t, engine, http.MethodGet, accountOrderPath, buyerSession.AccessToken, nil, true)
	assert.Equal(t, model.ShopPaid, status.PaymentStatus)
	assert.Equal(t, model.ShopReview, status.FulfillmentStatus)
	expiredOrders = shopTestRequest[adminOrderPage](t, engine, http.MethodGet,
		"/api/shop/admin/orders?status=expired", adminSession.AccessToken, nil, true)
	assert.Zero(t, expiredOrders.Total)
	request(http.MethodPost, "/api/shop/admin/orders/"+order.OrderNo, adminSession.AccessToken, map[string]string{"action": "deliver", "note": "Activation invitation sent."}, false)
	request(http.MethodPost, "/api/shop/admin/orders/"+order.OrderNo, adminSession.AccessToken, map[string]string{"action": "review"}, true)
	request(http.MethodPost, "/api/shop/admin/orders/"+order.OrderNo, adminSession.AccessToken, map[string]string{"action": "start"}, true)
	request(http.MethodPost, "/api/shop/admin/orders/"+order.OrderNo, adminSession.AccessToken, map[string]string{"action": "deliver", "note": "Account delivery complete."}, true)

	planCheckout := model.ShopCheckout{
		ProductId: configured.Id, VariantId: configured.Variants[1].Id,
		ExpectedMinor: 15800, PaymentMethod: "alipay",
		CheckoutKey: strings.Repeat("e", 48), ContactEmail: "subscription@example.test",
		BuyerInput: map[string]string{"session": " \n" + `{"accessToken":"buyer-session","user":{"email":"buyer@example.test"},"extra":{"preserve":true}}` + "\n "},
	}
	request(http.MethodPost, "/api/shop/orders", "", planCheckout, false)
	planCheckout.ExpectedRegion = "United States"
	request(http.MethodPost, "/api/shop/orders", "", planCheckout, false)
	planCheckout.ExpectedRegion, planCheckout.ExpectedMinor = "Japan", 13800
	request(http.MethodPost, "/api/shop/orders", "", planCheckout, false)
	planCheckout.ExpectedMinor = 15800
	disabledCheckout := planCheckout
	disabledCheckout.VariantId, disabledCheckout.ExpectedRegion, disabledCheckout.ExpectedMinor =
		configured.Variants[2].Id, "Unavailable region", 12800
	request(http.MethodPost, "/api/shop/orders", "", disabledCheckout, false)
	badSession := planCheckout
	for _, invalid := range []string{
		" ", "{broken", "just-a-token", `[]`,
		`{"accessToken":"buyer-session"}`,
		`{"user":{"email":"buyer@example.test"}}`,
		`{"sessionToken":"buyer-session","user":{"email":""}}`,
	} {
		badSession.BuyerInput = map[string]string{"session": invalid}
		request(http.MethodPost, "/api/shop/orders", "", badSession, false)
	}
	order = shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/orders", "", planCheckout, true)
	planOrderNo := order.OrderNo
	adminOrder := shopTestRequest[struct {
		BuyerData map[string]string `json:"buyer_data"`
	}](t, engine, http.MethodGet, "/api/shop/admin/orders/"+planOrderNo, adminSession.AccessToken, nil, true)
	assert.Equal(t, planCheckout.BuyerInput["session"], adminOrder.BuyerData["session"])
	planOrderByPAT := shopTestRequest[map[string]any](t, engine, http.MethodGet, "/api/shop/admin/orders/"+planOrderNo, orderReader, nil, true)
	assert.Equal(t, planOrderNo, planOrderByPAT["order_no"])
	assert.NotContains(t, planOrderByPAT, "buyer_data")
	longCheckout := planCheckout
	longCheckout.CheckoutKey = strings.Repeat("f", 48)
	longSession := `{"sessionToken":"synthetic","user":{"email":"buyer@example.test"},"extra":"` + strings.Repeat("x", 70_000) + `"}`
	longCheckout.BuyerInput = map[string]string{"session": longSession}
	longOrder := shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/orders", "", longCheckout, true)
	longAdminOrder := shopTestRequest[struct {
		BuyerData map[string]string `json:"buyer_data"`
	}](t, engine, http.MethodGet, "/api/shop/admin/orders/"+longOrder.OrderNo, adminSession.AccessToken, nil, true)
	assert.Equal(t, longSession, longAdminOrder.BuyerData["session"])

	assert.Equal(t, "GPT Plus", order.ProductName)
	assert.Equal(t, "Japan", order.VariantLabel)
	assert.EqualValues(t, 15800, order.PriceMinor)
	planAccess := model.ShopOrderAccess{OrderNo: planOrderNo, ContactEmail: planCheckout.ContactEmail}
	planPayment := shopTestRequest[struct{ Form map[string]string }](t, engine, http.MethodPost, "/api/shop/payment", "", planAccess, true)
	assert.Equal(t, "158.00", planPayment.Form["money"])
	require.Equal(t, "fail", pay("138.00", "subscription-payment"))
	require.Equal(t, "success", pay("158.00", "subscription-payment"))
	sessionPath := "/api/shop/admin/orders/" + planOrderNo + "/session"
	type orderSessionResponse struct {
		OrderNo  string `json:"order_no"`
		FileName string `json:"file_name"`
		Session  string `json:"session"`
	}
	planSession := shopTestRequest[orderSessionResponse](t, engine, http.MethodGet, sessionPath, sessionReader, nil, true)
	assert.Equal(t, planOrderNo, planSession.OrderNo)
	assert.Equal(t, planOrderNo+"-session.json", planSession.FileName)
	assert.Equal(t, planCheckout.BuyerInput["session"], planSession.Session)
	shopTestRequest[orderSessionResponse](t, engine, http.MethodGet, sessionPath, adminSession.AccessToken, nil, true)
	requireForbidden(http.MethodGet, sessionPath, orderReader, nil, "ACCESS_TOKEN_SCOPE_DENIED")
	shopTestRequest[any](t, engine, http.MethodGet, "/api/shop/admin/orders/"+delivered.OrderNo+"/session", sessionReader, nil, false)
	planOrderPath := "/api/shop/admin/orders/" + planOrderNo
	requireForbidden(http.MethodPost, planOrderPath, orderReader, map[string]string{"action": "deliver"}, "ACCESS_TOKEN_SCOPE_DENIED")
	request(http.MethodPost, planOrderPath, orderWriter, map[string]string{"action": "deliver"}, true)
	request(http.MethodPost, planOrderPath, adminSession.AccessToken, map[string]string{"action": "deliver"}, false)
	require.NoError(t, db.Model(&model.ShopOrder{}).Where("order_no = ?", planOrderNo).
		Update("delivery_note", "Prior fulfillment note").Error)
	planOrder := shopTestRequest[model.ShopOrder](t, engine, http.MethodPost, "/api/shop/lookup", "", planAccess, true)
	assert.Equal(t, model.ShopDelivered, planOrder.FulfillmentStatus)
	assert.Equal(t, "Japan", planOrder.VariantLabel)
	assert.Empty(t, planOrder.DeliveryNote)
	notificationOrder, err := model.GetShopOrderForEmail(t.Context(), planOrderNo, model.SystemTaskTypeShopDeliveryEmail)
	require.NoError(t, err)
	assert.Equal(t, model.ShopProductOpenAI, notificationOrder.ProductType)

	var notices []model.SystemTask
	require.NoError(t, db.Where("type IN ?", []string{
		model.SystemTaskTypeShopPaymentEmail, model.SystemTaskTypeShopDeliveryEmail,
	}).Order("id ASC").Find(&notices).Error)
	wantNotices := []struct {
		taskType string
		orderNo  string
	}{
		{model.SystemTaskTypeShopPaymentEmail, delivered.OrderNo},
		{model.SystemTaskTypeShopDeliveryEmail, delivered.OrderNo},
		{model.SystemTaskTypeShopDeliveryEmail, accountOrder.OrderNo},
		{model.SystemTaskTypeShopPaymentEmail, planOrderNo},
		{model.SystemTaskTypeShopDeliveryEmail, planOrderNo},
	}
	require.Len(t, notices, len(wantNotices), "verified guest payments and completed deliveries each queue one email")
	for i, want := range wantNotices {
		var payload model.ShopOrderEmailPayload
		require.NoError(t, notices[i].DecodePayload(&payload))
		assert.Equal(t, want.taskType, notices[i].Type)
		assert.Equal(t, want.orderNo, payload.OrderNo)
		assert.Equal(t, model.SystemTaskStatusPending, notices[i].Status)
		assert.NotContains(t, notices[i].Payload, "@")
	}
	require.NoError(t, db.First(&buyer, buyer.Id).Error)
	assert.EqualValues(t, 12345, buyer.Quota)
}
