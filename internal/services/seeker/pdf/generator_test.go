package pdf

import (
	"os"
	"testing"

	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
)

func TestFormatSalary(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"0.00", "0"},
		{"0.01", "0,01"},
		{"100000.50", "100 000,50"},
		{"1000000.00", "1 000 000"},
		{"9999999999.99", "9 999 999 999,99"},
	} {
		if got := formatSalary(tc.value); got != tc.want {
			t.Errorf("formatSalary(%q) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestGeneratePreview(t *testing.T) {
	generator, err := NewGenerator()
	if err != nil {
		t.Fatal(err)
	}

	salary := "1000000.00"
	year := 2024
	endDate := "2025-01-01"

	resume := dto.ResumeData{
		FirstName: "Иван",
		LastName:  "Иванов",
		Phone:     "+7 999 123-45-67",
		Email:     "ivan@example.com",
		Messenger: "Telegram: @ivan",
		About:     "Backend developer",

		Title:          "Моё резюме",
		Description:    "Разрабатываю backend на Go. Работаю с PostgreSQL, Docker и gRPC.",
		TargetPosition: "Go Backend Developer",
		City:           "Москва",
		EmploymentType: "part",
		WorkFormat:     "remote",
		WorkSchedule:   "flexible",
		Languages:      "Русский, English",
		PortfolioURL:   "https://github.com/example",
		SalaryFrom:     &salary,

		ExperienceItems: []dto.ExperienceItem{
			{
				CompanyName:   "Genius",
				PositionTitle: "Backend Developer",
				StartedOn:     "2022-01-01",
				EndedOn:       &endDate,
				Achievements:  "Разрабатывал backend-сервисы на Go и PostgreSQL.",
			},
			{
				CompanyName:   "Example Company",
				PositionTitle: "Junior Developer",
				StartedOn:     "2020-01-01",
				IsCurrent:     true,
				Achievements:  "Разрабатывал REST API.",
			},
		},

		EducationItems: []dto.EducationItem{
			{
				RecordType:     "Высшее образование",
				Institution:    "МГТУ",
				CompletionYear: &year,
				Specialization: "Информационные технологии",
			},
		},

		Skills: []dto.Skill{
			{Name: "Go"},
			{Name: "PostgreSQL"},
			{Name: "Docker"},
			{Name: "gRPC"},
		},

		Projects: []dto.Project{
			{
				Title:       "Backend project",
				URL:         "https://github.com/example/project",
				Description: "REST API written in Go.",
			},
		},
	}

	result, err := generator.GeneratePDF(resume)
	if err != nil {
		t.Fatal(err)
	}

	if len(result) == 0 {
		t.Fatal("generated PDF is empty")
	}

	err = os.WriteFile("resume-preview.pdf", result, 0600)
	if err != nil {
		t.Fatal(err)
	}
}
