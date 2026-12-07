package application

import (
	"testing"

	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/domain"
)

func TestTopoSortOrgs(t *testing.T) {
	orgs := []domain.SyncOrg{
		{ExternalID: "leaf", ParentExternalID: "mid", Name: "Leaf"},
		{ExternalID: "mid", ParentExternalID: "root", Name: "Mid"},
		{ExternalID: "root", Name: "Root"},
	}
	sorted := topoSortOrgs(orgs)
	if len(sorted) != 3 {
		t.Fatalf("expected 3 orgs, got %d", len(sorted))
	}
	if sorted[0].ExternalID != "root" || sorted[1].ExternalID != "mid" || sorted[2].ExternalID != "leaf" {
		t.Fatalf("unexpected order: %+v", sorted)
	}
}
