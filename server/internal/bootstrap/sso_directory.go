package bootstrap

import (
	"context"

	iamapp "github.com/zhoujian/go-react-admin/server/internal/modules/iam/application"
	syncapp "github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/application"
)

type syncDirectoryAdapter struct{ service *syncapp.OrgSyncService }

func (a syncDirectoryAdapter) Directory(ctx context.Context, tenant, id string) (*iamapp.SyncDirectory, error) {
	cfg, err := a.service.GetConfig(ctx, tenant, id)
	if err != nil || cfg == nil {
		return nil, err
	}
	return &iamapp.SyncDirectory{ID: cfg.ID, Name: cfg.Name, Enabled: cfg.Enabled}, nil
}

func (a syncDirectoryAdapter) ListDirectories(ctx context.Context, tenant string) ([]iamapp.SyncDirectory, error) {
	configs, err := a.service.ListConfigs(ctx, tenant)
	if err != nil {
		return nil, err
	}
	out := make([]iamapp.SyncDirectory, 0, len(configs))
	for _, cfg := range configs {
		out = append(out, iamapp.SyncDirectory{ID: cfg.ID, Name: cfg.Name, Enabled: cfg.Enabled})
	}
	return out, nil
}
