package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/media"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const mediaPrefix = "/api/media/"
const mediaQuota = 100 << 20

var errMediaQuota = errors.New("manufacturer media quota")

type manufacturerMedia struct {
	ID             string
	ManufacturerID uint64
	ContentType    string
	Bytes          int64
}

func (manufacturerMedia) TableName() string { return "pl_manufacturer_media" }

func mediaID(value string) (string, bool) {
	id, prefixed := strings.CutPrefix(value, mediaPrefix)
	return id, prefixed && retailCode.MatchString(id)
}

func (asset manufacturerMedia) key(variant string) string {
	return "manufacturers/" + strconv.FormatUint(asset.ManufacturerID, 10) + "/" + asset.ID + "/" + variant
}

func (s server) uploadMedia(c *gin.Context) {
	if s.media == nil {
		respond(c, http.StatusServiceUnavailable, "media_unavailable", nil)
		return
	}
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		respond(c, http.StatusTooManyRequests, "media_busy", nil)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, media.MaxUpload))
	if err != nil {
		respond(c, http.StatusBadRequest, "invalid_media", nil)
		return
	}
	images, err := media.Prepare(raw)
	if err != nil {
		respond(c, http.StatusBadRequest, "invalid_media", nil)
		return
	}
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		retailRespond(c, nil, err)
		return
	}
	asset := manufacturerMedia{ID: hex.EncodeToString(key[:]), ManufacturerID: principal(c).OrganizationID,
		ContentType: images.ContentType, Bytes: int64(len(images.Full) + len(images.Thumb))}
	ctx := c.Request.Context()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var owner data.Organization
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&owner, asset.ManufacturerID).Error; err != nil {
			return err
		}
		var used int64
		if err := tx.Model(&manufacturerMedia{}).Select("COALESCE(SUM(bytes), 0)").
			Where("manufacturer_id = ?", asset.ManufacturerID).Scan(&used).Error; err != nil {
			return err
		}
		if used+asset.Bytes > mediaQuota {
			return errMediaQuota
		}
		if err := tx.Create(&asset).Error; err != nil {
			return err
		}
		if err := s.media.Put(ctx, asset.key("full"), images.ContentType, images.Full); err != nil {
			return err
		}
		return s.media.Put(ctx, asset.key("thumb"), images.ContentType, images.Thumb)
	})
	if errors.Is(err, errMediaQuota) {
		respond(c, http.StatusConflict, "media_quota", nil)
		return
	}
	if err != nil {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		s.media.Delete(cleanup, asset.key("full"))
		s.media.Delete(cleanup, asset.key("thumb"))
	}
	retailRespond(c, gin.H{"url": mediaPrefix + asset.ID}, err)
}

func (s server) previewMedia(c *gin.Context) {
	query := s.db.WithContext(c.Request.Context()).Where("manufacturer_id = ?", principal(c).OrganizationID)
	s.serveMedia(c, query, false)
}

func (s server) publicMedia(c *gin.Context) {
	query := s.db.WithContext(c.Request.Context()).Where(`
		(EXISTS (SELECT 1 FROM pl_retail_storefronts AS store
			WHERE store.manufacturer_id = pl_manufacturer_media.manufacturer_id AND
				JSON_SEARCH(store.live, 'one', CONCAT('/api/media/', pl_manufacturer_media.id), NULL, '$.logo', '$.cover') IS NOT NULL)
		OR EXISTS (SELECT 1 FROM pl_products AS product
			JOIN pl_retail_offers AS offer ON offer.product_id = product.id AND offer.active = TRUE
			WHERE product.manufacturer_id = pl_manufacturer_media.manufacturer_id AND product.published = TRUE AND
				JSON_SEARCH(product.media, 'one', CONCAT('/api/media/', pl_manufacturer_media.id), NULL, '$.icon', '$.cover', '$.gallery[*].url') IS NOT NULL))`)
	s.serveMedia(c, query, true)
}

func (s server) serveMedia(c *gin.Context, query *gorm.DB, public bool) {
	c.Header("Cache-Control", "private, no-store")
	if !retailCode.MatchString(c.Param("id")) {
		retailRespond(c, nil, gorm.ErrRecordNotFound)
		return
	}
	var asset manufacturerMedia
	if err := query.Where("id = ?", c.Param("id")).Take(&asset).Error; err != nil {
		retailRespond(c, nil, err)
		return
	}
	if s.media == nil {
		respond(c, http.StatusServiceUnavailable, "media_unavailable", nil)
		return
	}
	variant := "full"
	if c.Query("size") == "thumb" {
		variant = "thumb"
	}
	tag := "\"" + asset.ID + "-" + variant + "\""
	if public {
		c.Header("Cache-Control", "public, no-cache")
		c.Header("ETag", tag)
		if c.GetHeader("If-None-Match") == tag {
			c.Status(http.StatusNotModified)
			return
		}
	}
	body, size, err := s.media.Get(c.Request.Context(), asset.key(variant))
	if err != nil {
		c.Header("Cache-Control", "private, no-store")
		respond(c, http.StatusServiceUnavailable, "media_unavailable", nil)
		return
	}
	defer body.Close()
	c.DataFromReader(http.StatusOK, size, asset.ContentType, body, map[string]string{"X-Content-Type-Options": "nosniff"})
}

func ownedMedia(db *gorm.DB, manufacturer uint64, urls ...string) (bool, error) {
	ids := make(map[string]struct{})
	for _, value := range urls {
		if value == "" {
			continue
		}
		id, ok := mediaID(value)
		if !ok {
			return false, nil
		}
		ids[id] = struct{}{}
	}
	if len(ids) == 0 {
		return true, nil
	}
	keys := make([]string, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	var found int64
	err := db.Model(&manufacturerMedia{}).Where("manufacturer_id = ? AND id IN ?", manufacturer, keys).Count(&found).Error
	return found == int64(len(keys)), err
}

func (s server) validProductMedia(c *gin.Context, content *data.ProductMedia) bool {
	if content == nil {
		return true
	}
	if len(content.Gallery) > 6 {
		respond(c, http.StatusBadRequest, "invalid_media", nil)
		return false
	}
	urls := []string{content.Icon, content.Cover}
	for i := range content.Gallery {
		photo := &content.Gallery[i]
		photo.Caption = strings.TrimSpace(photo.Caption)
		if photo.URL == "" || utf8.RuneCountInString(photo.Caption) > 160 {
			respond(c, http.StatusBadRequest, "invalid_media", nil)
			return false
		}
		urls = append(urls, photo.URL)
	}
	return s.validateOwnedMedia(c, urls...)
}

func (s server) validateOwnedMedia(c *gin.Context, urls ...string) bool {
	ok, err := ownedMedia(s.db.WithContext(c.Request.Context()), principal(c).OrganizationID, urls...)
	if err != nil {
		retailRespond(c, nil, err)
		return false
	}
	if !ok {
		respond(c, http.StatusBadRequest, "invalid_media_reference", nil)
	}
	return ok
}
