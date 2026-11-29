package usecase

import (
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository"
	application "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/usecase"
	tokenauth "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/security"
	auth "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/usecase"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/profile"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/usecase/vacancy"
)

type Config struct {
	Auth        *auth.AuthUsecase
	Vacancy     *vacancy.VacancyUsecase
	Resume      *resume.ResumeUsecase
	Profile     *profile.ProfileUsecase
	Application *application.ApplicationUsecase
}

func CreateConfig(repos *repository.Config, tokens *tokenauth.TokenManager) *Config {
	return &Config{
		Auth:    auth.NewAuthUsecase(repos.User, tokens),
		Vacancy: vacancy.NewVacancyUsecase(repos.Vacancy, repos.User),
		Resume:  resume.NewResumeUsecase(repos.Resume),
		Profile: profile.NewProfileUsecase(repos.Profile, repos.S3),
		Application: application.NewApplicationUsecase(
			repos.Application,
			repos.Resume,
			repos.Vacancy,
			repos.User,
		),
	}
}
