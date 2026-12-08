package channel

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const customerPayment = "customer"
const channelPayment = "channel"

type orderPayment struct {
	OrderID     uint64 `gorm:"primaryKey;autoIncrement:false"`
	Leg         string `gorm:"primaryKey"`
	Reference   string
	SubmittedBy uint64
	SubmittedAt time.Time
	ReceivedBy  *uint64
	ReceivedAt  *time.Time
}

func (orderPayment) TableName() string { return "pl_channel_order_payments" }

type PaymentView struct {
	Leg         string     `json:"leg"`
	Payer       string     `json:"payer"`
	Payee       string     `json:"payee"`
	AmountCents uint64     `json:"amountCents,string"`
	Status      string     `json:"status"`
	Reference   string     `json:"reference,omitempty"`
	SubmittedAt *time.Time `json:"submittedAt,omitempty"`
	ReceivedAt  *time.Time `json:"receivedAt,omitempty"`
	Action      string     `json:"action,omitempty"`
}

type paymentScope struct {
	leg                       string
	payerID, payeeID, quoteID uint64
}

func orderPaymentScopes(project channelProject, order channelOrder, role string) []paymentScope {
	var scopes []paymentScope
	if role == data.Customer || role == data.Reseller {
		scopes = append(scopes, paymentScope{customerPayment, project.CustomerID, project.ResellerID, order.SalesQuoteID})
	}
	if (role == data.Manufacturer || role == data.Reseller) && project.ManufacturerID != nil {
		scopes = append(scopes, paymentScope{channelPayment, project.ResellerID, *project.ManufacturerID, order.ChannelQuoteID})
	}
	return scopes
}

func readPaymentOrder(tx *gorm.DB, actor data.User, projectID uint64, lock bool) (channelProject, channelOrder, error) {
	var project channelProject
	var order channelOrder
	if err := visibleProjects(tx, actor).Where("id = ?", projectID).Take(&project).Error; err != nil {
		return project, order, err
	}
	query := tx.Where("project_id = ?", projectID)
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := query.Take(&order).Error
	return project, order, err
}

func (s Service) ProjectPayments(ctx context.Context, actor data.User, projectID uint64) ([]PaymentView, error) {
	items := []PaymentView{}
	if !canManageOrderPayments(actor) {
		return items, ErrForbidden
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		project, order, err := readPaymentOrder(tx, actor, projectID, false)
		if err != nil {
			return err
		}
		for _, scope := range orderPaymentScopes(project, order, actor.Organization.Kind) {
			var quote channelQuote
			if err := tx.Select("total_cents").Where("id = ? AND project_id = ?", scope.quoteID, projectID).Take(&quote).Error; err != nil {
				return err
			}
			var parties []data.Organization
			if err := tx.Select("id", "name").Where("id IN ?", []uint64{scope.payerID, scope.payeeID}).Find(&parties).Error; err != nil {
				return err
			}
			names := map[uint64]string{}
			for _, party := range parties {
				names[party.ID] = party.Name
			}
			item := PaymentView{Leg: scope.leg, Payer: names[scope.payerID], Payee: names[scope.payeeID], AmountCents: quote.TotalCents, Status: "unrecorded"}
			var record orderPayment
			err := tx.Where("order_id = ? AND leg = ?", order.ID, scope.leg).Take(&record).Error
			switch {
			case errors.Is(err, gorm.ErrRecordNotFound):
				if actor.OrganizationID == scope.payerID {
					item.Action = "submit"
				}
			case err != nil:
				return err
			default:
				item.Status, item.Reference, item.SubmittedAt = "submitted", record.Reference, &record.SubmittedAt
				if record.ReceivedAt != nil {
					item.Status, item.ReceivedAt = "received", record.ReceivedAt
				} else if actor.OrganizationID == scope.payeeID {
					item.Action = "confirm"
				}
			}
			items = append(items, item)
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return items, err
}

func canManageOrderPayments(actor data.User) bool {
	return actor.Organization.Kind != data.Reseller || actor.EffectiveRole() == data.RoleOwner
}

func (s Service) ActProjectPayment(ctx context.Context, actor data.User, projectID uint64, leg, action, reference string) (uint64, error) {
	if !canManageOrderPayments(actor) {
		return 0, ErrForbidden
	}
	reference = strings.TrimSpace(reference)
	if !fits(reference, 100) || (action != "submit" && action != "confirm") || (leg != customerPayment && leg != channelPayment) {
		return 0, ErrInvalid
	}
	var counterpart uint64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		project, order, err := readPaymentOrder(tx, actor, projectID, true)
		if err != nil {
			return err
		}
		for _, scope := range orderPaymentScopes(project, order, actor.Organization.Kind) {
			if scope.leg != leg {
				continue
			}
			if action == "submit" && actor.OrganizationID == scope.payerID {
				counterpart = scope.payeeID
			} else if action == "confirm" && actor.OrganizationID == scope.payeeID {
				counterpart = scope.payerID
			}
			break
		}
		if counterpart == 0 {
			return ErrForbidden
		}
		var record orderPayment
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ? AND leg = ?", order.ID, leg).Take(&record).Error
		now := time.Now().UTC()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if action != "submit" {
				return ErrTransition
			}
			return tx.Create(&orderPayment{OrderID: order.ID, Leg: leg, Reference: reference, SubmittedBy: actor.ID, SubmittedAt: now}).Error
		}
		if err != nil {
			return err
		}
		if record.Reference != reference {
			return ErrTransition
		}
		if action == "submit" || record.ReceivedAt != nil {
			counterpart = 0
			return nil
		}
		return tx.Model(&record).Updates(map[string]any{"received_by": actor.ID, "received_at": now}).Error
	})
	return counterpart, err
}
