package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const workspaceEventsChannel = "partnerledger:workspace:events"

type workspaceEvent struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Summary     string   `json:"summary"`
	SourceOrgID uint64   `json:"source_org_id,string"`
	OrgIDs      []uint64 `json:"org_ids"`
	Timestamp   int64    `json:"ts"`
}

type eventHub struct {
	mu          sync.RWMutex
	subscribers map[uint64]map[chan workspaceEvent]struct{}
	redisOnce   sync.Once
}

func newEventHub() *eventHub {
	return &eventHub{
		subscribers: make(map[uint64]map[chan workspaceEvent]struct{}),
	}
}

func (h *eventHub) ensureRedisBridge(cache *redis.Client) {
	if h == nil || cache == nil {
		return
	}
	h.redisOnce.Do(func() {
		go func() {
			for {
				pubsub := cache.Subscribe(context.Background(), workspaceEventsChannel)
				ch := pubsub.Channel()
				for msg := range ch {
					var ev workspaceEvent
					if json.Unmarshal([]byte(msg.Payload), &ev) == nil {
						h.broadcastLocal(ev)
					}
				}
				_ = pubsub.Close()
				time.Sleep(2 * time.Second)
			}
		}()
	})
}

func (h *eventHub) subscribe(orgID uint64) (chan workspaceEvent, func()) {
	ch := make(chan workspaceEvent, 16)
	h.mu.Lock()
	if h.subscribers[orgID] == nil {
		h.subscribers[orgID] = make(map[chan workspaceEvent]struct{})
	}
	h.subscribers[orgID][ch] = struct{}{}
	h.mu.Unlock()

	return ch, func() {
		h.mu.Lock()
		if subs := h.subscribers[orgID]; subs != nil {
			delete(subs, ch)
			if len(subs) == 0 {
				delete(h.subscribers, orgID)
			}
		}
		h.mu.Unlock()
	}
}

func (h *eventHub) broadcastLocal(ev workspaceEvent) {
	if h == nil {
		return
	}
	seen := make(map[uint64]bool, len(ev.OrgIDs))
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, orgID := range ev.OrgIDs {
		if orgID == 0 || seen[orgID] {
			continue
		}
		seen[orgID] = true
		for ch := range h.subscribers[orgID] {
			select {
			case ch <- ev:
			default:
			}
		}
	}
}

func (s server) publishWorkspaceEvent(ctx context.Context, orgIDs []uint64, sourceOrgID uint64, kind, summary string) {
	if s.events == nil {
		return
	}
	unique := make([]uint64, 0, len(orgIDs))
	seen := make(map[uint64]bool, len(orgIDs))
	for _, id := range orgIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return
	}
	now := time.Now().UTC()
	ev := workspaceEvent{
		ID:          fmt.Sprintf("%d-%d", now.UnixNano(), sourceOrgID),
		Kind:        kind,
		Summary:     summary,
		SourceOrgID: sourceOrgID,
		OrgIDs:      unique,
		Timestamp:   now.UnixMilli(),
	}
	if s.cache != nil {
		if raw, err := json.Marshal(ev); err == nil {
			pubCtx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
			err = s.cache.Publish(pubCtx, workspaceEventsChannel, raw).Err()
			cancel()
			if err == nil {
				return
			}
		}
	}
	s.events.broadcastLocal(ev)
}

func (s server) notifyProjectParties(ctx context.Context, projectID, sourceOrgID uint64, summary string) {
	if s.db == nil || projectID == 0 {
		return
	}
	var row struct {
		CustomerID     uint64
		ResellerID     uint64
		ManufacturerID uint64
	}
	if err := s.db.WithContext(ctx).Raw(
		"SELECT customer_id, reseller_id, COALESCE(manufacturer_id, 0) AS manufacturer_id FROM pl_channel_projects WHERE id = ?",
		projectID,
	).Scan(&row).Error; err == nil {
		s.publishWorkspaceEvent(ctx, []uint64{row.CustomerID, row.ResellerID, row.ManufacturerID}, sourceOrgID, "project", summary)
	}
}

func (s server) streamWorkspaceEvents(c *gin.Context) {
	if s.events == nil {
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
		return
	}
	s.events.ensureRedisBridge(s.cache)
	actor := principal(c)
	sub, unsubscribe := s.events.subscribe(actor.OrganizationID)
	defer unsubscribe()

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	_, _ = fmt.Fprintf(c.Writer, "event: connected\ndata: {\"org_id\":\"%d\"}\n\n", actor.OrganizationID)
	c.Writer.Flush()

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = fmt.Fprint(c.Writer, ": ping\n\n")
			c.Writer.Flush()
		case ev := <-sub:
			payload := gin.H{
				"id":            ev.ID,
				"kind":          ev.Kind,
				"summary":       ev.Summary,
				"source_org_id": fmt.Sprintf("%d", ev.SourceOrgID),
				"cross_org":     ev.SourceOrgID != 0 && ev.SourceOrgID != actor.OrganizationID,
				"ts":            ev.Timestamp,
			}
			if raw, err := json.Marshal(payload); err == nil {
				_, _ = fmt.Fprintf(c.Writer, "event: update\ndata: %s\n\n", raw)
				c.Writer.Flush()
			}
		}
	}
}
