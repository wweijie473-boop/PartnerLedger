package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type storefrontSettings struct {
	Title        string `json:"title"`
	Intro        string `json:"intro"`
	CatalogTitle string `json:"catalog_title"`
	Logo         string `json:"logo"`
	Cover        string `json:"cover"`
	Theme        string `json:"theme"`
	Layout       string `json:"layout"`
}

type storefrontRow struct {
	ManufacturerID uint64 `gorm:"primaryKey"`
	Draft          string
	Live           *string
}

func (storefrontRow) TableName() string { return "pl_retail_storefronts" }

type storefrontProfile struct {
	ID    uint64
	Name  string
	Draft []byte
	Live  []byte
}

type publicStorefront struct {
	ID       uint64             `json:"id,string"`
	Name     string             `json:"name"`
	Settings storefrontSettings `json:"settings"`
}

func findStorefront(db *gorm.DB, id uint64) (storefrontProfile, error) {
	var maker storefrontProfile
	err := db.Table("pl_organizations AS maker").
		Select("maker.id, maker.name, storefront.draft, storefront.live").
		Joins("LEFT JOIN pl_retail_storefronts AS storefront ON storefront.manufacturer_id = maker.id").
		Where("maker.kind = ? AND maker.id = ?", data.Manufacturer, id).Take(&maker).Error
	return maker, err
}

func (maker storefrontProfile) public() *publicStorefront {
	return &publicStorefront{ID: maker.ID, Name: maker.Name, Settings: storefrontContent(maker.Name, maker.Live)}
}

func storefrontContent(name string, saved []byte) storefrontSettings {
	settings := storefrontSettings{Title: name + "软件订购", CatalogTitle: "软件目录", Theme: "blue", Layout: "grid"}
	if len(saved) > 0 {
		_ = json.Unmarshal(saved, &settings)
	}
	return settings
}

var storefrontBrandPath = regexp.MustCompile(`^/brand/[a-zA-Z0-9_.-]+\.(png|webp|jpg|jpeg)$`)

func storefrontImage(value string) bool {
	if _, uploaded := mediaID(value); uploaded || value == "" || storefrontBrandPath.MatchString(value) {
		return true
	}
	if len(value) > 1000 {
		return false
	}
	image, err := url.Parse(value)
	return err == nil && image.Scheme == "https" && image.Hostname() != "" && image.User == nil &&
		!strings.ContainsAny(value, "\\\r\n\t")
}

func (settings *storefrontSettings) validate() bool {
	settings.Title = strings.TrimSpace(settings.Title)
	settings.Intro = strings.TrimSpace(settings.Intro)
	settings.CatalogTitle = strings.TrimSpace(settings.CatalogTitle)
	settings.Logo = strings.TrimSpace(settings.Logo)
	settings.Cover = strings.TrimSpace(settings.Cover)
	return settings.Title != "" && utf8.RuneCountInString(settings.Title) <= 60 &&
		utf8.RuneCountInString(settings.Intro) <= 300 &&
		settings.CatalogTitle != "" && utf8.RuneCountInString(settings.CatalogTitle) <= 30 &&
		storefrontImage(settings.Logo) && storefrontImage(settings.Cover) &&
		(settings.Theme == "blue" || settings.Theme == "green" || settings.Theme == "amber" || settings.Theme == "ink") &&
		(settings.Layout == "grid" || settings.Layout == "list")
}

func (s server) retailShowroom(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		retailRespond(c, nil, gorm.ErrRecordNotFound)
		return
	}
	db := s.db.WithContext(c.Request.Context())
	maker, err := findStorefront(db, id)
	if err == nil && len(maker.Live) == 0 {
		err = gorm.ErrRecordNotFound
	}
	if err != nil {
		retailRespond(c, nil, err)
		return
	}
	retailOfferPage(c, publishedOffers(db).Where("maker.id = ?", maker.ID), maker.public())
}

func promotableManufacturers(db *gorm.DB) *gorm.DB {
	return db.Table("pl_organizations AS maker").Where("maker.kind = ?", data.Manufacturer).
		Where(`(EXISTS (SELECT 1 FROM pl_retail_storefronts WHERE manufacturer_id = maker.id AND live IS NOT NULL)
			OR EXISTS (SELECT 1 FROM pl_products AS product JOIN pl_retail_offers AS offer ON offer.product_id = product.id
				WHERE product.manufacturer_id = maker.id AND product.published = TRUE AND offer.active = TRUE))`)
}

func (s server) retailPromotionMakers(c *gin.Context) {
	if principal(c).Organization.Kind != data.Reseller {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	items := make([]data.Organization, 0)
	err := promotableManufacturers(s.db.WithContext(c.Request.Context())).
		Select("maker.id, maker.name, maker.kind").Order("maker.name, maker.id").Scan(&items).Error
	retailRespond(c, gin.H{"items": items}, err)
}

func (s server) getManufacturerStorefront(c *gin.Context) {
	id := principal(c).OrganizationID
	db := s.db.WithContext(c.Request.Context())
	maker, err := findStorefront(db, id)
	if err != nil {
		retailRespond(c, nil, err)
		return
	}
	items := make([]offerCard, 0)
	err = marketplaceProducts(db).Select(offerFields).Where("maker.id = ?", id).Order("product.id").Limit(12).Scan(&items).Error
	retailRespond(c, gin.H{"id": strconv.FormatUint(id, 10), "name": maker.Name,
		"settings": storefrontContent(maker.Name, maker.Draft), "published": len(maker.Live) > 0, "items": items}, err)
}

func (s server) saveManufacturerStorefront(c *gin.Context) {
	var input struct {
		Settings storefrontSettings `json:"settings"`
		Publish  bool               `json:"publish"`
	}
	if !decode(c, &input) {
		return
	}
	if !input.Settings.validate() {
		respond(c, http.StatusBadRequest, "invalid_storefront", nil)
		return
	}
	var uploads []string
	for _, value := range []string{input.Settings.Logo, input.Settings.Cover} {
		if _, uploaded := mediaID(value); uploaded {
			uploads = append(uploads, value)
		}
	}
	if !s.validateOwnedMedia(c, uploads...) {
		return
	}
	content, err := json.Marshal(input.Settings)
	if err != nil {
		retailRespond(c, nil, err)
		return
	}
	document := string(content)
	row := storefrontRow{ManufacturerID: principal(c).OrganizationID, Draft: document}
	fields := []string{"draft"}
	if input.Publish {
		row.Live = &document
		fields = append(fields, "live")
	}
	err = s.db.WithContext(c.Request.Context()).Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns(fields)}).
		Create(&row).Error
	retailRespond(c, gin.H{"settings": input.Settings}, err)
}
