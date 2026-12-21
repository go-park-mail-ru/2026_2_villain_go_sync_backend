package pdf

import (
	"bytes"
	"embed"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-pdf/fpdf"
	"golang.org/x/image/font/sfnt"
)

//go:embed fonts/*.ttf
var fonts embed.FS

type Generator struct {
	regularFont, boldFont font
}

type font struct {
	data []byte
	face *sfnt.Font
}

type document struct {
	*fpdf.Fpdf
	fonts *Generator
}

type color struct {
	r int
	g int
	b int
}

const (
	fieldHeight   = 5.2
	itemHeight    = 6
	sectionHeight = 11
)

var (
	primaryColor = color{r: 35, g: 55, b: 85}
	textColor    = color{r: 55, g: 65, b: 75}
	mutedColor   = color{r: 140, g: 140, b: 140}
	lineColor    = color{r: 205, g: 215, b: 225}
)

func loadFont(path string) (font, error) {
	data, err := fonts.ReadFile(path)
	if err != nil {
		return font{}, err
	}
	face, err := sfnt.Parse(data)
	if err != nil {
		return font{}, err
	}
	return font{data: data, face: face}, nil
}

func (f font) displayText(value string) string {
	var buf sfnt.Buffer
	return strings.Map(func(r rune) rune {
		if r >= ' ' && r <= '~' {
			return r
		}
		if r == '\u200d' || r == '\ufe0e' || r == '\ufe0f' {
			return -1
		}
		if r > 0xffff {
			return utf8.RuneError
		}
		glyph, err := f.face.GlyphIndex(&buf, r)
		if err != nil || glyph == 0 {
			return utf8.RuneError
		}
		return r
	}, value)
}

func NewGenerator() (*Generator, error) {
	regular, err := loadFont("fonts/Roboto-Regular.ttf")
	if err != nil {
		return nil, fmt.Errorf("read regular font: %w", err)
	}

	bold, err := loadFont("fonts/Roboto-Bold.ttf")
	if err != nil {
		return nil, fmt.Errorf("read bold font: %w", err)
	}

	return &Generator{
		regularFont: regular,
		boldFont:    bold,
	}, nil
}

func (g *Generator) newDocument() (*document, error) {
	doc := fpdf.New("P", "mm", "A4", "")

	doc.SetMargins(16, 16, 16)
	doc.SetAutoPageBreak(false, 16)

	doc.AddUTF8FontFromBytes("Roboto", "", g.regularFont.data)
	doc.AddUTF8FontFromBytes("Roboto", "B", g.boldFont.data)

	if err := doc.Error(); err != nil {
		return nil, fmt.Errorf("initialize PDF fonts: %w", err)
	}

	doc.AddPage()
	return &document{Fpdf: doc, fonts: g}, nil
}

func (g *Generator) GeneratePDF(resume dto.ResumeData) (result []byte, err error) {
	defer func() {
		if recover() != nil {
			result = nil
			err = fmt.Errorf("generate PDF: unexpected rendering failure")
		}
	}()

	doc, err := g.newDocument()
	if err != nil {
		return nil, err
	}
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

func (g *Generator) renderHeader(doc *document, r dto.ResumeData) {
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
			9.5, fieldHeight, "", mutedColor,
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

func (g *Generator) renderDescription(doc *document, r dto.ResumeData) {
	writeSection(doc, "О себе")

	description := cleanText(r.Description)

	if description == "" {
		description = cleanText(r.About)
	}

	writeText(doc, description, 9.5, fieldHeight, "", textColor)
}

func (g *Generator) renderExperience(doc *document, r dto.ResumeData) {
	writeSection(doc, "Опыт работы")

	legacy := cleanText(r.Experience)

	if legacy != "" {
		writeText(doc, legacy, 9.5, fieldHeight, "", textColor)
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
		ensureSpace(doc, itemHeight+fieldHeight)

		heading := joinNonEmpty(
			" — ",
			optionalText(item.CompanyName),
			optionalText(item.PositionTitle),
		)

		writeText(
			doc,
			valueOrMissing(heading),
			10.5, itemHeight, "B", textColor,
		)

		writeField(
			doc,
			"Период работы",
			formatPeriod(optionalText(item.StartedOn), item.EndedOn, item.IsCurrent),
		)

		writeField(doc, "Достижения и обязанности", optionalText(item.Achievements))
	}
}

func (g *Generator) renderEducation(doc *document, r dto.ResumeData) {
	writeSection(doc, "Образование")

	legacy := cleanText(r.Education)

	if legacy != "" {
		writeText(doc, legacy, 9.5, fieldHeight, "", textColor)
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
		ensureSpace(doc, itemHeight+fieldHeight)

		writeText(
			doc,
			valueOrMissing(optionalText(item.Institution)),
			10.5, itemHeight, "B", textColor,
		)

		writeField(doc, "Тип образования", optionalText(item.RecordType))
		writeField(doc, "Специальность", optionalText(item.Specialization))

		year := "Отсутствует"
		if item.CompletionYear != nil {
			year = strconv.Itoa(int(*item.CompletionYear))
		}

		writeField(doc, "Год окончания", year)
	}
}

func (g *Generator) renderSkills(doc *document, r dto.ResumeData) {
	writeSection(doc, "Навыки")

	if len(r.Skills) == 0 {
		writeMissing(doc)
		return
	}

	for _, skill := range r.Skills {
		writeText(
			doc,
			"• "+valueOrMissing(skill.Name),
			9.5, fieldHeight, "", textColor,
		)
	}
}

func (g *Generator) renderProjects(doc *document, r dto.ResumeData) {
	writeSection(doc, "Проекты")

	if len(r.Projects) == 0 {
		writeMissing(doc)
		return
	}

	for i, project := range r.Projects {
		if i > 0 {
			doc.Ln(4)
		}
		ensureSpace(doc, itemHeight+fieldHeight)

		writeText(
			doc,
			valueOrMissing(optionalText(project.Title)),
			10.5, itemHeight, "B", textColor,
		)

		writeURL(doc, "Ссылка", optionalText(project.URL))
		writeField(doc, "Описание", optionalText(project.Description))
	}
}

func (g *Generator) renderAdditional(doc *document, r dto.ResumeData) {
	writeSection(doc, "Дополнительная информация")

	writeField(doc, "Языки", r.Languages)
	writeURL(doc, "Портфолио", r.PortfolioURL)
}

func writeSection(doc *document, title string) {
	ensureSpace(doc, sectionHeight+itemHeight+fieldHeight)

	writeText(doc, title, 12, 7, "B", primaryColor)

	left, _, right, _ := doc.GetMargins()
	pageWidth, _ := doc.GetPageSize()
	y := doc.GetY() + 1

	doc.SetDrawColor(lineColor.r, lineColor.g, lineColor.b)
	doc.SetLineWidth(0.3)
	doc.Line(left, y, pageWidth-right, y)

	doc.SetY(y + 3)
}

func optionalText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func writeField(doc *document, label, value string) {
	if strings.TrimSpace(value) == "" {
		value = "Отсутствует"
	}
	writeText(
		doc,
		label+": "+cleanText(value),
		9.5, fieldHeight, "", textColor,
	)
}

func writeURL(doc *document, label, value string) {
	value = valueOrMissing(value)
	writeLines(doc, label+": "+value, 9.5, fieldHeight, "", textColor, value)
}

func writeMissing(doc *document) {
	writeText(doc, "Отсутствует", 9.5, fieldHeight, "", mutedColor)
}

func writeText(
	doc *document,
	value string,
	fontSize float64,
	lineHeight float64,
	style string,
	textColor color,
) {
	value = strings.TrimSpace(value)

	if value == "" {
		value = "Отсутствует"
		textColor = mutedColor
	}

	writeLines(doc, value, fontSize, lineHeight, style, textColor, "")
}

func writeLines(doc *document, value string, fontSize, lineHeight float64, style string, color color, exactURL string) {
	face := doc.fonts.regularFont
	if style == "B" {
		face = doc.fonts.boldFont
	}
	left, _, right, _ := doc.GetMargins()
	pageWidth, _ := doc.GetPageSize()
	maxWidth := pageWidth - left - right
	doc.SetFont("Roboto", style, fontSize)
	doc.SetTextColor(color.r, color.g, color.b)

	for _, paragraph := range strings.Split(value, "\n") {
		for _, line := range face.wrapByWords(doc, paragraph, maxWidth, exactURL) {
			ensureSpace(doc, lineHeight)
			y := doc.GetY()
			if line.text != "" {
				doc.Text(left, y+lineHeight*0.8, line.text)
			}
			for _, link := range line.links {
				doc.LinkString(left+link.offset, y, link.width, lineHeight, link.target)
			}
			doc.SetY(y + lineHeight)
		}
	}
}

type textLine struct {
	text  string
	links []lineLink
}

type lineLink struct {
	target        string
	offset, width float64
}

func (f font) wrapByWords(doc *document, value string, maxWidth float64, exactURL string) []textLine {
	var lines []textLine
	var line textLine
	var width float64
	space := doc.GetStringWidth(" ")

	flush := func() {
		lines = append(lines, line)
		line = textLine{}
		width = 0
	}

	for _, word := range strings.Fields(value) {
		target, prefix, suffix := linkTarget(word, word == exactURL)
		word = f.displayText(word)
		wordWidth := doc.GetStringWidth(word)
		if line.text != "" && wordWidth <= maxWidth && width+space+wordWidth > maxWidth {
			flush()
		}

		offset := width
		if line.text != "" {
			offset += space
		}
		start := 0
		addPart := func(part string) {
			if line.text != "" {
				line.text += " "
			}
			line.text += part
			width = offset + doc.GetStringWidth(part)
			if target != "" {
				from := max(0, prefix-start)
				to := min(len(part), len(word)-suffix-start)
				if from < to {
					line.links = append(line.links, lineLink{
						target: target,
						offset: offset + doc.GetStringWidth(part[:from]),
						width:  doc.GetStringWidth(part[from:to]),
					})
				}
			}
		}

		if wordWidth > maxWidth {
			end := offset
			for i, r := range word {
				charWidth := doc.GetStringWidth(string(r))
				if end+charWidth > maxWidth && (i > start || line.text != "") {
					if i > start {
						addPart(word[start:i])
					}
					flush()
					start, offset, end = i, 0, 0
				}
				end += charWidth
			}
		}
		addPart(word[start:])
	}
	return append(lines, line)
}

func linkTarget(word string, exact bool) (target string, prefix, suffix int) {
	if !strings.Contains(word, "://") && !strings.Contains(word, "www.") {
		return "", 0, 0
	}
	address := word
	if !exact {
		address = strings.TrimLeft(address, "([<{«“\"")
		prefix = len(word) - len(address)
		address = strings.TrimRight(address, ".,;:!?…»”\"")
		for _, pair := range []string{"()", "[]", "{}", "<>"} {
			open, close := pair[:1], pair[1:]
			if strings.HasSuffix(address, close) && strings.Count(address, close) > strings.Count(address, open) {
				address = strings.TrimSuffix(address, close)
			}
		}
		suffix = len(word) - prefix - len(address)
	}
	if strings.HasPrefix(address, "www.") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", 0, 0
	}
	return u.String(), prefix, suffix
}

func ensureSpace(doc *document, height float64) {
	_, pageHeight := doc.GetPageSize()
	_, top, _, bottom := doc.GetMargins()

	if doc.GetY()+height > pageHeight-bottom {
		doc.AddPage()
		doc.SetY(top)
	}
}

var htmlEntity = regexp.MustCompile(`&(?:#[0-9]+|#[xX][0-9a-fA-F]+|[a-zA-Z][a-zA-Z0-9]+);`)

func cleanText(value string) string {
	value = htmlEntity.ReplaceAllStringFunc(value, html.UnescapeString)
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
	switch models.WorkSchedule(strings.ToLower(strings.TrimSpace(value))) {
	case models.WorkScheduleFiveTwo:
		return "5/2"
	case models.WorkScheduleTwoTwo:
		return "2/2"
	case models.WorkScheduleFlexible:
		return "Гибкий график"
	case "full_day":
		return "Полный день"
	case models.WorkScheduleShift:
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
