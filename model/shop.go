package model

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	ShopProductOpenAI  = "openai"
	ShopProductGemini  = "gemini"
	ShopDeliveryManual = "manual"
	ShopMaxPriceMinor  = 100_000_000
	shopMaxStock       = 100_000
)

type shopProductPolicy struct {
	MaxVariants    int
	RequiresRegion bool
	Version        int
}

var shopProductTypes = map[string]shopProductPolicy{
	ShopProductOpenAI: {MaxVariants: 16, RequiresRegion: true, Version: 1},
	ShopProductGemini: {MaxVariants: 1, Version: 1},
}

var (
	ErrShopInput              = errors.New("invalid shop input")
	ErrShopUnavailable        = errors.New("shop offer unavailable")
	ErrShopPriceChange        = errors.New("shop price changed")
	ErrShopStock              = errors.New("shop stock unavailable")
	ErrShopConflict           = errors.New("shop state conflict")
	ErrShopPayment            = errors.New("shop payment mismatch")
	ErrShopSessionUnavailable = errors.New("shop order session unavailable")
	ErrShopRegion             = errors.New("missing shop region")
)

type ShopProduct struct {
	Id             int           `json:"id"`
	ProductType    string        `json:"product_type" gorm:"type:varchar(32);not null"`
	DeliveryMethod string        `json:"delivery_method" gorm:"type:varchar(40);not null"`
	Name           string        `json:"name" gorm:"type:varchar(100);not null"`
	Description    string        `json:"description" gorm:"type:text;not null"`
	Listed         bool          `json:"listed" gorm:"index;not null"`
	Variants       []ShopVariant `json:"variants" gorm:"foreignKey:ProductId"`
}

type ShopVariant struct {
	Id         int    `json:"id"`
	ProductId  int    `json:"-" gorm:"index;not null"`
	Label      string `json:"label" gorm:"type:varchar(80);not null"`
	PriceMinor int64  `json:"price_minor" gorm:"not null"`
	// Nil stock is supplied on demand. Finite stock counts unsold units,
	// including any still-active checkout holds.
	Stock   *int `json:"stock"`
	Enabled bool `json:"enabled" gorm:"not null"`
	SoldOut bool `json:"sold_out" gorm:"-"`
}

type ShopProductInput struct {
	ProductType    string             `json:"product_type"`
	DeliveryMethod string             `json:"delivery_method"`
	Name           string             `json:"name"`
	Description    string             `json:"description"`
	Listed         bool               `json:"listed"`
	Variants       []ShopVariantInput `json:"variants"`
}

type ShopVariantInput struct {
	Id            int    `json:"id"`
	Label         string `json:"label"`
	PriceMinor    int64  `json:"price_minor"`
	Stock         *int   `json:"stock"`
	ChangeStock   bool   `json:"change_stock"`
	ExpectedStock *int   `json:"expected_stock"`
	Enabled       bool   `json:"enabled"`
}

func validateShopProduct(input *ShopProductInput) error {
	policy, ok := shopProductTypes[input.ProductType]
	if !ok || input.DeliveryMethod != ShopDeliveryManual ||
		len(input.Variants) == 0 || len(input.Variants) > policy.MaxVariants {
		return ErrShopInput
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 100 ||
		utf8.RuneCountInString(input.Description) > 2_000 {
		return ErrShopInput
	}
	labels := make(map[string]bool, len(input.Variants))
	ids := make(map[int]bool, len(input.Variants))
	for i := range input.Variants {
		variant := &input.Variants[i]
		variant.Label = strings.TrimSpace(variant.Label)
		if variant.Id < 0 || (variant.Id > 0 && ids[variant.Id]) ||
			utf8.RuneCountInString(variant.Label) > 80 || variant.PriceMinor < 1 || variant.PriceMinor > ShopMaxPriceMinor ||
			(variant.Stock != nil && (*variant.Stock < 0 || *variant.Stock > shopMaxStock)) {
			return ErrShopInput
		}
		if policy.RequiresRegion && variant.Label == "" {
			return ErrShopRegion
		}
		label := strings.ToLower(variant.Label)
		if labels[label] {
			return ErrShopInput
		}
		labels[label] = true
		ids[variant.Id] = true
	}
	return nil
}

// SaveShopProduct saves pricing and product details. Existing products' listing
// status is set separately. Variant IDs are retained for order reservations.
func SaveShopProduct(ctx context.Context, id int, input ShopProductInput) (*ShopProduct, error) {
	if err := validateShopProduct(&input); err != nil {
		return nil, err
	}
	product := ShopProduct{
		Id: id, ProductType: input.ProductType, DeliveryMethod: input.DeliveryMethod, Name: input.Name,
		Description: input.Description, Listed: input.Listed,
		Variants: make([]ShopVariant, 0, len(input.Variants)),
	}
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing []ShopVariant
		if id == 0 {
			if err := tx.Omit("Variants").Create(&product).Error; err != nil {
				return err
			}
		} else {
			var previous ShopProduct
			if err := lockForUpdate(tx).First(&previous, id).Error; err != nil {
				return err
			}
			if previous.ProductType != product.ProductType {
				return ErrShopInput
			}
			product.Listed = previous.Listed
			if err := lockForUpdate(tx).Where("product_id = ?", id).Order("id ASC").Find(&existing).Error; err != nil {
				return err
			}
			if err := tx.Model(&product).Select("DeliveryMethod", "Name", "Description").Updates(&product).Error; err != nil {
				return err
			}
		}

		byID := make(map[int]ShopVariant, len(existing))
		for _, variant := range existing {
			byID[variant.Id] = variant
		}
		for _, item := range input.Variants {
			variant := ShopVariant{
				Id: item.Id, ProductId: product.Id, Label: item.Label,
				PriceMinor: item.PriceMinor, Stock: item.Stock, Enabled: item.Enabled,
			}
			if variant.Id == 0 {
				if err := tx.Create(&variant).Error; err != nil {
					return err
				}
			} else {
				prior, ok := byID[variant.Id]
				if !ok {
					return ErrShopInput
				}
				delete(byID, variant.Id)
				if !item.ChangeStock {
					variant.Stock = prior.Stock
				} else {
					if (item.ExpectedStock == nil) != (prior.Stock == nil) ||
						(item.ExpectedStock != nil && *item.ExpectedStock != *prior.Stock) {
						return ErrShopConflict
					}
					if variant.Stock != nil {
						held, err := shopReservationCount(tx, variant.Id, common.GetTimestamp())
						if err != nil {
							return err
						}
						if int64(*variant.Stock) < held {
							return ErrShopStock
						}
					}
				}
				if err := tx.Model(&variant).Select("Label", "PriceMinor", "Stock", "Enabled").Updates(&variant).Error; err != nil {
					return err
				}
			}
			product.Variants = append(product.Variants, variant)
		}

		// Disable saved specifications without invalidating existing orders.
		if len(byID) != 0 {
			return ErrShopInput
		}
		return nil
	})
	return &product, err
}

func SetShopProductListing(ctx context.Context, id int, listed bool) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var product ShopProduct
		if err := lockForUpdate(tx).First(&product, id).Error; err != nil {
			return err
		}
		if product.Listed == listed {
			return nil
		}
		if listed {
			policy, ok := shopProductTypes[product.ProductType]
			if !ok || product.DeliveryMethod != ShopDeliveryManual {
				return ErrShopInput
			}
			if policy.RequiresRegion {
				var incomplete int64
				if err := tx.Model(&ShopVariant{}).
					Where("product_id = ? AND label = ?", id, "").Count(&incomplete).Error; err != nil {
					return err
				}
				if incomplete > 0 {
					return ErrShopRegion
				}
			}
		}
		return tx.Model(&product).Update("listed", listed).Error
	})
}

func ListShopProducts(ctx context.Context, public bool, productType string, page *common.PageInfo) ([]ShopProduct, int64, error) {
	db := DB.WithContext(ctx).Model(&ShopProduct{})
	if public {
		db = db.Where("listed = ? AND product_type IN ? AND delivery_method = ?",
			true, slices.Sorted(maps.Keys(shopProductTypes)), ShopDeliveryManual)
	}
	if productType != "" {
		if _, ok := shopProductTypes[productType]; !ok {
			return nil, 0, ErrShopInput
		}
		db = db.Where("product_type = ?", productType)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	preload := func(v *gorm.DB) *gorm.DB {
		v = v.Order("id ASC")
		if public {
			v = v.Where("enabled = ?", true)
		}
		return v
	}
	products := make([]ShopProduct, 0)
	err := db.Preload("Variants", preload).Order("id ASC").
		Limit(page.GetPageSize()).Offset(page.GetStartIdx()).Find(&products).Error
	if err != nil {
		return nil, 0, err
	}
	var finiteIDs []int
	for _, product := range products {
		for _, variant := range product.Variants {
			if variant.Stock != nil {
				finiteIDs = append(finiteIDs, variant.Id)
			}
		}
	}
	if public && len(finiteIDs) > 0 {
		var counts []struct {
			VariantId int
			Held      int64
		}
		if err := shopActiveReservations(DB.WithContext(ctx), common.GetTimestamp()).
			Where("variant_id IN ?", finiteIDs).
			Select("variant_id, COUNT(*) AS held").Group("variant_id").Find(&counts).Error; err != nil {
			return nil, 0, err
		}
		held := make(map[int]int64, len(counts))
		for _, count := range counts {
			held[count.VariantId] = count.Held
		}
		for i := range products {
			for j := range products[i].Variants {
				variant := &products[i].Variants[j]
				if variant.Stock != nil {
					variant.SoldOut = int64(*variant.Stock) <= held[variant.Id]
					variant.Stock = nil
				}
			}
		}
	}
	return products, total, nil
}
