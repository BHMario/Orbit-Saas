package persistence

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/BHMario/orbit/internal/persistence/sqlcdb"
)

// TxStarter begins PostgreSQL transactions.
// *pgxpool.Pool satisfies this interface.
type TxStarter interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// WithTx executes fn inside an explicit PostgreSQL transaction.
// If fn returns an error or panics, the transaction is rolled back.
// Otherwise the transaction is committed.
func WithTx(ctx context.Context, starter TxStarter, fn func(tx pgx.Tx) error) (err error) {
	if starter == nil {
		return errors.New("transaction starter is nil")
	}
	if fn == nil {
		return errors.New("transaction callback is nil")
	}

	tx, err := starter.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	if err = fn(tx); err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// WithTxQueries executes fn inside an explicit PostgreSQL transaction,
// providing a sqlcdb.Queries instance bound to that transaction.
func WithTxQueries(ctx context.Context, pool *pgxpool.Pool, fn func(q *sqlcdb.Queries, tx pgx.Tx) error) error {
	if pool == nil {
		return errors.New("database pool is nil")
	}
	if fn == nil {
		return errors.New("transaction callback is nil")
	}

	return WithTx(ctx, pool, func(tx pgx.Tx) error {
		q := sqlcdb.New(tx)
		return fn(q, tx)
	})
}
