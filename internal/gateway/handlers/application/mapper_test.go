package application

import (
	"encoding/json"
	"testing"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	"google.golang.org/protobuf/proto"
)

func TestSeekerApplicationFlatJSON(t *testing.T) {
	app := &pb.SeekerApplication{
		Id: 12, SeekerId: 5,
		Vacancy: &pb.ApplicationVacancyInfo{VacancyId: 7, VacancyTitle: "Engineer"},
		Resume:  &pb.ApplicationResumeInfo{ResumeTitle: "CV"},
		Status:  rejectionStatus(),
	}
	raw, err := json.Marshal(seekerApplicationResponse(app))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"id": "12", "seeker_id": "5", "vacancy_id": "7", "vacancy_title": `"Engineer"`,
		"resume_id": "null", "resume_title": `"CV"`, "status": `"rejected"`, "reason_code": `"skills_mismatch"`,
	} {
		if got := string(fields[key]); got != want {
			t.Errorf("%s = %s, want %s", key, got, want)
		}
	}
}

func TestApplicantFlatJSON(t *testing.T) {
	app := &pb.Applicant{
		ApplicationId: 12, SeekerId: 5,
		Vacancy: &pb.ApplicationVacancyInfo{VacancyId: 7},
		Resume:  &pb.ApplicationResumeInfo{ResumeId: proto.Int64(9)},
		Status:  rejectionStatus(),
	}
	raw, err := json.Marshal(applicantResponse(app))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"application_id": "12", "seeker_id": "5", "vacancy_id": "7",
		"resume_id": "9", "status": `"rejected"`, "reason_code": `"skills_mismatch"`,
	} {
		if got := string(fields[key]); got != want {
			t.Errorf("%s = %s, want %s", key, got, want)
		}
	}
}

func rejectionStatus() *pb.ApplicationStatus {
	return &pb.ApplicationStatus{
		Value:      pb.ApplicationStatusValue_APPLICATION_STATUS_REJECTED,
		ReasonCode: pb.RejectionReasonCode_REJECTION_REASON_SKILLS_MISMATCH.Enum(),
	}
}
