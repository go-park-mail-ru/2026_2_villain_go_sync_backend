package application

import (
	"encoding/json"
	"testing"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	seekerpb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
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

func TestApplicantSnapshotJSONWithoutOriginal(t *testing.T) {
	capturedAt := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	app := &pb.Applicant{
		ApplicationId: 7,
		Resume:        &pb.ApplicationResumeInfo{ResumeTitle: "Submitted CV"},
		ResumeSnapshot: &pb.ApplicationResumeSnapshot{
			CapturedAt:  timestamppb.New(capturedAt),
			Content:     &seekerpb.Resume_Content{Description: "Version at submission"},
			Preferences: &seekerpb.Resume_Preferences{TargetPosition: proto.String("Engineer")},
			Career:      &seekerpb.CareerDetails{Skills: []*seekerpb.Skill{{Name: "Go"}}},
		},
	}
	raw, err := json.Marshal(applicantResponse(app))
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		ResumeID *int64                     `json:"resume_id"`
		Snapshot map[string]json.RawMessage `json:"resume_snapshot"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.ResumeID != nil {
		t.Fatal("snapshot fabricated an original resume ID")
	}
	for name, want := range map[string]string{
		"title": `"Submitted CV"`, "captured_at": `"2026-11-01T12:00:00Z"`, "description": `"Version at submission"`,
		"target_position": `"Engineer"`, "skills": `[{"name":"Go"}]`, "projects": `[]`,
	} {
		if got := string(data.Snapshot[name]); got != want {
			t.Errorf("resume_snapshot.%s = %s, want %s", name, got, want)
		}
	}
}
