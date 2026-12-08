package persistence

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeTx struct {
	committed  bool
	rolledBack bool
	commitErr  error
}

func (f *fakeTx) Begin(_ context.Context) (pgx.Tx, error) { return nil, errors.New("not implemented") }
func (f *fakeTx) Commit(_ context.Context) error {
	f.committed = true
	return f.commitErr
}
func (f *fakeTx) Rollback(_ context.Context) error {
	f.rolledBack = true
	return nil
}
func (f *fakeTx) CopyFrom(_ context.Context, _ pgx.Identifier, _ []string, _ pgx.CopyFromSource) (int64, error) {
	return 0, nil
}
func (f *fakeTx) SendBatch(_ context.Context, _ *pgx.Batch) pgx.BatchResults { return nil }
func (f *fakeTx) LargeObjects() pgx.LargeObjects                             { return pgx.LargeObjects{} }
func (f *fakeTx) Prepare(_ context.Context, _, _ string) (*pgconn.StatementDescription, error) {
	return nil, nil
}
func (f *fakeTx) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (f *fakeTx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) { return nil, nil }
func (f *fakeTx) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row        { return nil }
func (f *fakeTx) Conn() *pgx.Conn                                               { return nil }

type fakeTxStarter struct {
	tx       *fakeTx
	beginErr error
}

func (s *fakeTxStarter) Begin(_ context.Context) (pgx.Tx, error) {
	if s.beginErr != nil {
		return nil, s.beginErr
	}
	return s.tx, nil
}

func TestWithTx_CommitsOnSuccess(t *testing.T) {
	tx := &fakeTx{}
	starter := &fakeTxStarter{tx: tx}

	err := WithTx(context.Background(), starter, func(got pgx.Tx) error {
		if got != tx {
			t.Fatalf("expected tx to be passed to callback")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithTx returned unexpected error: %v", err)
	}
	if !tx.committed {
		t.Error("expected tx.Commit to be called")
	}
	if tx.rolledBack {
		t.Error("did not expect tx.Rollback on success")
	}
}

func TestWithTx_RollsBackOnCallbackError(t *testing.T) {
	tx := &fakeTx{}
	starter := &fakeTxStarter{tx: tx}
	sentinel := errors.New("domain failure")

	err := WithTx(context.Background(), starter, func(_ pgx.Tx) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected %v, got %v", sentinel, err)
	}
	if tx.committed {
		t.Error("did not expect tx.Commit on callback error")
	}
	if !tx.rolledBack {
		t.Error("expected tx.Rollback on callback error")
	}
}

func TestWithTx_RollsBackAndRepanicsOnPanic(t *testing.T) {
	tx := &fakeTx{}
	starter := &fakeTxStarter{tx: tx}

	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic to propagate")
		}
		if tx.committed {
			t.Error("did not expect tx.Commit on panic")
		}
		if !tx.rolledBack {
			t.Error("expected tx.Rollback on panic")
		}
	}()

	_ = WithTx(context.Background(), starter, func(_ pgx.Tx) error {
		panic("boom")
	})
}

func TestWithTx_BeginAndCommitErrors(t *testing.T) {
	t.Run("nil starter", func(t *testing.T) {
		err := WithTx(context.Background(), nil, func(_ pgx.Tx) error { return nil })
		if err == nil {
			t.Fatal("expected error for nil starter")
		}
	})

	t.Run("nil callback", func(t *testing.T) {
		err := WithTx(context.Background(), &fakeTxStarter{tx: &fakeTx{}}, nil)
		if err == nil {
			t.Fatal("expected error for nil callback")
		}
	})

	t.Run("begin error", func(t *testing.T) {
		starter := &fakeTxStarter{beginErr: errors.New("pool exhausted")}
		err := WithTx(context.Background(), starter, func(_ pgx.Tx) error { return nil })
		if err == nil || !strings.Contains(err.Error(), "begin transaction") {
			t.Fatalf("expected wrapped begin error, got %v", err)
		}
	})

	t.Run("commit error", func(t *testing.T) {
		tx := &fakeTx{commitErr: errors.New("serialization failure")}
		starter := &fakeTxStarter{tx: tx}
		err := WithTx(context.Background(), starter, func(_ pgx.Tx) error { return nil })
		if err == nil || !strings.Contains(err.Error(), "commit transaction") {
			t.Fatalf("expected wrapped commit error, got %v", err)
		}
		if !tx.rolledBack {
			t.Error("expected rollback when commit returns error")
		}
	})
}

func TestWithTxQueries_NilValidation(t *testing.T) {
	if err := WithTxQueries(context.Background(), nil, nil); err == nil {
		t.Fatal("expected error for nil pool")
	}
}
