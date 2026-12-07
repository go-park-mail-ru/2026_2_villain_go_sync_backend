package vacancy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	vacancyv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

type categoryPatchClient struct {
	vacancyv1.VacancyServiceClient
	request *vacancyv1.UpdateVacancyRequest
}

func (c *categoryPatchClient) UpdateVacancy(_ context.Context, request *vacancyv1.UpdateVacancyRequest, _ ...grpc.CallOption) (*vacancyv1.UpdateVacancyResponse, error) {
	c.request = request
	return &vacancyv1.UpdateVacancyResponse{Vacancy: &vacancyv1.Vacancy{}}, nil
}

func TestCategoryPatchPreservesPresenceOnWire(t *testing.T) {
	tests := []struct {
		name string
		json string
		ids  []int64
	}{
		{name: "omitted", json: `{}`},
		{name: "clear categories", json: `{"category_ids":[]}`, ids: []int64{}},
		{name: "replace categories", json: `{"category_ids":[3,7]}`, ids: []int64{3, 7}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &categoryPatchClient{}
			req := httptest.NewRequest(http.MethodPatch, "/api/vacancies/1", strings.NewReader(tt.json))
			req.SetPathValue("id", "1")
			ctx := security.WithRole(security.WithUserID(req.Context(), 42), models.RoleEmployer)
			rec := httptest.NewRecorder()
			NewHandler(client).UpdateVacancy(rec, req.WithContext(ctx))
			if rec.Code != http.StatusOK || client.request == nil {
				t.Fatalf("PATCH status = %d, body = %s", rec.Code, rec.Body)
			}

			wire, err := proto.Marshal(client.request)
			if err != nil {
				t.Fatal(err)
			}
			var decoded vacancyv1.UpdateVacancyRequest
			if err := proto.Unmarshal(wire, &decoded); err != nil {
				t.Fatal(err)
			}
			categories := decoded.GetCategoryIds()
			if (categories != nil) != (tt.ids != nil) || !slices.Equal(categories.GetIds(), tt.ids) {
				t.Fatalf("decoded categories = %v, want presence %t and IDs %v", categories, tt.ids != nil, tt.ids)
			}
		})
	}
}
