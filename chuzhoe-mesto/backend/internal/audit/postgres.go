package audit

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func RecordCase(ctx context.Context, tx pgx.Tx, actorID, action, target, requestID string) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_events(actor_id,action,target_kind,target_id,request_id) VALUES($1,$2,'case',$3,$4)`, actorID, action, target, requestID)
	return err
}
