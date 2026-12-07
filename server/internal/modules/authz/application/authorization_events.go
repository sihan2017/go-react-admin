package application

import (
	"context"

	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

func (s *AuthzService) publishAuthorizationRevision(ctx context.Context, tenant string, revision int64, recorded *recordedAuthorizationChange) error {
	if s.authorizationRevisionSink == nil {
		return nil
	}
	if recorded == nil || recorded.change == nil {
		return s.authorizationRevisionSink(ctx, tenant, revision, nil, true)
	}
	change := recorded.change
	if change.ResourceType == "authz.menu" {
		// Menu title, ordering, and visibility changes refresh bootstrap data;
		// they do not require disconnecting an authorized execution peer.
		return nil
	}
	switch change.ResourceType {
	case "authz.binding":
		userIDs := map[string]bool{}
		collectBindingUser(userIDs, change.Before)
		collectBindingUser(userIDs, change.After)
		return s.authorizationRevisionSink(ctx, tenant, revision, setKeys(userIDs), false)
	case "authz.role":
		if change.Action == "authz.role.deleted" {
			return s.authorizationRevisionSink(ctx, tenant, revision, nil, true)
		}
		bindings, err := s.repo.ListBindingsByRole(ctx, tenant, change.ResourceID)
		if err != nil {
			return err
		}
		userIDs := map[string]bool{}
		for _, binding := range bindings {
			if binding.SubjectKind == principal.KindUser {
				userIDs[binding.SubjectID] = true
			}
		}
		return s.authorizationRevisionSink(ctx, tenant, revision, setKeys(userIDs), false)
	default:
		return s.authorizationRevisionSink(ctx, tenant, revision, nil, true)
	}
}

func collectBindingUser(users map[string]bool, value any) {
	var binding *domain.RoleBinding
	switch item := value.(type) {
	case domain.RoleBinding:
		binding = &item
	case *domain.RoleBinding:
		binding = item
	case domain.BindingWithRole:
		binding = &item.Binding
	case *domain.BindingWithRole:
		if item != nil {
			binding = &item.Binding
		}
	}
	if binding != nil && binding.SubjectKind == principal.KindUser && binding.SubjectID != "" {
		users[binding.SubjectID] = true
	}
}

func setKeys(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	return out
}
