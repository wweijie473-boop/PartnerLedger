package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func marketplaceProducts(db *gorm.DB) *gorm.DB {
	return db.Table("pl_products AS product").
		Joins("JOIN pl_organizations AS maker ON maker.id = product.manufacturer_id").
		Joins("LEFT JOIN pl_retail_offers AS offer ON offer.product_id = product.id AND offer.active = TRUE").
		Where("product.published = ?", true)
}

func (s server) retailMarketplace(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	db := s.db.WithContext(c.Request.Context())
	query := marketplaceProducts(db)

	var storefront *publicStorefront
	code, vendor := c.Query("code"), c.Query("vendor")
	if code != "" || vendor != "" {
		makerID, err := strconv.ParseUint(vendor, 10, 64)
		if code != "" {
			if vendor != "" || !retailCode.MatchString(code) {
				retailRespond(c, nil, gorm.ErrRecordNotFound)
				return
			}
			var promotion retailPromotion
			if err := db.Where("code = ?", code).Take(&promotion).Error; err != nil {
				retailRespond(c, nil, err)
				return
			}
			makerID = promotion.ManufacturerID
		} else if err != nil || makerID == 0 {
			retailRespond(c, nil, gorm.ErrRecordNotFound)
			return
		}
		maker, err := findStorefront(db, makerID)
		if err != nil {
			retailRespond(c, nil, err)
			return
		}
		storefront = maker.public()
		query = query.Where("maker.id = ?", makerID)
	}
	if product := c.Query("product"); product != "" {
		id, err := strconv.ParseUint(product, 10, 64)
		if err != nil || id == 0 {
			respond(c, http.StatusBadRequest, "invalid_request", nil)
			return
		}
		query = query.Where("product.id = ?", id)
	}
	retailOfferPage(c, query, storefront)
}
