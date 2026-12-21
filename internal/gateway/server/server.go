package server

import (
	"net/http"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/middleware"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/metrics"
)

type Handlers struct {
	Health          http.Handler
	RuntimeConfig   http.Handler
	OnlineConfAdmin http.Handler

	Register http.Handler
	Login    http.Handler
	Refresh  http.Handler
	Logout   http.Handler
	Me       http.Handler

	ListVacancies         http.Handler
	GetVacancy            http.Handler
	CreateVacancy         http.Handler
	ListEmployerVacancies http.Handler
	UpdateVacancy         http.Handler
	DeleteVacancy         http.Handler
	ListCategories        http.Handler

	ListFavoriteVacancies http.Handler
	AddFavoriteVacancy    http.Handler
	RemoveFavoriteVacancy http.Handler
	UpsertVacancyNote     http.Handler
	DeleteVacancyNote     http.Handler

	CreateResume http.Handler
	UpdateResume http.Handler
	DeleteResume http.Handler
	GetResume    http.Handler
	ListResumes  http.Handler
	DownloadPDF  http.Handler

	GetSeeker          http.Handler
	GetSeekerAvatar    http.Handler
	UpdateSeeker       http.Handler
	UploadSeekerAvatar http.Handler
	DeleteSeekerAvatar http.Handler

	GetEmployer        http.Handler
	GetEmployerLogo    http.Handler
	UpdateEmployer     http.Handler
	UploadEmployerLogo http.Handler
	DeleteEmployerLogo http.Handler

	ListNotifications       http.Handler
	UnreadCount             http.Handler
	NotificationStream      http.Handler
	DismissNotification     http.Handler
	MarkNotificationRead    http.Handler
	MarkNotificationsRead   http.Handler
	Indicators              http.Handler
	MarkApplicationSeen     http.Handler
	CreateApplication       http.Handler
	UpdateApplicationStatus http.Handler
	ListMyApplications      http.Handler
	ListEmployerApplicants  http.Handler
	ListVacancyApplicants   http.Handler
}

type Protect func(http.Handler) http.Handler

func New(h Handlers, protect Protect) http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /api/health", h.Health)
	runtimeConfig := protect(h.RuntimeConfig)
	mux.HandleFunc("GET /api/runtime-config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Add("Vary", "Cookie")
		runtimeConfig.ServeHTTP(w, r)
	})
	if h.OnlineConfAdmin != nil {
		mux.Handle("/api/onlineconf/admin/", h.OnlineConfAdmin)
	}

	mux.Handle("POST /api/register", h.Register)
	mux.Handle("POST /api/login", h.Login)
	mux.Handle("POST /api/refresh", h.Refresh)
	mux.Handle("POST /api/logout", h.Logout)
	mux.Handle("GET /api/me", protect(h.Me))

	mux.Handle("GET /api/vacancies", h.ListVacancies)
	mux.Handle("GET /api/vacancies/{id}", h.GetVacancy)
	mux.Handle("POST /api/vacancies", protect(h.CreateVacancy))
	mux.Handle("GET /api/employer/vacancies", protect(h.ListEmployerVacancies))
	mux.Handle("PATCH /api/vacancies/{id}", protect(h.UpdateVacancy))
	mux.Handle("DELETE /api/vacancies/{id}", protect(h.DeleteVacancy))
	mux.Handle("GET /api/vacancy-categories", h.ListCategories)

	mux.Handle("GET /api/favorites/vacancies", protect(h.ListFavoriteVacancies))
	mux.Handle("PUT /api/favorites/vacancies/{id}", protect(h.AddFavoriteVacancy))
	mux.Handle("DELETE /api/favorites/vacancies/{id}", protect(h.RemoveFavoriteVacancy))
	mux.Handle("PUT /api/favorites/vacancies/{id}/note", protect(h.UpsertVacancyNote))
	mux.Handle("DELETE /api/favorites/vacancies/{id}/note", protect(h.DeleteVacancyNote))

	mux.Handle("POST /api/resumes", protect(h.CreateResume))
	mux.Handle("PUT /api/resumes/{id}", protect(h.UpdateResume))
	mux.Handle("DELETE /api/resumes/{id}", protect(h.DeleteResume))
	mux.Handle("GET /api/resumes/{id}", protect(h.GetResume))
	mux.Handle("GET /api/resumes", protect(h.ListResumes))
	mux.Handle("GET /api/resumes/{id}/pdf", protect(h.DownloadPDF))

	mux.Handle("GET /api/seekers/{id}", h.GetSeeker)
	mux.Handle("GET /api/seekers/{id}/avatar", h.GetSeekerAvatar)
	mux.Handle("POST /api/profile/seeker", protect(h.UpdateSeeker))
	mux.Handle("PUT /api/profile/seeker", protect(h.UpdateSeeker))
	mux.Handle("PUT /api/me/avatar", protect(h.UploadSeekerAvatar))
	mux.Handle("DELETE /api/me/avatar", protect(h.DeleteSeekerAvatar))

	mux.Handle("GET /api/employers/{id}", h.GetEmployer)
	mux.Handle("GET /api/employers/{id}/logo", h.GetEmployerLogo)
	mux.Handle("POST /api/profile/employer", protect(h.UpdateEmployer))
	mux.Handle("PUT /api/profile/employer", protect(h.UpdateEmployer))
	mux.Handle("PUT /api/me/logo", protect(h.UploadEmployerLogo))
	mux.Handle("DELETE /api/me/logo", protect(h.DeleteEmployerLogo))

	mux.Handle("GET /api/notifications", protect(h.ListNotifications))
	mux.Handle("GET /api/notifications/unread-count", protect(h.UnreadCount))
	mux.Handle("GET /api/notifications/stream", protect(h.NotificationStream))
	mux.Handle("PATCH /api/notifications/{id}/dismiss", protect(h.DismissNotification))
	mux.Handle("PATCH /api/notifications/{id}/read", protect(h.MarkNotificationRead))
	mux.Handle("PATCH /api/notifications/read-all", protect(h.MarkNotificationsRead))
	mux.Handle("GET /api/me/indicators", protect(h.Indicators))
	mux.Handle("PATCH /api/applications/{id}/seen", protect(h.MarkApplicationSeen))
	mux.Handle("POST /api/vacancies/{id}/applications", protect(h.CreateApplication))
	mux.Handle("GET /api/employer/applications", protect(h.ListEmployerApplicants))
	mux.Handle("PATCH /api/employer/applications/{id}/status", protect(h.UpdateApplicationStatus))
	mux.Handle("GET /api/seeker/applications", protect(h.ListMyApplications))
	mux.Handle("GET /api/vacancies/{id}/applicants", protect(h.ListVacancyApplicants))

	observer := metrics.NewHTTPMetrics()
	mux.Handle("GET /metrics", observer.Handler())

	var handler http.Handler = mux
	handler = middleware.CSRF(handler)
	handler = middleware.CORS(handler)
	handler = middleware.AccessLog(mux, handler, observer)
	handler = middleware.RequestID(handler)

	return handler
}
