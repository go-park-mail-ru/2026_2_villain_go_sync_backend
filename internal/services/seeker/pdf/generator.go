package pdf

import (
	"bytes"
	"embed"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-pdf/fpdf"
)

//go:embed fonts/*.ttf
var fonts embed.FS

type Generator struct {
	regularFont []byte
	boldFont    []byte
}

type color struct {
	r int
	g int
	b int
}

var (
	primaryColor = color{r: 35, g: 55, b: 85}
	textColor    = color{r: 55, g: 65, b: 75}
	mutedColor   = color{r: 140, g: 140, b: 140}
	lineColor    = color{r: 205, g: 215, b: 225}
)

func NewGenerator() (*Generator, error) {
	regular, err := fonts.ReadFile("fonts/Roboto-Regular.ttf")
	if err != nil {
		return nil, fmt.Errorf("read regular font: %w", err)
	}

	bold, err := fonts.ReadFile("fonts/Roboto-Bold.ttf")
	if err != nil {
		return nil, fmt.Errorf("read bold font: %w", err)
	}

	return &Generator{
		regularFont: regular,
		boldFont:    bold,
	}, nil
}

func (g *Generator) GeneratePDF(resume dto.ResumeData) ([]byte, error) {
	doc := fpdf.New("P", "mm", "A4", "")

	doc.SetMargins(16, 16, 16)
	doc.SetAutoPageBreak(false, 16)

	doc.AddUTF8FontFromBytes("Roboto", "", g.regularFont)
	doc.AddUTF8FontFromBytes("Roboto", "B", g.boldFont)

	if err := doc.Error(); err != nil {
		return nil, fmt.Errorf("initialize PDF fonts: %w", err)
	}

	doc.AddPage()

	g.renderHeader(doc, resume)
	g.renderDescription(doc, resume)
	g.renderExperience(doc, resume)
	g.renderEducation(doc, resume)
	g.renderSkills(doc, resume)
	g.renderProjects(doc, resume)
	g.renderAdditional(doc, resume)

	if err := doc.Error(); err != nil {
		return nil, fmt.Errorf("generate PDF: %w", err)
	}

	var buffer bytes.Buffer

	if err := doc.Output(&buffer); err != nil {
		return nil, fmt.Errorf("write PDF: %w", err)
	}

	return buffer.Bytes(), nil
}

func (g *Generator) renderHeader(doc *fpdf.Fpdf, r dto.ResumeData) {
	fullName := strings.TrimSpace(
		strings.Join([]string{
			cleanText(r.FirstName),
			cleanText(r.LastName),
		}, " "),
	)

	if fullName == "" {
		fullName = "Имя не указано"
	}

	writeText(doc, fullName, 22, 11, "B", primaryColor)

	writeText(
		doc,
		"Желаемая должность: "+valueOrMissing(r.TargetPosition),
		11, 6, "", textColor,
	)

	if cleanText(r.Title) != "" {
		writeText(
			doc,
			"Название резюме: "+cleanText(r.Title),
			9.5, 5.2, "", mutedColor,
		)
	}

	doc.Ln(2)

	writeField(doc, "Город", r.City)
	writeField(doc, "Телефон", r.Phone)
	writeField(doc, "Email", r.Email)
	writeField(doc, "Мессенджер", r.Messenger)

	doc.Ln(2)

	writeField(doc, "Занятость", employmentLabel(r.EmploymentType))
	writeField(doc, "Формат работы", workFormatLabel(r.WorkFormat))
	writeField(doc, "График работы", scheduleLabel(r.WorkSchedule))

	salary := "Отсутствует"
	if r.SalaryFrom != nil {
		salary = "от " + formatSalary(*r.SalaryFrom)
	}

	writeField(doc, "Желаемая зарплата", salary)

	doc.Ln(3)
}

func (g *Generator) renderDescription(doc *fpdf.Fpdf, r dto.ResumeData) {
	writeSection(doc, "О себе")

	description := cleanText(r.Description)

	if description == "" {
		description = cleanText(r.About)
	}

	writeText(doc, description, 9.5, 5.2, "", textColor)
}

func (g *Generator) renderExperience(doc *fpdf.Fpdf, r dto.ResumeData) {
	writeSection(doc, "Опыт работы")

	legacy := cleanText(r.Experience)

	if legacy != "" {
		writeText(doc, legacy, 9.5, 5.2, "", textColor)
		doc.Ln(2)
	}

	if len(r.ExperienceItems) == 0 {
		if legacy == "" {
			writeMissing(doc)
		}
		return
	}

	for i, item := range r.ExperienceItems {
		if i > 0 {
			doc.Ln(4)
		}

		heading := joinNonEmpty(
			" — ",
			item.CompanyName,
			item.PositionTitle,
		)

		writeText(
			doc,
			valueOrMissing(heading),
			10.5, 6, "B", textColor,
		)

		writeField(
			doc,
			"Период работы",
			formatPeriod(item.StartedOn, item.EndedOn, item.IsCurrent),
		)

		writeField(doc, "Достижения и обязанности", item.Achievements)
	}
}

func (g *Generator) renderEducation(doc *fpdf.Fpdf, r dto.ResumeData) {
	writeSection(doc, "Образование")

	legacy := cleanText(r.Education)

	if legacy != "" {
		writeText(doc, legacy, 9.5, 5.2, "", textColor)
		doc.Ln(2)
	}

	if len(r.EducationItems) == 0 {
		if legacy == "" {
			writeMissing(doc)
		}
		return
	}

	for i, item := range r.EducationItems {
		if i > 0 {
			doc.Ln(4)
		}

		writeText(
			doc,
			valueOrMissing(item.Institution),
			10.5, 6, "B", textColor,
		)

		writeField(doc, "Тип образования", item.RecordType)
		writeField(doc, "Специальность", item.Specialization)

		year := "Отсутствует"
		if item.CompletionYear != nil {
			year = strconv.Itoa(*item.CompletionYear)
		}

		writeField(doc, "Год окончания", year)
	}
}

func (g *Generator) renderSkills(doc *fpdf.Fpdf, r dto.ResumeData) {
	writeSection(doc, "Навыки")

	if len(r.Skills) == 0 {
		writeMissing(doc)
		return
	}

	for _, skill := range r.Skills {
		writeText(
			doc,
			"• "+valueOrMissing(skill.Name),
			9.5, 5.2, "", textColor,
		)
	}
}

func (g *Generator) renderProjects(doc *fpdf.Fpdf, r dto.ResumeData) {
	writeSection(doc, "Проекты")

	if len(r.Projects) == 0 {
		writeMissing(doc)
		return
	}

	for i, project := range r.Projects {
		if i > 0 {
			doc.Ln(4)
		}

		writeText(
			doc,
			valueOrMissing(project.Title),
			10.5, 6, "B", textColor,
		)

		writeField(doc, "Ссылка", project.URL)
		writeField(doc, "Описание", project.Description)
	}
}

func (g *Generator) renderAdditional(doc *fpdf.Fpdf, r dto.ResumeData) {
	writeSection(doc, "Дополнительная информация")

	writeField(doc, "Языки", r.Languages)
	writeField(doc, "Портфолио", r.PortfolioURL)
}

func writeSection(doc *fpdf.Fpdf, title string) {
	ensureSpace(doc, 14)

	writeText(doc, title, 12, 7, "B", primaryColor)

	left, _, right, _ := doc.GetMargins()
	pageWidth, _ := doc.GetPageSize()
	y := doc.GetY() + 1

	doc.SetDrawColor(lineColor.r, lineColor.g, lineColor.b)
	doc.SetLineWidth(0.3)
	doc.Line(left, y, pageWidth-right, y)

	doc.SetY(y + 3)
}

func writeField(doc *fpdf.Fpdf, label, value string) {
	writeText(
		doc,
		label+": "+valueOrMissing(value),
		9.5, 5.2, "", textColor,
	)
}

func writeMissing(doc *fpdf.Fpdf) {
	writeText(doc, "Отсутствует", 9.5, 5.2, "", mutedColor)
}

func writeText(
	doc *fpdf.Fpdf,
	value string,
	fontSize float64,
	lineHeight float64,
	style string,
	textColor color,
) {
	value = cleanText(value)

	if value == "" {
		value = "Отсутствует"
		textColor = mutedColor
	}

	left, top, right, bottom := doc.GetMargins()
	pageWidth, pageHeight := doc.GetPageSize()

	maxWidth := pageWidth - left - right
	y := doc.GetY()

	paragraphs := strings.Split(value, "\n")

	for _, paragraph := range paragraphs {
		lines := wrapByWords(doc, paragraph, maxWidth, fontSize, style)

		for _, line := range lines {
			if y+lineHeight > pageHeight-bottom {
				doc.AddPage()
				y = top
			}

			if line != "" {
				doc.SetFont("Roboto", style, fontSize)

				actualSize := fontSize
				lineWidth := doc.GetStringWidth(line)

				if lineWidth > maxWidth {
					actualSize = fontSize * maxWidth / lineWidth
				}

				doc.SetFont("Roboto", style, actualSize)
				doc.SetTextColor(textColor.r, textColor.g, textColor.b)
				doc.Text(left, y+lineHeight*0.8, line)
			}

			y += lineHeight
		}
	}

	doc.SetY(y)
}

func wrapByWords(
	doc *fpdf.Fpdf,
	value string,
	maxWidth float64,
	fontSize float64,
	style string,
) []string {
	doc.SetFont("Roboto", style, fontSize)

	words := strings.Fields(value)

	if len(words) == 0 {
		return []string{""}
	}

	var lines []string
	currentLine := ""

	for _, word := range words {
		if currentLine == "" {
			currentLine = word
			continue
		}

		candidate := currentLine + " " + word

		if doc.GetStringWidth(candidate) <= maxWidth {
			currentLine = candidate
		} else {
			lines = append(lines, currentLine)
			currentLine = word
		}
	}

	if currentLine != "" {
		lines = append(lines, currentLine)
	}

	return lines
}

func ensureSpace(doc *fpdf.Fpdf, height float64) {
	_, pageHeight := doc.GetPageSize()
	_, top, _, bottom := doc.GetMargins()

	if doc.GetY()+height > pageHeight-bottom {
		doc.AddPage()
		doc.SetY(top)
	}
}

func cleanText(value string) string {
	value = html.UnescapeString(value)
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")

	return strings.TrimSpace(value)
}

func valueOrMissing(value string) string {
	value = cleanText(value)

	if value == "" {
		return "Отсутствует"
	}

	return value
}

func joinNonEmpty(separator string, values ...string) string {
	var result []string

	for _, value := range values {
		value = cleanText(value)

		if value != "" {
			result = append(result, value)
		}
	}

	return strings.Join(result, separator)
}

func employmentLabel(value string) string {
	switch strings.ToLower(value) {
	case "full":
		return "Полная занятость"
	case "part":
		return "Частичная занятость"
	case "project":
		return "Проектная работа"
	case "internship":
		return "Стажировка"
	default:
		return valueOrMissing(value)
	}
}

func workFormatLabel(value string) string {
	switch strings.ToLower(value) {
	case "remote":
		return "Удалённая работа"
	case "office":
		return "Работа в офисе"
	case "hybrid":
		return "Гибридный формат"
	default:
		return valueOrMissing(value)
	}
}

func scheduleLabel(value string) string {
	switch strings.ToLower(value) {
	case "flexible":
		return "Гибкий график"
	case "full_day":
		return "Полный день"
	case "shift":
		return "Сменный график"
	default:
		return valueOrMissing(value)
	}
}

func formatSalary(value string) string {
	whole, fraction, _ := strings.Cut(value, ".")

	var result strings.Builder

	for i, char := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			result.WriteByte(' ')
		}

		result.WriteRune(char)
	}

	if fraction != "" && fraction != "00" {
		result.WriteByte(',')
		result.WriteString(fraction)
	}

	return result.String()
}

func formatDate(value string) string {
	value = cleanText(value)

	layouts := []string{
		"2006-01-02",
		time.RFC3339Nano,
		time.RFC3339,
	}

	for _, layout := range layouts {
		date, err := time.Parse(layout, value)
		if err == nil {
			return date.Format("02.01.2006")
		}
	}

	return value
}

func formatPeriod(start string, end *string, isCurrent bool) string {
	start = formatDate(start)

	var finish string

	switch {
	case isCurrent:
		finish = "по настоящее время"
	case end != nil && cleanText(*end) != "":
		finish = formatDate(*end)
	}

	switch {
	case start != "" && finish != "":
		return start + " — " + finish
	case start != "":
		return start + " — дата окончания не указана"
	case finish != "":
		return "Дата начала не указана — " + finish
	default:
		return "Отсутствует"
	}
}
