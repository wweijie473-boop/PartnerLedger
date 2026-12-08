package data

const (
	Manufacturer = "MANUFACTURER"
	Reseller     = "RESELLER"
	Customer     = "CUSTOMER"

	RoleOwner      = "OWNER"
	RoleConsultant = "CONSULTANT"
	RoleEngineer   = "ENGINEER"
)

type Organization struct {
	ID   uint64 `json:"id,string"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type User struct {
	ID             uint64       `json:"id,string"`
	OrganizationID uint64       `json:"-"`
	Organization   Organization `json:"organization"`
	Username       string       `json:"username"`
	MemberRole     string       `json:"member_role" gorm:"default:OWNER"`
	PasswordHash   []byte       `json:"-"`
}

func (u User) EffectiveRole() string {
	switch u.MemberRole {
	case RoleConsultant, RoleEngineer:
		return u.MemberRole
	default:
		return RoleOwner
	}
}

type Product struct {
	ID             uint64        `json:"id,string"`
	ManufacturerID uint64        `json:"manufacturer_id,string"`
	Name           string        `json:"name"`
	Version        string        `json:"version"`
	Description    string        `json:"description"`
	Published      bool          `json:"published"`
	Media          *ProductMedia `json:"media,omitempty" gorm:"serializer:json"`

	MarketplaceCategory string `json:"category,omitempty" gorm:"column:category"`
	LicenseTerm         string `json:"license_term,omitempty"`
	Support             string `json:"support,omitempty"`
}

type ProductMedia struct {
	Icon    string       `json:"icon"`
	Cover   string       `json:"cover"`
	Gallery []MediaPhoto `json:"gallery"`
}

type MediaPhoto struct {
	URL     string `json:"url"`
	Caption string `json:"caption"`
}
