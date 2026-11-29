package api

import (
	"context"
	"encoding/base64"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/ai"
)

const maxAttachmentBytes = 4 << 20

func (s server) extractAttachment(c *gin.Context) {
	var input struct {
		Filename string `json:"filename"`
		MimeType string `json:"mime_type"`
		Data     string `json:"data"`
	}
	if !decodeWithLimit(c, &input, 6<<20) {
		return
	}
	name := strings.TrimSpace(input.Filename)
	if name == "" || utf8.RuneCountInString(name) > 160 || strings.TrimSpace(input.Data) == "" {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(input.Data))
	if err != nil || len(raw) == 0 || len(raw) > maxAttachmentBytes {
		respond(c, http.StatusBadRequest, "invalid_attachment", nil)
		return
	}

	ext := strings.ToLower(filepath.Ext(name))
	mime := strings.ToLower(strings.TrimSpace(input.MimeType))
	isImage := ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" ||
		strings.HasPrefix(mime, "image/")

	if isImage {
		if mime == "" || !strings.HasPrefix(mime, "image/") {
			switch ext {
			case ".png":
				mime = "image/png"
			case ".webp":
				mime = "image/webp"
			default:
				mime = "image/jpeg"
			}
		}
		extractor, ok := s.parser.(interface {
			ExtractImageText(context.Context, string, string) (string, error)
		})
		if !ok {
			aiWorkspaceResult(c, nil, ai.ErrUnavailable)
			return
		}
		text, err := extractor.ExtractImageText(c.Request.Context(), mime, base64.StdEncoding.EncodeToString(raw))
		if err != nil {
			aiWorkspaceResult(c, nil, err)
			return
		}
		respond(c, http.StatusOK, "success", gin.H{
			"filename": name,
			"kind":     "image",
			"text":     text,
		})
		return
	}

	text, err := ai.ExtractDocumentBytes(name, raw)
	if err != nil {
		respond(c, http.StatusBadRequest, "unsupported_attachment", nil)
		return
	}
	respond(c, http.StatusOK, "success", gin.H{
		"filename": name,
		"kind":     "document",
		"text":     text,
	})
}
