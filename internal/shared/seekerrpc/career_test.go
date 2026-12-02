package seekerrpc

import (
	"reflect"
	"strings"
	"testing"

	seekerv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/protobuf/proto"
)

func TestCareerRoundTrip(t *testing.T) {
	year := int16(2020)
	career := models.CareerDetails{
		ExperienceItems: []models.ExperienceItem{{CompanyName: proto.String("Example"), IsCurrent: true}},
		EducationItems:  []models.EducationItem{{Institution: proto.String("University"), CompletionYear: &year}},
		Skills:          []models.NamedItem{{Name: "Go"}},
		Projects:        []models.ProjectItem{{Title: proto.String("Portfolio")}},
	}
	if got := CareerResponseFromProto(CareerToProto(career)); !reflect.DeepEqual(got, career) {
		t.Fatalf("got %v, want %v", got, career)
	}
	input := CareerInputToProto(career)
	input.Skills.Items[0].Name = " Go "
	got, err := CareerInputFromProto(input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, career) {
		t.Fatalf("got %v, want %v", got, career)
	}
}

func TestCareerCollectionPresence(t *testing.T) {
	var omitted models.CareerDetails
	got, err := CareerInputFromProto(CareerInputToProto(omitted))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, omitted) {
		t.Fatalf("got %v, want %v", got, omitted)
	}

	empty := models.CareerDetails{
		ExperienceItems: []models.ExperienceItem{},
		EducationItems:  []models.EducationItem{},
		Skills:          []models.NamedItem{},
		Projects:        []models.ProjectItem{},
	}
	input := CareerInputToProto(empty)
	input.ExperienceItems.Items = nil
	input.EducationItems.Items = nil
	input.Skills.Items = nil
	input.Projects.Items = nil
	got, err = CareerInputFromProto(input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, empty) {
		t.Fatalf("got %v, want %v", got, empty)
	}
	if got := CareerResponseFromProto(nil); !reflect.DeepEqual(got, empty) {
		t.Fatalf("got %v, want %v", got, empty)
	}
}

func TestCareerProtoInvalidYear(t *testing.T) {
	_, err := CareerInputFromProto(&seekerv1.CareerInput{
		EducationItems: &seekerv1.EducationItems{Items: []*seekerv1.EducationItem{{CompletionYear: proto.Int32(32768)}}},
	})
	if err == nil || !strings.Contains(err.Error(), "completion_year is out of range") {
		t.Fatalf("error = %v, want message containing %q", err, "completion_year is out of range")
	}
}

func TestCareerResponseNilEntries(t *testing.T) {
	got := CareerResponseFromProto(&seekerv1.CareerDetails{
		ExperienceItems: []*seekerv1.ExperienceItem{nil},
		EducationItems:  []*seekerv1.EducationItem{nil},
		Skills:          []*seekerv1.Skill{nil},
		Projects:        []*seekerv1.ProjectItem{nil},
	})
	want := models.CareerDetails{
		ExperienceItems: []models.ExperienceItem{{}},
		EducationItems:  []models.EducationItem{{}},
		Skills:          []models.NamedItem{{}},
		Projects:        []models.ProjectItem{{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
