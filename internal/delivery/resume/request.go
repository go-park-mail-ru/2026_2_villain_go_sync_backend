package resume

import (
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

type UpsertRequest dto.UpsertRequest

func (r UpsertRequest) resume() (models.Resume, error) {
	return dto.UpsertRequest(r).Model()
}

func (r UpsertRequest) update(id int) (dto.UpdateInput, error) {
	resume, err := r.resume()
	if err != nil {
		return dto.UpdateInput{}, err
	}
	resume.ID = id
	return dto.UpdateInput{
		Resume:          resume,
		ClearSalaryFrom: r.SalaryFrom != nil && resume.Preferences.SalaryFrom == nil,
	}, nil
}
