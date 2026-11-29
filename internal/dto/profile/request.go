package profile

import (
	"errors"
	"strings"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/structured"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/sanitizer"
)

type UpdateEmployerRequest struct {
	structured.CompanyDetails
	CompanyName   sanitizer.SafeString  `json:"company_name"`
	Description   sanitizer.SafeString  `json:"description"`
	Website       sanitizer.SafeString  `json:"website"`
	Industry      *sanitizer.SafeString `json:"industry"`
	TeamSize      *sanitizer.SafeString `json:"team_size"`
	MainCity      *sanitizer.SafeString `json:"main_city"`
	Benefits      *sanitizer.SafeString `json:"benefits"`
	HiringEmail   *sanitizer.SafeString `json:"hiring_email"`
	OfficeAddress *sanitizer.SafeString `json:"office_address"`
}

func (r UpdateEmployerRequest) IsValid() error {
	if strings.TrimSpace(r.CompanyName.String()) == "" {
		return errors.New("company_name is required")
	}
	return nil
}

func ValidateSeekerName(firstName, lastName string) error {
	if strings.TrimSpace(firstName) == "" {
		return errors.New("first_name is required")
	}
	if strings.TrimSpace(lastName) == "" {
		return errors.New("last_name is required")
	}
	return nil
}
