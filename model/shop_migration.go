package model

import "gorm.io/gorm"

// migrateShopProductTypes converts the old checkout kinds to product types
// and assigns manual delivery to the existing catalog and order snapshots.
func migrateShopProductTypes(db *gorm.DB) error {
	for _, table := range []struct {
		name  string
		model any
	}{
		{"shop_products", &ShopProduct{}},
		{"shop_orders", &ShopOrder{}},
	} {
		migrator := db.Migrator()
		if !migrator.HasTable(table.model) || !migrator.HasColumn(table.model, "category") {
			continue
		}
		if migrator.HasColumn(table.model, "kind") {
			if err := migrator.RenameColumn(table.model, "kind", "product_type"); err != nil {
				return err
			}
		}
		// Keep the category column until data conversion succeeds. A retry
		// after a failed rename only visits rows with the old checkout kinds.
		if err := db.Transaction(func(tx *gorm.DB) error {
			if table.name == "shop_products" {
				// A manual listing explicitly categorized as OpenAI needs
				// regional pricing before it can use the OpenAI checkout.
				if err := tx.Table(table.name).Where(
					"product_type = ? OR (product_type = ? AND LOWER(TRIM(category)) IN ?)",
					"subscription_preview", "manual_digital", []string{"openai", "gpt"},
				).Updates(map[string]any{
					"product_type": ShopProductOpenAI, "category": ShopDeliveryManual, "listed": false,
				}).Error; err != nil {
					return err
				}
			}
			if err := tx.Table(table.name).Where("product_type IN ?", []string{"subscription", "subscription_preview"}).
				Updates(map[string]any{"product_type": ShopProductOpenAI, "category": ShopDeliveryManual}).Error; err != nil {
				return err
			}
			return tx.Table(table.name).Where("product_type = ?", "manual_digital").
				Updates(map[string]any{"product_type": ShopProductGemini, "category": ShopDeliveryManual}).Error
		}); err != nil {
			return err
		}
		if err := migrator.RenameColumn(table.model, "category", "delivery_method"); err != nil {
			return err
		}
	}
	return nil
}
