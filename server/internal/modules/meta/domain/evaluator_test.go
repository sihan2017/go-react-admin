package domain

import (
	"strings"
	"testing"

	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

func TestPrepareAndValidateRecord(t *testing.T) {
	minZero := 0.0
	def := ModelDef{
		Name:            "customer",
		DisplayName:     "客户主数据",
		StorageStrategy: StorageJSONB,
		Fields: []FieldDef{
			{Name: "code", Label: "客户编码", Type: FieldString, Required: true, DefaultExpr: `seq("CUST")`},
			{Name: "name", Label: "客户名称", Type: FieldString, Required: true},
			{Name: "tier", Label: "客户等级", Type: FieldEnum, Required: true, EnumValues: []string{"strategic", "enterprise", "standard"}, DefaultExpr: `"standard"`},
			{Name: "credit_limit", Label: "授信额度(万)", Type: FieldNumber, Required: true, Min: &minZero},
			{Name: "active", Label: "有效状态", Type: FieldBoolean, DefaultExpr: `true`},
			{Name: "created_by_user", Label: "填报人", Type: FieldString, DefaultExpr: `principal.username`},
		},
		Validations: []ValidationRule{
			{
				Name:       "strategic_credit_min",
				Expression: `tier != "strategic" || credit_limit >= 100`,
				Message:    "战略客户授信额度必须 >= 100 万元",
			},
		},
	}

	if err := def.Validate(); err != nil {
		t.Fatalf("model def should validate: %v", err)
	}

	p := principal.Principal{ID: "u1", Username: "admin", Kind: principal.KindUser, TenantID: "default"}

	// Case 1: invalid strategic credit limit -> should reject
	_, err := PrepareAndValidateRecord(def, map[string]any{
		"name":         "测试战略客户",
		"tier":         "strategic",
		"credit_limit": 50,
	}, nil, p, true)
	if err == nil || !strings.Contains(err.Error(), "100") {
		t.Fatalf("expected strategic validation failure, got: %v", err)
	}

	// Case 2: valid record with defaults evaluated
	clean, err := PrepareAndValidateRecord(def, map[string]any{
		"name":         "华东银行",
		"tier":         "strategic",
		"credit_limit": "200",
	}, nil, p, true)
	if err != nil {
		t.Fatalf("expected valid record, got error: %v", err)
	}
	if !strings.HasPrefix(clean["code"].(string), "CUST-") {
		t.Fatalf("expected auto seq code prefix CUST-, got %v", clean["code"])
	}
	if clean["active"] != true {
		t.Fatalf("expected default active=true, got %v", clean["active"])
	}
	if clean["created_by_user"] != "admin" {
		t.Fatalf("expected principal.username=admin, got %v", clean["created_by_user"])
	}
}

func TestValidateExprSandboxRejectsUnsafeConstructs(t *testing.T) {
	bad := []string{
		`func() { return 1 }()`,
		`os.Exit(1)`,
		`x := 1`,
	}
	for _, expr := range bad {
		if err := ValidateExprSyntax(expr); err == nil {
			t.Fatalf("expected unsafe expression %q to be rejected", expr)
		}
	}
}
