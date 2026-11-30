package vacancy

import (
	"net/url"
	"strconv"
	"strings"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
)

func catalogFilters(values url.Values, request *pb.ListVacanciesRequest) error {
	request.WorkFormats = values["work_format"]
	request.EmploymentTypes = values["employment_type"]
	request.WorkSchedules = values["work_schedule"]
	request.ExperienceLevels = values["experience_level"]
	request.Cities = values["city"]
	request.Currency = values.Get("currency")
	request.CategoryNames = values["category"]
	if raw := values.Get("employer_id"); raw != "" {
		id, err := httputil.PositiveID(raw, "employer_id")
		if err != nil {
			return err
		}
		request.EmployerId = id
	}
	for _, raw := range values["category_id"] {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return apperrors.ValidationError("invalid category_id")
		}
		request.CategoryIds = append(request.CategoryIds, id)
	}
	for _, bound := range []struct {
		key   string
		alias string
		dst   **float64
	}{{"salary_from", "from", &request.SalaryFrom}, {"salary_to", "to", &request.SalaryTo}} {
		raw := values.Get(bound.key)
		if raw == "" {
			raw = values.Get(bound.alias)
		}
		if raw != "" {
			value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
			if err != nil {
				return apperrors.ValidationError("invalid " + bound.key)
			}
			*bound.dst = &value
		}
	}
	return nil
}
