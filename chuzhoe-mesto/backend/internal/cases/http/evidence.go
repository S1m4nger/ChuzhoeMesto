package caseshttp

import (
	"context"

	"chuzhoe-mesto/backend/internal/cases"
	evidencepostgres "chuzhoe-mesto/backend/internal/evidence/postgres"

	"github.com/jackc/pgx/v5"
)

func LoadEvidence(ctx context.Context, tx pgx.Tx, c *cases.Case) error {
	items, err := evidencepostgres.List(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	for i := range items {
		items[i].PreviewURL = "/api/v1/cases/" + c.ID + "/evidence/" + items[i].ID + "/preview"
	}
	c.Evidence = items
	return nil
}
