package pdf

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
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
		face := doc.fonts.regularFont
		if tc.style == "B" {
			face = doc.fonts.boldFont
		}
		lines := face.wrapByWords(doc, tc.word, maxWidth, "")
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
	lines := doc.fonts.regularFont.wrapByWords(doc, label+target, maxWidth, "")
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
		Description: strings.Repeat("Проектирую сервисы и проверяю изменения в нагрузочных тестах. ", 150),
		CareerDetails: models.CareerDetails{
			ExperienceItems: []models.ExperienceItem{{CompanyName: new("Команда"), Achievements: new(strings.Repeat("Интеграция", 85))}},
			Projects:        []models.ProjectItem{{Title: new("Инструменты разработки"), URL: &project}}},
		PortfolioURL: portfolio,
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
	year := int16(2024)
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

		CareerDetails: models.CareerDetails{
			ExperienceItems: []models.ExperienceItem{
				{
					CompanyName:   new("Genius"),
					PositionTitle: new("Backend Developer"),
					StartedOn:     new("2022-01-01"),
					EndedOn:       &endDate,
					Achievements:  new("Разрабатывал backend-сервисы на Go и PostgreSQL."),
				},
				{
					CompanyName:   new("Example Company"),
					PositionTitle: new("Junior Developer"),
					StartedOn:     new("2020-01-01"),
					IsCurrent:     true,
					Achievements:  new("Разрабатывал REST API."),
				},
			},

			EducationItems: []models.EducationItem{
				{
					RecordType:     new("Высшее образование"),
					Institution:    new("МГТУ"),
					CompletionYear: &year,
					Specialization: new("Информационные технологии"),
				},
			},

			Skills: []models.NamedItem{
				{Name: "Go"},
				{Name: "PostgreSQL"},
				{Name: "Docker"},
				{Name: "gRPC"},
			},

			Projects: []models.ProjectItem{
				{
					Title:       new("Backend project"),
					URL:         new("https://github.com/example/project"),
					Description: new("REST API written in Go."),
				},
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

func TestGeneratePDFUnsupportedUnicode(t *testing.T) {
	g := testGenerator(t)
	const supported = "Ёж № 42 — 123 ₽ • Café Ελληνικά ©"
	for _, face := range []font{g.regularFont, g.boldFont} {
		if got := face.displayText(supported); got != supported {
			t.Fatalf("supported text changed to %q", got)
		}
		if got := face.displayText("А🚀東𐀀Б"); got != "А���Б" {
			t.Fatalf("unsupported text = %q", got)
		}
	}
	for _, data := range []dto.ResumeData{
		{FirstName: "Анна 👩‍💻", Description: "東京 서울. Запуск проекта 🚀.", TargetPosition: "Разработчик",
			CareerDetails: models.CareerDetails{Projects: []models.ProjectItem{{Title: new("✨ Проект"), Description: new("Готово ✅")}}}},
		{FirstName: "Иван", Description: supported},
	} {
		result, err := g.GeneratePDF(data)
		if err != nil || !bytes.HasPrefix(result, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(result), []byte("%%EOF")) {
			t.Fatalf("invalid PDF, length = %d, err = %v", len(result), err)
		}
	}
}

func TestGeneratePDFRecoversLocally(t *testing.T) {
	g := testGenerator(t)
	broken := *g
	broken.regularFont.face = nil
	if data, err := broken.GeneratePDF(dto.ResumeData{Title: "Резюме"}); err == nil || data != nil {
		t.Fatalf("expected a rendering error, got %d bytes, %v", len(data), err)
	}
	if data, err := g.GeneratePDF(dto.ResumeData{Title: "Резюме"}); err != nil || len(data) == 0 {
		t.Fatalf("next document: %v", err)
	}
}

func TestLinkTarget(t *testing.T) {
	for _, tc := range []struct {
		word  string
		exact bool
		want  string
	}{
		{"https://example.org/demo.", false, "https://example.org/demo"},
		{"(https://example.org/a_(b)).", false, "https://example.org/a_(b)"},
		{"«https://example.org/docs?name=1&copy=2»,", false, "https://example.org/docs?name=1&copy=2"},
		{"https://example.org/a,b?x=%2F&x=3#page", false, "https://example.org/a,b?x=%2F&x=3#page"},
		{"https://example.org/a?x=1!", true, "https://example.org/a?x=1!"},
		{"https://example.org/end.", true, "https://example.org/end."},
		{"https://[::1]", false, "https://[::1]"},
		{"www.example.org;", false, "https://www.example.org"},
		{"file:///tmp/file", false, ""},
	} {
		got, _, _ := linkTarget(tc.word, tc.exact)
		if got != tc.want {
			t.Errorf("linkTarget(%q) = %q, want %q", tc.word, got, tc.want)
		}
	}
}

func TestWrappedURLWithPunctuation(t *testing.T) {
	g := testGenerator(t)
	doc, err := g.newDocument()
	if err != nil {
		t.Fatal(err)
	}
	doc.SetFont("Roboto", "", 9.5)
	target := "https://example.org/" + strings.Repeat("folder/", 60) + "doc?a=%2F&copy=2"
	visible := "«" + target + "»."
	lines := g.regularFont.wrapByWords(doc, visible, 175, "")
	var text strings.Builder
	var clickable float64
	for _, line := range lines {
		text.WriteString(line.text)
		for _, link := range line.links {
			if link.target != target {
				t.Fatalf("URL changed to %q", link.target)
			}
			clickable += link.width
		}
	}
	if len(lines) < 2 || text.String() != visible || math.Abs(clickable-doc.GetStringWidth(target)) > 0.001 {
		t.Fatal("link text or annotation bounds changed")
	}
	result, err := g.GeneratePDF(dto.ResumeData{Description: "Ссылка " + visible, PortfolioURL: target + "!"})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(result, []byte("/URI ("+target+")")) < 2 || bytes.Count(result, []byte("/URI ("+target+"!)")) < 2 {
		t.Fatal("lost original URL or query parameters")
	}
}
