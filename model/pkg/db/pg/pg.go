package pg

import (
	"context"
	"log"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"

	"thesis/pkg/db"
	"thesis/pkg/db/prettier"
)

type key string

const (
	TxKey key = "tx"
)

type pg struct {
	dbc *pgxpool.Pool
}

func NewDB(dbc *pgxpool.Pool) db.DB {
	return &pg{
		dbc: dbc,
	}
}

func (p *pg) ScanOneContext(ctx context.Context, logger *logrus.Logger, dest any, dbQuery db.Query, args ...any) error {
	row, err := p.QueryContext(ctx, logger, dbQuery, args...)
	if err != nil {
		return err
	}

	return pgxscan.ScanOne(dest, row)
}

func (p *pg) ScanAllContext(ctx context.Context, logger *logrus.Logger, dest any, dbQuery db.Query, args ...any) error {
	rows, err := p.QueryContext(ctx, logger, dbQuery, args...)
	if err != nil {
		return err
	}

	return pgxscan.ScanAll(dest, rows)
}

func (p *pg) ExecContext(ctx context.Context, logger *logrus.Logger, dbQuery db.Query, args ...any) (pgconn.CommandTag, error) {
	logQuery(ctx, logger, dbQuery, args...)

	tx, ok := ctx.Value(TxKey).(pgx.Tx)
	if ok {
		return tx.Exec(ctx, dbQuery.QueryRaw, args...)
	}

	return p.dbc.Exec(ctx, dbQuery.QueryRaw, args...)
}

func (p *pg) QueryContext(ctx context.Context, logger *logrus.Logger, dbQuery db.Query, args ...any) (pgx.Rows, error) {
	logQuery(ctx, logger, dbQuery, args...)

	tx, ok := ctx.Value(TxKey).(pgx.Tx)
	if ok {
		return tx.Query(ctx, dbQuery.QueryRaw, args...)
	}

	return p.dbc.Query(ctx, dbQuery.QueryRaw, args...)
}

func (p *pg) QueryRowContext(ctx context.Context, logger *logrus.Logger, dbQuery db.Query, args ...any) pgx.Row {
	logQuery(ctx, logger, dbQuery, args...)

	tx, ok := ctx.Value(TxKey).(pgx.Tx)
	if ok {
		return tx.QueryRow(ctx, dbQuery.QueryRaw, args...)
	}

	return p.dbc.QueryRow(ctx, dbQuery.QueryRaw, args...)
}

func (p *pg) BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error) {
	return p.dbc.BeginTx(ctx, txOptions)
}

func (p *pg) Ping(ctx context.Context) error {
	return p.dbc.Ping(ctx)
}

func (p *pg) Close() {
	log.Println("shutting down db connections...")
	p.dbc.Close()
}

func MakeContextTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, TxKey, tx)
}

func logQuery(ctx context.Context, logger *logrus.Logger, dbQuery db.Query, args ...any) {
	if logger.IsLevelEnabled(logrus.DebugLevel) {
		prettyQuery := prettier.Pretty(dbQuery.QueryRaw, prettier.PlaceholderDollar, args...)

		logEntry := logger.WithContext(ctx).WithFields(logrus.Fields{
			"sql":   dbQuery.Name,
			"query": prettyQuery,
		})

		logEntry.Debug("Executing SQL query")
	}
}
