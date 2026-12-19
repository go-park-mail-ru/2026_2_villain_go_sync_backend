package resume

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

	ExperienceItems []ExperienceItem
	EducationItems  []EducationItem
	Skills          []Skill
	Projects        []Project
}

type ExperienceItem struct {
	CompanyName   string
	PositionTitle string
	StartedOn     string
	EndedOn       *string
	IsCurrent     bool
	Achievements  string
}

type EducationItem struct {
	RecordType     string
	Institution    string
	CompletionYear *int
	Specialization string
}

type Skill struct {
	Name string
}

type Project struct {
	Title       string
	URL         string
	Description string
}
