package app

import (
	"context"
	"errors"

	"planee/api/internal/db"

	"github.com/jackc/pgx/v5"
)

// SetPlatformAdmin is called by the operator CLI. All registered accounts have
// verified their email by accepting an invitation.
func (a *App) SetPlatformAdmin(ctx context.Context, email string, grant bool) (bool, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return false, err
	}
	var modified bool
	err = a.tx(ctx, func(q *db.Queries) error {
		user, err := q.LockUserByEmail(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("no account found for that email; accept an invitation and create the account first")
		}
		if err != nil {
			return err
		}
		var rows int64
		action := "revoke"
		if grant {
			action = "grant"
			// Suspended admins could only be reactivated here, because the web app cannot change Platform Admins.
			if user.SuspendedAt.Valid {
				return errors.New("this account is suspended; reactivate it in Planee first")
			}
			rows, err = q.GrantPlatformAdmin(ctx, user.ID)
		} else {
			rows, err = q.RevokePlatformAdmin(ctx, user.ID)
		}
		if err != nil {
			return err
		}
		modified = rows != 0
		if !modified {
			return nil
		}
		return q.AuditPlatformAdminChange(ctx, db.AuditPlatformAdminChangeParams{UserID: user.ID, Action: action})
	})
	return modified && err == nil, err
}
