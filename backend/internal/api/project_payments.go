package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s server) getProjectPayments(c *gin.Context) {
	id, ok := channelResourceID(c)
	if !ok {
		return
	}
	c.Header("Cache-Control", "no-store")
	items, err := s.channel.ProjectPayments(c.Request.Context(), principal(c), id)
	channelResult(c, http.StatusOK, gin.H{"items": items}, err)
}

func (s server) actOnProjectPayment(c *gin.Context) {
	id, ok := channelResourceID(c)
	if !ok {
		return
	}
	var body struct {
		Reference string `json:"reference"`
	}
	if !decode(c, &body) {
		return
	}
	actor := principal(c)
	ctx := c.Request.Context()
	counterpart, err := s.channel.ActProjectPayment(ctx, actor, id, c.Param("leg"), c.Param("action"), body.Reference)
	if err == nil && counterpart != 0 {
		s.publishWorkspaceEvent(ctx, []uint64{counterpart}, actor.OrganizationID, "project", "项目付款记录已更新")
	}
	channelResult(c, http.StatusOK, gin.H{"updated": err == nil}, err)
}
