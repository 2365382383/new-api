package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
)

func registerShopRoutes(api *gin.RouterGroup) {
	shop := api.Group("/shop", middleware.DisableCache())
	shop.GET("/catalog", controller.GetShopCatalog)
	accountLimit := middleware.UserCriticalRateLimit("shop-checkout")
	shop.POST("/orders", middleware.CriticalRateLimit(), middleware.TryUserAuth(), func(c *gin.Context) {
		if c.GetInt("id") == 0 {
			// Anonymous checkout already passed the IP limit above.
			c.Next()
			return
		}
		accountLimit(c)
	}, controller.CreateShopOrder)
	shop.POST("/lookup", middleware.CriticalRateLimit(), controller.LookupShopGuestOrder)
	shop.POST("/payment", middleware.CriticalRateLimit(), middleware.TryUserAuth(), controller.StartShopPayment)
	shop.GET("/orders", middleware.UserAuth(), controller.ListShopAccountOrders)
	shop.GET("/orders/:order_no", middleware.UserAuth(), controller.GetShopAccountOrder)
	shop.POST("/epay/notify", controller.ShopEpayNotify)
	shop.GET("/epay/notify", controller.ShopEpayNotify)

	admin := shop.Group("/admin", middleware.AdminAuth())
	admin.GET("/products", controller.GetShopAdminProducts)
	admin.POST("/products", controller.SaveShopAdminProduct)
	admin.PUT("/products/:id", controller.SaveShopAdminProduct)
	admin.PATCH("/products/:id", controller.SetShopAdminProductListing)
	admin.GET("/order-session-access", controller.CheckShopAdminOrderSessionAccess)
	admin.GET("/orders", controller.ListShopAdminOrders)
	admin.GET("/orders/:order_no", controller.GetShopAdminOrder)
	admin.GET("/orders/:order_no/session", controller.GetShopAdminOrderSession)
	admin.POST("/orders/:order_no", controller.HandleShopAdminOrder)
}
