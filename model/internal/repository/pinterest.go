package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"thesis/internal/model"
)

// UpsertPinterestAccount inserts or updates the Pinterest account row and returns the stored record.
func (r *repository) UpsertPinterestAccount(ctx context.Context, userTgID int64, pinterestUserID, username string) (*model.PinterestAccount, error) {
	now := time.Now().UTC()

	const query = `
		insert into users.pinterest_account (user_tg_id, pinterest_user_id, username, created_at, updated_at)
		values ($1, $2, $3, $4, $4)
		on conflict (user_tg_id, pinterest_user_id) do update
			set username = excluded.username,
			    updated_at = excluded.updated_at
		returning id, user_tg_id, pinterest_user_id, username, created_at, updated_at
	`

	var acc model.PinterestAccount
	row := r.db.QueryRow(ctx, query, userTgID, pinterestUserID, username, now)
	if err := row.Scan(&acc.ID, &acc.UserID, &acc.PinterestUserID, &acc.Username, &acc.CreatedAt, &acc.UpdatedAt); err != nil {
		return nil, err
	}
	return &acc, nil
}

// SavePinterestToken upserts the OAuth 2.0 token pair for the given account.
func (r *repository) SavePinterestToken(ctx context.Context, accountID int64, resp model.PinterestTokenResponse) error {
	expiresAt := time.Now().UTC().Add(time.Duration(resp.ExpiresIn) * time.Second)

	const query = `
		insert into users.pinterest_token
			(pinterest_account_id, access_token, refresh_token, expires_at, scope, token_type)
		values ($1, $2, $3, $4, $5, $6)
		on conflict (pinterest_account_id) do update
			set access_token = excluded.access_token,
			    refresh_token = excluded.refresh_token,
			    expires_at = excluded.expires_at,
			    scope = excluded.scope,
			    token_type = excluded.token_type
	`
	_, err := r.db.Exec(ctx, query, accountID, resp.AccessToken, resp.RefreshToken, expiresAt, resp.Scope, resp.TokenType)
	return err
}

// GetPinterestTokenByUser returns the most recent (account, token) pair for the given Telegram user.
// Returns (nil, nil, pgx.ErrNoRows) when the user has never connected Pinterest.
func (r *repository) GetPinterestTokenByUser(ctx context.Context, userTgID int64) (*model.PinterestAccount, *model.PinterestToken, error) {
	const query = `
		select
			pinterest_account.id,
			pinterest_account.user_tg_id,
			pinterest_account.pinterest_user_id,
			pinterest_account.username,
			pinterest_account.created_at,
			pinterest_account.updated_at,
			pinterest_token.id,
			pinterest_token.access_token,
			pinterest_token.refresh_token,
			pinterest_token.expires_at,
			pinterest_token.scope,
			pinterest_token.token_type
		from users.pinterest_account
		join users.pinterest_token on pinterest_token.pinterest_account_id = pinterest_account.id
		where pinterest_account.user_tg_id = $1
		order by pinterest_account.created_at desc
		limit 1
	`

	var acc model.PinterestAccount
	var tok model.PinterestToken
	row := r.db.QueryRow(ctx, query, userTgID)
	err := row.Scan(
		&acc.ID, &acc.UserID, &acc.PinterestUserID, &acc.Username, &acc.CreatedAt, &acc.UpdatedAt,
		&tok.ID, &tok.AccessToken, &tok.RefreshToken, &tok.ExpiresAt, &tok.Scope, &tok.TokenType,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, err
		}
		return nil, nil, err
	}
	tok.AccountID = acc.ID
	return &acc, &tok, nil
}
