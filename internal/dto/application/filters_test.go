package application

import (
	"errors"
	"slices"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

func TestStatusGroup(t *testing.T) {
	for _, tc := range []struct {
		group string
		want  []models.ApplicationStatusValue
	}{
		{"", nil},
		{"all", nil},
		{"in_progress", []models.ApplicationStatusValue{
			models.ApplicationCreated, models.ApplicationReviewing, models.ApplicationInterview,
		}},
		{"completed", []models.ApplicationStatusValue{models.ApplicationOffer, models.ApplicationRejected}},
	} {
		t.Run(tc.group, func(t *testing.T) {
			got, err := StatusGroup(tc.group)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("statuses = %v, error = %v, want %v", got, err, tc.want)
			}
			for _, value := range got {
				if !value.IsValid() {
					t.Fatalf("invalid status %q", value)
				}
			}
		})
	}
	for _, group := range []string{"accepted", "viewed", "unknown"} {
		if _, err := StatusGroup(group); !errors.Is(err, apperrors.ErrInvalidInput) {
			t.Errorf("group %q: error = %v, want invalid input", group, err)
		}
	}
}
