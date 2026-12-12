package service

import (
	"testing"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShopOrderNoticeUsesProductTypeAndEvent(t *testing.T) {
	require.NoError(t, i18n.Init())
	previousAddress := system_setting.ServerAddress
	system_setting.ServerAddress = "https://shop.example.test"
	t.Cleanup(func() { system_setting.ServerAddress = previousAddress })

	for _, tc := range []struct {
		testName    string
		taskType    string
		productType string
		subject     string
		message     string
		link        string
	}{
		{
			testName: "OpenAI completion sends just the recharge notice",
			taskType: model.SystemTaskTypeShopDeliveryEmail, productType: model.ShopProductOpenAI,
			subject: "你的 OpenAI 套餐已充值", message: "已充值完成。",
		},
		{
			testName: "OpenAI payment receipt points to the order",
			taskType: model.SystemTaskTypeShopPaymentEmail, productType: model.ShopProductOpenAI,
			subject: "你的商店订单已付款", message: "已收到",
			link: "https://shop.example.test/shop?guest_order=SHOPABCDEFGHIJKLMNOPQRSTUVWXYZ",
		},
		{
			testName: "Gemini completion points to the delivery details",
			taskType: model.SystemTaskTypeShopDeliveryEmail, productType: model.ShopProductGemini,
			subject: "你的商店订单已交付", message: "请登录下单时使用的账号，在「我的订单」查看交付内容。游客请用订单号和下单邮箱查询。",
			link: "https://shop.example.test/shop?guest_order=SHOPABCDEFGHIJKLMNOPQRSTUVWXYZ",
		},
	} {
		t.Run(tc.testName, func(t *testing.T) {
			systemTaskHandlersMu.RLock()
			handler, ok := systemTaskHandlers[tc.taskType].(shopOrderEmailHandler)
			systemTaskHandlersMu.RUnlock()
			require.True(t, ok)
			order := &model.ShopOrder{
				OrderNo: "SHOPABCDEFGHIJKLMNOPQRSTUVWXYZ", ProductName: "Digital <plan>",
				ProductType: tc.productType, DeliveryNote: "private fulfillment details",
			}
			subject, body := handler.message(order, i18n.LangZhCN)
			assert.Equal(t, tc.subject, subject)
			assert.Contains(t, body, tc.message)
			assert.Contains(t, body, "Digital &lt;plan&gt;")
			assert.Contains(t, body, order.OrderNo)
			assert.NotContains(t, body, order.DeliveryNote)
			if tc.link == "" {
				assert.NotContains(t, body, "href=")
			} else {
				assert.Contains(t, body, `href="`+tc.link+`"`)
			}
		})
	}
}
