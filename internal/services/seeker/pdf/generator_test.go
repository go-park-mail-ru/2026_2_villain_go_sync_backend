package pdf

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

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

func testGenerator(t *testing.T) *Generator {
	t.Helper()
	generator, err := NewGenerator()
	if err != nil {
		t.Fatal(err)
	}
	return generator
}

func TestScheduleLabel(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"5_2", "5/2"},
		{"2_2", "2/2"},
		{"flexible", "Гибкий график"},
		{"shift", "Сменный график"},
		{"full_day", "Полный день"},
		{"", "Отсутствует"},
		{"Индивидуальный", "Индивидуальный"},
	} {
		if got := scheduleLabel(tc.value); got != tc.want {
			t.Errorf("scheduleLabel(%q) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestWrapLongWords(t *testing.T) {
	doc, err := testGenerator(t).newDocument()
	if err != nil {
		t.Fatal(err)
	}
	left, _, right, _ := doc.GetMargins()
	pageWidth, _ := doc.GetPageSize()
	maxWidth := pageWidth - left - right
	for _, tc := range []struct {
		word, style string
		size        float64
	}{
		{strings.Repeat("Широкий", 100), "B", 22},
		{strings.Repeat("Wm1", 500), "", 9.5},
	} {
		doc.SetFont("Roboto", tc.style, tc.size)
		lines := wrapByWords(doc, tc.word, maxWidth)
		var got strings.Builder
		for _, line := range lines {
			if line.text == "" || !utf8.ValidString(line.text) || doc.GetStringWidth(line.text) > maxWidth {
				t.Fatalf("invalid or overflowing line: %q", line.text)
			}
			got.WriteString(line.text)
		}
		if len(lines) < 2 || got.String() != tc.word {
			t.Fatal("word was not wrapped intact")
		}
	}
}

func TestLinkAcrossPages(t *testing.T) {
	doc, err := testGenerator(t).newDocument()
	if err != nil {
		t.Fatal(err)
	}
	const label = "Портфолио: "
	target := "https://example.com/" + strings.Repeat("project-", 75) + "?a=1&b=2"
	left, _, right, bottom := doc.GetMargins()
	pageWidth, pageHeight := doc.GetPageSize()
	maxWidth := pageWidth - left - right
	doc.SetFont("Roboto", "", 9.5)
	lines := wrapByWords(doc, label+target, maxWidth)
	var got strings.Builder
	for i, line := range lines {
		if len(line.links) != 1 || line.links[0].target != target {
			t.Fatalf("line %d missing full URL", i)
		}
		link := line.links[0]
		if link.width <= 0 || link.offset+link.width > maxWidth || (i == 0) != (link.offset > 0) {
			t.Fatalf("invalid link bounds on line %d: %+v", i, link)
		}
		got.WriteString(line.text)
	}
	if got.String() != label+target {
		t.Fatal("visible URL was changed")
	}
	doc.SetY(pageHeight - bottom - fieldHeight)
	writeField(doc, "Портфолио", target)
	if size, _ := doc.GetFontSize(); size != 9.5 || doc.PageNo() != 2 {
		t.Fatalf("font size = %v, pages = %d", size, doc.PageNo())
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	if bytes.Count(buf.Bytes(), []byte("/URI ("+target+")")) != len(lines) || bytes.Count(buf.Bytes(), []byte("/Annots [")) != 2 {
		t.Fatal("expected a full URL annotation for every line on both pages")
	}
}

func TestGenerateMultipagePDF(t *testing.T) {
	project := "https://example.org/" + strings.Repeat("projects/", 60)
	portfolio := "https://example.com/" + strings.Repeat("portfolio/", 40)
	resume := dto.ResumeData{
		FirstName: "Анна", LastName: "Соколова", TargetPosition: "Разработчик", WorkSchedule: "5_2",
		Description:     strings.Repeat("Проектирую сервисы и проверяю изменения в нагрузочных тестах. ", 150),
		ExperienceItems: []dto.ExperienceItem{{CompanyName: "Команда", Achievements: strings.Repeat("Интеграция", 85)}},
		Projects:        []dto.Project{{Title: "Инструменты разработки", URL: project}},
		PortfolioURL:    portfolio,
	}
	result, err := testGenerator(t).GeneratePDF(resume)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(result, []byte("/Type /Page\n")) < 3 || !bytes.HasSuffix(bytes.TrimSpace(result), []byte("%%EOF")) {
		t.Fatal("expected a complete multipage PDF")
	}
	for _, target := range []string{project, portfolio} {
		if bytes.Count(result, []byte("/URI ("+target+")")) < 2 {
			t.Fatal("missing annotations on wrapped link")
		}
	}
}

func TestGeneratePreview(t *testing.T) {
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

	result, err := testGenerator(t).GeneratePDF(resume)
	if err != nil {
		t.Fatal(err)
	}

	if len(result) == 0 {
		t.Fatal("generated PDF is empty")
	}

	err = os.WriteFile(filepath.Join(t.TempDir(), "resume-preview.pdf"), result, 0600)
	if err != nil {
		t.Fatal(err)
	}
}
