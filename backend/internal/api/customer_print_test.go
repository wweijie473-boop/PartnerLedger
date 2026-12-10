package api

import (
	"bytes"
	"image"
	"image/png"
	"reflect"
	"testing"

	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
)

func TestCustomerPrintSelection(t *testing.T) {
	input := customerPrintRequest{
		RequestID:   "a24543f2-46b6-4daf-9bc1-2f2ab731b768",
		CustomerIDs: []string{"o12", "p9"},
		Columns:     []string{"status", "name"},
	}
	if !input.valid() {
		t.Fatal("valid selection rejected")
	}
	row := operationsCustomer{Name: "示例客户", Contact: "仅内部", Note: "仅内部", Linked: true}
	if actual := customerPrintCells(row, input.Columns); !reflect.DeepEqual(actual, []string{"已关联", "示例客户"}) {
		t.Fatalf("unexpected printed fields: %q", actual)
	}
	input.CustomerIDs = []string{"o12", "o12"}
	if input.valid() {
		t.Fatal("duplicate customer accepted")
	}
	input.CustomerIDs = []string{"o12"}
	input.Columns = []string{"contact", "password"}
	if input.valid() {
		t.Fatal("unknown field accepted")
	}
}

func TestPrintSealNormalizationAndPermissions(t *testing.T) {
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewNRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	payload, err := normalizePrintSeal(raw.Bytes())
	if err != nil || len(payload) == 0 {
		t.Fatalf("valid PNG rejected: %v", err)
	}
	if _, err := normalizePrintSeal([]byte("<svg/>")); err == nil {
		t.Fatal("SVG accepted")
	}
	seal := dealerPrintSeal{Image: payload}
	owner := data.User{MemberRole: data.RoleOwner}
	consultant := data.User{MemberRole: data.RoleConsultant}
	engineer := data.User{MemberRole: data.RoleEngineer}
	if !seal.canStamp(owner) || seal.canStamp(consultant) {
		t.Fatal("default permissions differ from owner only")
	}
	seal.ConsultantCanStamp = true
	if !seal.canStamp(consultant) || seal.canStamp(engineer) {
		t.Fatal("delegation must apply only to the consultant role")
	}
	seal.Image = nil
	if seal.canStamp(owner) {
		t.Fatal("removed seal can still be used")
	}
}
