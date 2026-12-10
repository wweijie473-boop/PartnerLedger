package api

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/auth"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/channel"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var memberUsernameFormat = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{2,63}$`)

type orgMemberItem struct {
	ID         uint64 `json:"id,string"`
	Username   string `json:"username"`
	MemberRole string `json:"member_role"`
}

func validMemberRole(role string) bool {
	return role == data.RoleOwner || role == data.RoleConsultant || role == data.RoleEngineer
}

func isResellerRestricted(actor data.User) bool {
	return actor.Organization.Kind == data.Reseller && actor.EffectiveRole() != data.RoleOwner
}

func canAccessResellerFinance(actor data.User) bool {
	if actor.Organization.Kind != data.Reseller {
		return true
	}
	return actor.EffectiveRole() == data.RoleOwner
}

func canResellerPerformProjectAction(actor data.User, action string) bool {
	if actor.Organization.Kind != data.Reseller {
		return true
	}
	switch actor.EffectiveRole() {
	case data.RoleOwner:
		return true
	case data.RoleConsultant:
		switch action {
		case "salesQuote", "reviseChannel", "placeOrder":
			return false
		default:
			return true
		}
	case data.RoleEngineer:
		return action == "implement" || action == "replyInfo"
	default:
		return true
	}
}

func redactProjectView(actor data.User, v *channel.View) {
	if actor.Organization.Kind != data.Reseller {
		return
	}
	role := actor.EffectiveRole()
	if role == data.RoleOwner {
		return
	}
	// Hide upstream channel cost quotes & channel quote IDs from non-owner dealer staff.
	v.Channel = nil
	if v.Order != nil {
		v.Order.ChannelQuoteID = ""
	}
	if role == data.RoleEngineer {
		v.Sales = nil
		if v.Order != nil {
			v.Order.SalesQuoteID = ""
		}
	}
	if len(v.Actions) > 0 {
		filtered := make([]string, 0, len(v.Actions))
		for _, act := range v.Actions {
			if canResellerPerformProjectAction(actor, act) {
				filtered = append(filtered, act)
			}
		}
		v.Actions = filtered
		if len(filtered) == 0 {
			v.IsTodo = false
		}
	}
}

func (s server) listOrgMembers(c *gin.Context) {
	actor := principal(c)
	if s.db == nil {
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
		return
	}
	var users []data.User
	if err := s.db.WithContext(c.Request.Context()).
		Where("organization_id = ?", actor.OrganizationID).
		Order("id ASC").
		Find(&users).Error; err != nil {
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
		return
	}
	items := make([]orgMemberItem, 0, len(users))
	for _, u := range users {
		items = append(items, orgMemberItem{
			ID:         u.ID,
			Username:   u.Username,
			MemberRole: u.EffectiveRole(),
		})
	}
	respond(c, http.StatusOK, "success", gin.H{"items": items})
}

func (s server) createOrgMember(c *gin.Context) {
	actor := principal(c)
	if actor.EffectiveRole() != data.RoleOwner {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	var input struct {
		Username   string `json:"username"`
		Password   string `json:"password"`
		MemberRole string `json:"member_role"`
	}
	if !decode(c, &input) {
		return
	}
	uname := strings.ToLower(strings.TrimSpace(input.Username))
	role := strings.ToUpper(strings.TrimSpace(input.MemberRole))
	if role == "" {
		role = data.RoleConsultant
	}
	if !memberUsernameFormat.MatchString(uname) || !auth.ValidPassword(input.Password) || !validMemberRole(role) {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
		return
	}
	member := data.User{
		OrganizationID: actor.OrganizationID,
		Username:       uname,
		MemberRole:     role,
		PasswordHash:   hash,
	}
	if err := s.db.WithContext(c.Request.Context()).Create(&member).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			respond(c, http.StatusConflict, "username_taken", nil)
			return
		}
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
		return
	}
	respond(c, http.StatusCreated, "success", orgMemberItem{
		ID:         member.ID,
		Username:   member.Username,
		MemberRole: member.EffectiveRole(),
	})
}

func (s server) updateOrgMemberRole(c *gin.Context) {
	actor := principal(c)
	if actor.EffectiveRole() != data.RoleOwner {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	targetID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || targetID == 0 {
		respond(c, http.StatusNotFound, "not_found", nil)
		return
	}
	var input struct {
		MemberRole string `json:"member_role"`
	}
	if !decode(c, &input) {
		return
	}
	role := strings.ToUpper(strings.TrimSpace(input.MemberRole))
	if !validMemberRole(role) {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	ctx := c.Request.Context()
	var target data.User
	if err := s.db.WithContext(ctx).Where("id = ? AND organization_id = ?", targetID, actor.OrganizationID).First(&target).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			respond(c, http.StatusNotFound, "not_found", nil)
			return
		}
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
		return
	}
	if target.EffectiveRole() == data.RoleOwner && role != data.RoleOwner {
		var owners int64
		if err := s.db.WithContext(ctx).Model(&data.User{}).
			Where("organization_id = ? AND member_role = ?", actor.OrganizationID, data.RoleOwner).
			Count(&owners).Error; err != nil {
			respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
			return
		}
		if owners <= 1 {
			respond(c, http.StatusConflict, "last_owner_required", nil)
			return
		}
	}
	if err := s.db.WithContext(ctx).Model(&target).Update("member_role", role).Error; err != nil {
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
		return
	}
	respond(c, http.StatusOK, "success", orgMemberItem{
		ID:         target.ID,
		Username:   target.Username,
		MemberRole: role,
	})
}
