package resume

import (
	"context"
	"net"
	"testing"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
)

func TestResumeRPCsOverGRPC(t *testing.T) {
	repo := usecase.NewMockResumeRepository(gomock.NewController(t))
	server := grpc.NewServer()
	pb.RegisterResumeServiceServer(server, NewHandler(usecase.NewResumeUsecase(repo, nil)))
	listener := bufconn.Listen(1 << 20)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///resume", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := pb.NewResumeServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	seeker := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "10", rpcidentity.RoleKey, "seeker")
	other := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "11", rpcidentity.RoleKey, "seeker")
	employer := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "20", rpcidentity.RoleKey, "employer")
	check := func(err error, code codes.Code) {
		t.Helper()
		if status.Code(err) != code {
			t.Fatalf("error = %v, want %s", err, code)
		}
	}

	req := &pb.CreateResumeRequest{Resume: &pb.ResumeInput{Title: "CV", TargetPosition: " Go "}, SalaryFrom: proto.Float64(0)}
	_, err = client.CreateResume(employer, req)
	check(err, codes.PermissionDenied)
	_, err = client.CreateResume(seeker, &pb.CreateResumeRequest{Resume: req.Resume, SalaryFrom: proto.Float64(-1)})
	check(err, codes.InvalidArgument)
	repo.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, r models.Resume) (models.Resume, error) {
		if r.SeekerID != 10 || r.Preferences.TargetPosition == nil || *r.Preferences.TargetPosition != "Go" ||
			r.Preferences.SalaryFrom == nil || *r.Preferences.SalaryFrom != 0 {
			t.Errorf("wrong create input: %+v", r)
		}
		r.ID = 7
		return r, nil
	})
	created, err := client.CreateResume(seeker, req)
	check(err, codes.OK)
	if created.GetResume().GetId() != 7 || created.GetResume().GetPreferences().SalaryFrom == nil {
		t.Fatalf("wrong create response: %v", created)
	}

	saved := models.Resume{ID: 7, SeekerID: 10, Title: "CV"}
	get := &pb.GetResumeRequest{ResumeId: 7}
	repo.EXPECT().GetByID(gomock.Any(), 7, models.ResumeViewer{UserID: 10, Role: models.RoleSeeker}).Return(saved, nil)
	got, err := client.GetResume(seeker, get)
	check(err, codes.OK)
	if got.GetResume().GetId() != 7 {
		t.Fatalf("wrong resume: %v", got)
	}
	repo.EXPECT().GetByID(gomock.Any(), 7, models.ResumeViewer{UserID: 11, Role: models.RoleSeeker}).Return(models.Resume{}, apperrors.ErrForbidden)
	_, err = client.GetResume(other, get)
	check(err, codes.PermissionDenied)
	repo.EXPECT().GetByID(gomock.Any(), 7, models.ResumeViewer{UserID: 20, Role: models.RoleEmployer}).Return(saved, nil)
	_, err = client.GetResume(employer, get)
	check(err, codes.OK)

	_, err = client.GenerateResumePDF(seeker, &pb.GenerateResumePDFRequest{})
	check(err, codes.InvalidArgument)

	repo.EXPECT().GetOwnerID(gomock.Any(), 7).Return(10, nil).Times(2)
	update := &pb.UpdateResumeRequest{ResumeId: 7, Resume: &pb.ResumeInput{
		Title: "Updated", TargetPosition: "Go", City: proto.String(""),
		Career: &pb.CareerInput{Skills: &pb.Skills{}},
	}, SalaryChange: &pb.UpdateResumeRequest_ClearSalaryFrom{}}
	_, err = client.UpdateResume(other, update)
	check(err, codes.NotFound)
	repo.EXPECT().Update(gomock.Any(), gomock.Any(), 10).
		DoAndReturn(func(_ context.Context, in dto.UpdateInput, _ int) (models.Resume, error) {
			if in.Resume.ID != 7 || !in.ClearSalaryFrom || in.Resume.Preferences.SalaryFrom != nil ||
				in.Resume.Preferences.City == nil || *in.Resume.Preferences.City != "" ||
				in.Resume.Career.Skills == nil || len(in.Resume.Career.Skills) != 0 || in.Resume.Career.Projects != nil {
				t.Errorf("wrong update input: %+v", in)
			}
			return in.Resume, nil
		})
	changed, err := client.UpdateResume(seeker, update)
	check(err, codes.OK)
	if changed.GetResume().GetTitle() != "Updated" {
		t.Fatalf("wrong update response: %v", changed)
	}

	list := &pb.ListResumesRequest{SeekerId: 10}
	_, err = client.ListResumes(other, list)
	check(err, codes.PermissionDenied)
	repo.EXPECT().ListBySeekerID(gomock.Any(), 10, dto.ListFilters{}).Return([]models.Resume{saved}, nil)
	own, err := client.ListResumes(seeker, list)
	check(err, codes.OK)
	if len(own.GetItems()) != 1 {
		t.Fatalf("wrong owner list: %v", own)
	}
	repo.EXPECT().ListApplicantResumes(gomock.Any(), 10, 20, dto.ListFilters{}).Return([]models.Resume{saved}, nil)
	_, err = client.ListResumes(employer, list)
	check(err, codes.OK)

	del := &pb.DeleteResumeRequest{ResumeId: 7}
	_, err = client.DeleteResume(employer, del)
	check(err, codes.PermissionDenied)
	repo.EXPECT().Delete(gomock.Any(), 7, 10).Return(nil)
	_, err = client.DeleteResume(seeker, del)
	check(err, codes.OK)
	repo.EXPECT().Delete(gomock.Any(), 7, 10).Return(apperrors.ErrNoContent)
	_, err = client.DeleteResume(seeker, del)
	check(err, codes.OK)
}
