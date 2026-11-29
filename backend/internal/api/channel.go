package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/channel"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
)

func (s server) channelLinks(c *gin.Context) {
	items, err := s.channel.Links(c.Request.Context(), principal(c))
	channelResult(c, http.StatusOK, gin.H{"items": items}, err)
}

func (s server) listChannelProjects(c *gin.Context) {
	limit, limitErr := strconv.Atoi(c.DefaultQuery("limit", "50"))
	after, afterErr := strconv.ParseUint(c.DefaultQuery("after", "0"), 10, 64)
	if limitErr != nil || afterErr != nil || limit < 1 || limit > 100 {
		respond(c, http.StatusBadRequest, "invalid_pagination", nil)
		return
	}
	actor := principal(c)
	page, err := s.channel.List(c.Request.Context(), actor, after, limit)
	if err == nil {
		for i := range page.Items {
			redactProjectView(actor, &page.Items[i])
		}
	}
	channelResult(c, http.StatusOK, page, err)
}

func (s server) projectWorkspace(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil {
		channelResult(c, http.StatusOK, nil, channel.ErrInvalid)
		return
	}
	page, err := s.channel.Workspace(c.Request.Context(), principal(c), channel.ProjectWorkspaceQuery{
		Scope: c.DefaultQuery("scope", "all"), Stage: c.Query("stage"), Search: c.Query("q"),
		After: c.Query("after"), Limit: limit,
	})
	channelResult(c, http.StatusOK, page, err)
}

func (s server) createChannelProject(c *gin.Context) {
	actor := principal(c)
	if actor.Organization.Kind == data.Reseller && actor.EffectiveRole() == data.RoleEngineer {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	var input channel.CreateInput
	if !decode(c, &input) {
		return
	}
	view, err := s.channel.Create(c.Request.Context(), actor, input)
	if err == nil {
		redactProjectView(actor, &view)
		if pid, parseErr := strconv.ParseUint(view.ID, 10, 64); parseErr == nil {
			s.notifyProjectParties(c.Request.Context(), pid, actor.OrganizationID, "收到新的采购协作项目立项")
		}
	}
	channelResult(c, http.StatusCreated, view, err)
}

func (s server) getChannelProject(c *gin.Context) {
	id, ok := channelResourceID(c)
	if !ok {
		return
	}
	actor := principal(c)
	view, err := s.channel.Get(c.Request.Context(), actor, id)
	if err == nil {
		redactProjectView(actor, &view)
	}
	channelResult(c, http.StatusOK, view, err)
}

func (s server) listProjectOpportunities(c *gin.Context) {
	id, ok := channelResourceID(c)
	if !ok {
		return
	}
	before, beforeErr := strconv.ParseUint(c.DefaultQuery("before", "0"), 10, 64)
	limit, limitErr := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if beforeErr != nil || limitErr != nil {
		channelResult(c, http.StatusOK, nil, channel.ErrInvalid)
		return
	}
	page, err := s.channel.ProjectOpportunities(c.Request.Context(), principal(c), id, before, limit)
	channelResult(c, http.StatusOK, page, err)
}

func (s server) actOnChannelProject(c *gin.Context) {
	id, ok := channelResourceID(c)
	if !ok {
		return
	}
	actor := principal(c)
	action := c.Param("action")
	if !canResellerPerformProjectAction(actor, action) {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	var input channel.ActionInput
	limit := int64(16 << 10)
	if action == "channelQuote" || action == "salesQuote" {
		limit = 256 << 10
	}
	if !decodeWithLimit(c, &input, limit) {
		return
	}
	view, err := s.channel.Act(c.Request.Context(), actor, id, action, input)
	if err == nil {
		redactProjectView(actor, &view)
		actionSummary := map[string]string{
			"submitInquiry": "代理商已提交新的渠道询价单",
			"channelQuote":  "软件厂商已发送新的渠道底价方案",
			"salesQuote":    "代理商已发送新的对客采购方案",
			"confirmSales":  "企业客户已确认采购方案",
			"placeOrder":    "代理商已正式下达采购订单",
			"supply":        "软件厂商已完成授权供货登记",
			"implement":     "代理商已提交实施交付验收申请",
			"rectify":       "企业客户已提交验收整改意见",
			"accept":        "企业客户已完成项目正式验收",
		}[action]
		if actionSummary == "" {
			actionSummary = "采购协作项目状态已更新"
		}
		s.notifyProjectParties(c.Request.Context(), id, actor.OrganizationID, actionSummary)
	}
	channelResult(c, http.StatusOK, view, err)
}

func (s server) latestInquiryDraft(c *gin.Context) {
	id, ok := channelResourceID(c)
	if !ok {
		return
	}
	draft, err := s.channel.LatestInquiryDraft(c.Request.Context(), principal(c), id)
	channelResult(c, http.StatusOK, draft, err)
}

func (s server) createInquiryDraft(c *gin.Context) {
	id, ok := channelResourceID(c)
	if !ok {
		return
	}
	actor := principal(c)
	if actor.Organization.Kind == data.Reseller && actor.EffectiveRole() == data.RoleEngineer {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	var input channel.InquiryDraftInput
	if !decodeWithLimit(c, &input, 40<<10) {
		return
	}
	draft, err := s.channel.CreateInquiryDraft(c.Request.Context(), actor, id, input)
	channelResult(c, http.StatusCreated, draft, err)
}

func channelResourceID(c *gin.Context) (uint64, bool) {
	value := c.Param("id")
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 || value != strconv.FormatUint(id, 10) {
		respond(c, http.StatusNotFound, "not_found", nil)
		return 0, false
	}
	return id, true
}

func channelResult(c *gin.Context, status int, result any, err error) {
	switch {
	case err == nil:
		respond(c, status, "success", result)
	case errors.Is(err, channel.ErrInvalid), errors.Is(err, channel.ErrLinkRequired):
		respond(c, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, channel.ErrForbidden):
		respond(c, http.StatusForbidden, "forbidden", nil)
	case errors.Is(err, channel.ErrNotFound):
		respond(c, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, channel.ErrTransition), errors.Is(err, channel.ErrRevision), errors.Is(err, channel.ErrIdempotency),
		errors.Is(err, channel.ErrDuplicateOpportunity), errors.Is(err, channel.ErrQuoteExpired):
		respond(c, http.StatusConflict, err.Error(), nil)
	default:
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
	}
}
