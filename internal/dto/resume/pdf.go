package resume

import "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"

type ResumeData struct {
	FirstName string
	LastName  string
	Phone     string
	Email     string
	Messenger string
	About     string

	Title          string
	Description    string
	Experience     string
	Education      string
	TargetPosition string
	City           string
	EmploymentType string
	WorkFormat     string
	WorkSchedule   string
	Languages      string
	PortfolioURL   string
	SalaryFrom     *string

	models.CareerDetails
}
