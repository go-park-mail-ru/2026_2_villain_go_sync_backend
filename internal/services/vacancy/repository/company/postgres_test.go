package company

import (
	"errors"
	"regexp"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/pashagolub/pgxmock/v5"
)

func TestUpdateEmployerLogoKey(t *testing.T) {
	oldKey, newKey := "logos/42/old", "logos/42/new"
	dbErr := errors.New("database offline")
	for _, tc := range []struct {
		name      string
		old, next *string
		affected  int64
		dbErr     error
		want      error
	}{
		{name: "initial upload", next: &newKey, affected: 1},
		{name: "replace", old: &oldKey, next: &newKey, affected: 1},
		{name: "delete", old: &oldKey, affected: 1},
		{name: "concurrent change", old: &oldKey, next: &newKey, want: apperrors.ErrConflict},
		{name: "database failure", old: &oldKey, next: &newKey, dbErr: dbErr, want: dbErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			query := regexp.QuoteMeta("UPDATE employer_profile SET logo_key=$1 WHERE user_id=$2 AND logo_key IS NOT DISTINCT FROM $3")
			exec := pool.ExpectExec(query).WithArgs(tc.next, 42, tc.old)
			if tc.dbErr != nil {
				exec.WillReturnError(tc.dbErr)
			} else {
				exec.WillReturnResult(pgxmock.NewResult("UPDATE", tc.affected))
			}
			if err := NewPostgresRepository(pool).UpdateEmployerLogoKey(t.Context(), 42, tc.old, tc.next); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
			if err := pool.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}
