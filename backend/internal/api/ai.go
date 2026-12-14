package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/ai"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/channel"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
)

const maxRawAudioBytes = 3 << 20

func (s server) parseRequirement(c *gin.Context) {
	input, ok := readAIWorkspaceText(c)
	if !ok {
		return
	}
	parser, ok := s.workspaceModel(c, input.Provider)
	if !ok {
		return
	}
	requirement, err := parser.ParseRequirement(c.Request.Context(), input.Text)
	workspaceModelResult(c, input.Provider, requirement, err)
}

func (s server) routeWorkspace(c *gin.Context) {
	input, ok := readAIWorkspaceText(c)
	if !ok {
		return
	}
	parser, ok := s.workspaceModel(c, input.Provider)
	if !ok {
		return
	}
	router, ok := parser.(interface {
		RouteWorkspace(context.Context, string) (ai.WorkspaceRoute, error)
	})
	if !ok {
		aiWorkspaceResult(c, nil, ai.ErrUnavailable)
		return
	}
	route, err := router.RouteWorkspace(c.Request.Context(), input.Text)
	workspaceModelResult(c, input.Provider, route, err)
}

func (s server) chatWorkspace(c *gin.Context) {
	actor := principal(c)
	if !dealerAIAllowed(actor) {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	var input struct {
		Messages    []ai.ChatMessage         `json:"messages"`
		Provider    *ai.WorkspaceModelConfig `json:"provider,omitempty"`
		PageContext *aiPageContext           `json:"page_context,omitempty"`
	}
	if !decodeWithLimit(c, &input, 64<<10) {
		return
	}
	if len(input.Messages) == 0 || len(input.Messages) > 16 {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	for i := range input.Messages {
		role := strings.TrimSpace(input.Messages[i].Role)
		text := strings.TrimSpace(input.Messages[i].Content)
		if (role != "user" && role != "assistant") || text == "" || utf8.RuneCountInString(text) > 4000 {
			respond(c, http.StatusBadRequest, "invalid_request", nil)
			return
		}
		input.Messages[i].Role = role
		input.Messages[i].Content = text
	}
	if input.Messages[len(input.Messages)-1].Role != "user" {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	parser, ok := s.workspaceModel(c, input.Provider)
	if !ok {
		return
	}
	chatter, ok := parser.(interface {
		ChatWorkspace(context.Context, string, []ai.ChatMessage) (ai.ChatResponse, error)
	})
	if !ok {
		aiWorkspaceResult(c, nil, ai.ErrUnavailable)
		return
	}
	snapshot, err := s.buildDealerSnapshot(c.Request.Context(), actor)
	if err != nil {
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
		return
	}
	result, err := chatter.ChatWorkspace(c.Request.Context(), snapshot, input.Messages)
	workspaceModelResult(c, input.Provider, result, err)
}

func (s server) streamWorkspace(c *gin.Context) {
	actor := principal(c)
	kind := actor.Organization.Kind
	if !dealerAIAllowed(actor) && kind != data.Manufacturer && kind != data.Customer {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	var input struct {
		Messages    []ai.ChatMessage         `json:"messages"`
		Provider    *ai.WorkspaceModelConfig `json:"provider,omitempty"`
		PageContext *aiPageContext           `json:"page_context,omitempty"`
	}
	if !decodeWithLimit(c, &input, 64<<10) {
		return
	}
	if len(input.Messages) == 0 || len(input.Messages) > 16 {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	for i := range input.Messages {
		role := strings.TrimSpace(input.Messages[i].Role)
		text := strings.TrimSpace(input.Messages[i].Content)
		if (role != "user" && role != "assistant") || text == "" || utf8.RuneCountInString(text) > 4000 {
			respond(c, http.StatusBadRequest, "invalid_request", nil)
			return
		}
		input.Messages[i].Role = role
		input.Messages[i].Content = text
	}
	if input.Messages[len(input.Messages)-1].Role != "user" {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	parser, ok := s.workspaceModel(c, input.Provider)
	if !ok {
		return
	}
	streamer, ok := parser.(interface {
		StreamWorkspace(context.Context, string, []ai.ChatMessage, ai.ToolExecutor, ai.StreamCallbacks) error
		StreamWorkspaceWithConfig(context.Context, ai.AgentStreamConfig, []ai.ChatMessage, ai.ToolExecutor, ai.StreamCallbacks) error
	})
	if !ok {
		aiWorkspaceResult(c, nil, ai.ErrUnavailable)
		return
	}

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	writeEvent := func(event string, payload any) {
		raw, err := json.Marshal(payload)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, raw)
		c.Writer.Flush()
	}

	today := time.Now().In(chinaTime).Format(time.DateOnly)
	roleLabel := map[string]string{
		data.Reseller:     "代理商组织",
		data.Manufacturer: "软件厂商",
		data.Customer:     "企业客户",
	}[kind]
	actorHeader := fmt.Sprintf("日期：%s | %s：%s | 当前经办账号：%s", today, roleLabel, actor.Organization.Name, actor.Username)
	if input.PageContext != nil {
		var parts []string
		if t := strings.TrimSpace(input.PageContext.Title); t != "" {
			parts = append(parts, t)
		}
		if p := strings.TrimSpace(input.PageContext.Path); p != "" {
			parts = append(parts, p)
		}
		if pid := strings.TrimSpace(input.PageContext.ProjectID); pid != "" {
			parts = append(parts, "当前项目 #"+pid)
		}
		if oid := strings.TrimSpace(input.PageContext.OrderID); oid != "" {
			parts = append(parts, "当前订单 #"+oid)
		}
		if len(parts) > 0 {
			actorHeader += " | 当前所在网页：" + strings.Join(parts, " · ")
		}
	}
	emitAction := func(act any) {
		writeEvent("action", act)
	}

	cb := ai.StreamCallbacks{
		OnStatus: func(label string) {
			writeEvent("status", gin.H{"label": label})
		},
		OnRoute: func(route ai.WorkspaceRoute) {
			writeEvent("route", route)
		},
		OnRawRoute: func(raw json.RawMessage) {
			writeEvent("route", raw)
		},
		OnDelta: func(delta string) {
			writeEvent("delta", gin.H{"text": delta})
		},
		OnDone: func(links []string, model string) {
			writeEvent("done", gin.H{"links": links, "model": model})
		},
	}

	ctx := c.Request.Context()
	if input.Provider != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 85*time.Second)
		defer cancel()
	}
	var err error
	switch kind {
	case data.Reseller:
		err = streamer.StreamWorkspace(ctx, actorHeader, input.Messages,
			func(toolCtx context.Context, name string, args json.RawMessage) (string, string, string, error) {
				return s.executeDealerReadToolWithAction(toolCtx, actor, name, args, emitAction)
			},
			cb,
		)
	case data.Manufacturer:
		err = streamer.StreamWorkspaceWithConfig(ctx, ai.AgentStreamConfig{
			SystemPrompt: ai.VendorSystemPrompt(),
			ActorHeader:  actorHeader,
			Tools:        ai.VendorWorkspaceTools(),
			AllowedLinks: ai.VendorAllowedLinks(),
			RawRouteMode: true,
		}, input.Messages,
			func(toolCtx context.Context, name string, args json.RawMessage) (string, string, string, error) {
				return s.executeVendorReadToolWithAction(toolCtx, actor, name, args, emitAction)
			},
			cb,
		)
	case data.Customer:
		err = streamer.StreamWorkspaceWithConfig(ctx, ai.AgentStreamConfig{
			SystemPrompt: ai.CustomerSystemPrompt(),
			ActorHeader:  actorHeader,
			Tools:        ai.CustomerWorkspaceTools(),
			AllowedLinks: ai.CustomerAllowedLinks(),
			RawRouteMode: true,
		}, input.Messages,
			func(toolCtx context.Context, name string, args json.RawMessage) (string, string, string, error) {
				return s.executeCustomerReadToolWithAction(toolCtx, actor, name, args, emitAction)
			},
			cb,
		)
	}
	if err != nil {
		code := "model_response_error"
		if errors.Is(err, ai.ErrUnavailable) {
			code = "model_unavailable"
		}
		if input.Provider != nil {
			code = "custom_ai_" + strings.TrimPrefix(code, "model_")
		}
		writeEvent("error", gin.H{"code": code})
	}
}

func dealerAIAllowed(actor data.User) bool {
	return actor.Organization.Kind == data.Reseller && (actor.MemberRole == data.RoleOwner || actor.MemberRole == data.RoleConsultant)
}

// Both chat modes must apply the same member permissions before sending data to a model.
func (s server) buildDealerSnapshot(ctx context.Context, actor data.User) (string, error) {
	if !dealerAIAllowed(actor) {
		return "", channel.ErrForbidden
	}
	var b strings.Builder
	fmt.Fprintf(&b, "当前日期：%s | 代理商组织：%s（经办人：%s）\n", time.Now().In(chinaTime).Format(time.DateOnly), actor.Organization.Name, actor.Username)
	customers, err := s.toolQueryCustomers(ctx, actor, "", "", 0)
	if err != nil {
		return "", err
	}
	b.WriteString(customers + "\n")
	renewals, err := s.aiRenewals(ctx, actor, "", 25)
	if err != nil {
		return "", err
	}
	b.WriteString(renewals)
	if canAccessResellerFinance(actor) {
		overview, err := s.toolBusinessOverview(ctx, actor)
		if err != nil {
			return "", err
		}
		b.WriteString(overview)
	}
	projects, err := s.toolQueryProjects(ctx, actor, "", "")
	if err != nil {
		return "", err
	}
	b.WriteString(projects)
	return b.String(), nil
}

func fallbackDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "未填写"
	}
	return strings.TrimSpace(value)
}

func (s server) transcribeAudio(c *gin.Context) {
	kind := principal(c).Organization.Kind
	if kind != data.Reseller && kind != data.Manufacturer && kind != data.Customer {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	var input struct {
		Audio  string `json:"audio"`
		Format string `json:"format"`
	}
	if !decodeWithLimit(c, &input, 6<<20) {
		return
	}
	format := strings.ToLower(strings.TrimSpace(input.Format))
	cleaned := strings.TrimSpace(input.Audio)
	if format != "wav" || cleaned == "" {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil || len(raw) < 44 || len(raw) > maxRawAudioBytes ||
		!bytes.Equal(raw[:4], []byte("RIFF")) || !bytes.Equal(raw[8:12], []byte("WAVE")) {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	transcriber, ok := s.parser.(interface {
		TranscribeAudio(context.Context, string, string) (string, error)
	})
	if !ok {
		aiWorkspaceResult(c, nil, ai.ErrUnavailable)
		return
	}
	text, err := transcriber.TranscribeAudio(c.Request.Context(), cleaned, format)
	aiWorkspaceResult(c, gin.H{"text": text}, err)
}

type workspaceTextInput struct {
	Text     string                   `json:"text"`
	Provider *ai.WorkspaceModelConfig `json:"provider,omitempty"`
}

func readAIWorkspaceText(c *gin.Context) (workspaceTextInput, bool) {
	var input workspaceTextInput
	if !dealerAIAllowed(principal(c)) {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return input, false
	}
	if !decode(c, &input) {
		return input, false
	}
	input.Text = strings.TrimSpace(input.Text)
	if input.Text == "" || utf8.RuneCountInString(input.Text) > 2000 {
		respond(c, http.StatusBadRequest, "invalid_requirement", nil)
		return input, false
	}
	return input, true
}

func aiWorkspaceResult(c *gin.Context, result any, err error) {
	switch {
	case errors.Is(err, ai.ErrUnavailable):
		respond(c, http.StatusServiceUnavailable, "model_unavailable", nil)
	case err != nil:
		respond(c, http.StatusBadGateway, "model_response_error", nil)
	default:
		respond(c, http.StatusOK, "success", result)
	}
}
