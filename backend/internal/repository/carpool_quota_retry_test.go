package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestCarpoolQuotaCycleRead_RetriesAbortedTransactions(t *testing.T) {
	deadlock := fmt.Errorf("read cycle: %w", &pq.Error{Code: "40P01"})
	serialization := &pq.Error{Code: "40001"}
	constraint := &pq.Error{Code: "23505"}
	for _, tt := range []struct {
		name     string
		failures []error
		want     error
	}{
		{"deadlock then domain result", []error{deadlock, sql.ErrNoRows}, service.ErrCarpoolNotFound},
		{"serialization retry limit", []error{serialization, serialization, serialization}, serialization},
		{"deadlock retry limit", []error{deadlock, deadlock, deadlock}, deadlock},
		{"constraint is not retried", []error{constraint}, constraint},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			for _, failure := range tt.failures {
				mock.ExpectBegin()
				mock.ExpectQuery("SELECT id FROM carpool_terms").WithArgs(int64(42)).WillReturnError(failure)
				mock.ExpectRollback()
			}
			cycle, _, err := NewCarpoolRepository(db).ensureCurrentCycleForUserDetails(context.Background(), 42)
			require.Nil(t, cycle)
			require.True(t, errors.Is(err, tt.want), "got %v, want %v", err, tt.want)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestCarpoolQuotaCycleRead_CanceledContextDoesNotStartTransaction(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = NewCarpoolRepository(db).ensureCurrentCycleForUserDetails(ctx, 42)
	require.ErrorIs(t, err, context.Canceled)
	require.NoError(t, mock.ExpectationsWereMet())
}
