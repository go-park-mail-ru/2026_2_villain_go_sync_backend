package grpcdelivery

import (
	"testing"

	applicationv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/protobuf/proto"
)

func TestSeekerApplicationResumeIDPresence(t *testing.T) {
	id := int64(42)
	tests := []struct {
		name string
		id   *int64
	}{
		{name: "absent"},
		{name: "present", id: &id},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var application models.SeekerApplication
			application.Resume.ResumeID = tt.id
			wire, err := proto.Marshal(toProtoSeekerApplication(application))
			if err != nil {
				t.Fatal(err)
			}
			var decoded applicationv1.SeekerApplication
			if err := proto.Unmarshal(wire, &decoded); err != nil {
				t.Fatal(err)
			}
			got := decoded.GetResume().ResumeId
			if (got != nil) != (tt.id != nil) || (got != nil && *got != *tt.id) {
				t.Fatalf("unexpected ResumeId after round trip: %v", decoded.GetResume())
			}
		})
	}
}
