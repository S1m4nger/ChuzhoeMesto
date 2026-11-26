package postgres

import (
	"context"
	"errors"

	"chuzhoe-mesto/backend/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BootstrapAdmin provisions a dedicated account once. It never promotes an
// existing account, changes its password, or restores a revoked role.
func BootstrapAdmin(ctx context.Context, db *pgxpool.Pool, rawEmail, password string) error {
	if rawEmail == "" && password == "" {
		return nil
	}
	email, err := identity.BootstrapEmail(rawEmail, password)
	if err != nil {
		return err
	}
	passwordHash := identity.HashPassword(password)
	tx, err := db.Begin(ctx)
	if err != nil {
		return errors.New("admin bootstrap: database unavailable")
	}
	defer tx.Rollback(ctx)

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO users(email, display_name, password_hash)
		VALUES($1, 'Администратор', $2)
		ON CONFLICT (email) DO NOTHING RETURNING id::text`, email, passwordHash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		var existingHash string
		err = tx.QueryRow(ctx, `
			SELECT u.password_hash FROM users u JOIN user_roles ur ON ur.user_id = u.id
			WHERE u.email=$1 AND u.account_state='active' AND ur.role='admin' AND ur.scope_code='global'`, email).Scan(&existingHash)
		if err != nil || !identity.CheckPassword(password, existingHash) {
			return errors.New("admin bootstrap: credentials conflict with an existing account")
		}
		return nil
	}
	if err != nil {
		return errors.New("admin bootstrap: could not create account")
	}

	if _, err = tx.Exec(ctx, `INSERT INTO user_roles(user_id, role, scope_code) VALUES($1, 'admin', 'global')`, id); err != nil {
		return errors.New("admin bootstrap: could not assign role")
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO audit_events(action, target_kind, target_id, access_reason)
		VALUES('admin.bootstrap', 'user', $1, 'Deployment configuration')`, id); err != nil {
		return errors.New("admin bootstrap: could not write audit event")
	}
	if err = tx.Commit(ctx); err != nil {
		return errors.New("admin bootstrap: could not persist account")
	}
	return nil
}
