package dsh

import (
	"testing"

	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
)

func TestDSHMenuRequiresApplicationAccess(t *testing.T) {
	registry := authzdomain.NewRegistry()
	RegisterPermissions(registry)
	for _, definition := range registry.AllPermissions() {
		if definition.Code != "menu:dsh" {
			continue
		}
		if definition.PageRequires != "app:dsh:access" {
			t.Fatalf("menu:dsh requires %q instead of app:dsh:access", definition.PageRequires)
		}
		if definition.MenuPath != "/" {
			t.Fatalf("menu:dsh path = %q instead of independent root", definition.MenuPath)
		}
		return
	}
	t.Fatal("menu:dsh is not registered")
}
