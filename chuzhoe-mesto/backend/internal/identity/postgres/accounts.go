package postgres

import (
	"context"

	"chuzhoe-mesto/backend/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func CreateReporter(ctx context.Context, tx pgx.Tx, email, displayName, passwordHash string) (identity.User, error) {
	var user identity.User
	err := tx.QueryRow(ctx, `
		INSERT INTO users(email,display_name,password_hash) VALUES($1,$2,$3)
		RETURNING id::text,email,display_name`, email, displayName, passwordHash).
		Scan(&user.ID, &user.Email, &user.DisplayName)
	if err != nil {
		return user, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO user_roles(user_id,role) VALUES($1,'reporter')`, user.ID)
	return user, err
}

func ReadCredentials(ctx context.Context, db *pgxpool.Pool, email string) (identity.User, string, string, error) {
	var user identity.User
	var passwordHash, state string
	err := db.QueryRow(ctx, `SELECT id::text,email,display_name,password_hash,account_state FROM users WHERE email=$1`, email).
		Scan(&user.ID, &user.Email, &user.DisplayName, &passwordHash, &state)
	return user, passwordHash, state, err
}

func IssueSession(ctx context.Context, tx pgx.Tx, userID string, tokenHash []byte) error {
	_, err := tx.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '24 hours')`,
		tokenHash, userID)
	return err
}

func SessionUser(ctx context.Context, db *pgxpool.Pool, tokenHash []byte, reporterOnly bool) (identity.User, error) {
	var user identity.User
	err := db.QueryRow(ctx, `
		SELECT u.id::text,u.email,u.display_name FROM sessions s JOIN users u ON u.id=s.user_id
		WHERE s.token_hash=$1 AND s.expires_at>now() AND u.account_state='active'
			AND (NOT $2 OR EXISTS(SELECT 1 FROM user_roles ur WHERE ur.user_id=u.id AND ur.role='reporter' AND ur.scope_code='self'))`,
		tokenHash, reporterOnly).Scan(&user.ID, &user.Email, &user.DisplayName)
	return user, err
}

func RevokeSession(ctx context.Context, db interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, tokenHash []byte) error {
	_, err := db.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, tokenHash)
	return err
}
