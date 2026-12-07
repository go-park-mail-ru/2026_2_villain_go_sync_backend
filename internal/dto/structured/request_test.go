package structured

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCareerDetailsModel(t *testing.T) {
	var request CareerDetails
	if err := json.Unmarshal([]byte(`{
		"experience_items":[{"company_name":"Example","position_title":"Engineer","started_on":"2022-01-01","ended_on":"2023-01-01"}],
		"education_items":[{"institution":"University","completion_year":2021}],
		"skills":[{"name":" Go "}],
		"projects":[{"title":"Portfolio"}]
	}`), &request); err != nil {
		t.Fatal(err)
	}
	got, err := request.Model(true)
	if err != nil {
		t.Fatal(err)
	}
	if *got.ExperienceItems[0].PositionTitle != "Engineer" {
		t.Fatalf("got %v, want %v", *got.ExperienceItems[0].PositionTitle, "Engineer")
	}
	if *got.EducationItems[0].CompletionYear != int16(2021) {
		t.Fatalf("got %v, want %v", *got.EducationItems[0].CompletionYear, int16(2021))
	}
	if got.Skills[0].Name != "Go" {
		t.Fatalf("got %v, want %v", got.Skills[0].Name, "Go")
	}
	if *got.Projects[0].Title != "Portfolio" {
		t.Fatalf("got %v, want %v", *got.Projects[0].Title, "Portfolio")
	}
}

func TestCareerDetailsValidation(t *testing.T) {
	for _, tc := range []struct {
		name, body, message string
		profile             bool
	}{
		{"limit", `{"projects":[{},{},{},{},{},{}]}`, "at most", false},
		{"required experience fields", `{"experience_items":[{}]}`, "requires company_name and position_title", true},
		{"current with end date", `{"experience_items":[{"is_current":true,"ended_on":"2024-02-01"}]}`, "cannot have ended_on", false},
		{"invalid start", `{"experience_items":[{"started_on":"2024-02-30"}]}`, "started_on must be a date", false},
		{"invalid end", `{"experience_items":[{"ended_on":"0000-01-01"}]}`, "ended_on must be a date", false},
		{"reversed dates", `{"experience_items":[{"started_on":"2024-02-01","ended_on":"2024-01-01"}]}`, "must not precede", false},
		{"empty project", `{"projects":[{"title":" "}]}`, "must have a title", false},
		{"empty skill", `{"skills":[{"name":" "}]}`, "empty name", false},
		{"duplicate skill", `{"skills":[{"name":" Go "},{"name":"go"}]}`, "duplicate name", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var request CareerDetails
			if err := json.Unmarshal([]byte(tc.body), &request); err != nil {
				t.Fatal(err)
			}
			_, err := request.Model(tc.profile)
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error = %v, want message containing %q", err, tc.message)
			}
		})
	}
}

func TestCompanyDetailsModel(t *testing.T) {
	for _, tc := range []struct{ name, body, message string }{
		{"valid", `{"technologies":[{"name":" PostgreSQL "}],"culture":[{"title":"Collaboration"}]}`, ""},
		{"culture limit", `{"culture":[{},{},{}]}`, "at most 2 culture items"},
		{"duplicate technology", `{"technologies":[{"name":"Go"},{"name":"GO"}]}`, "technologies: item 1 has a duplicate name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var request CompanyDetails
			if err := json.Unmarshal([]byte(tc.body), &request); err != nil {
				t.Fatal(err)
			}
			got, err := request.Model()
			if tc.message != "" {
				if err == nil || !strings.Contains(err.Error(), tc.message) {
					t.Fatalf("error = %v, want message containing %q", err, tc.message)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Technologies[0].Name != "PostgreSQL" {
				t.Fatalf("got %v, want %v", got.Technologies[0].Name, "PostgreSQL")
			}
			if *got.Culture[0].Title != "Collaboration" {
				t.Fatalf("got %v, want %v", *got.Culture[0].Title, "Collaboration")
			}
		})
	}
}
