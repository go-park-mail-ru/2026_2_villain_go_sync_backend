package profile

import (
	"bytes"
	"context"
	"io"
	"testing"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/profile"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestSeekerWriteRPCs(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := usecase.NewMockProfileRepository(ctrl)
	storage := usecase.NewMockImageStorage(ctrl)
	h := NewHandler(usecase.NewProfileUsecase(repo, storage))
	ctx := t.Context()
	seeker := metadata.NewIncomingContext(ctx, metadata.Pairs(rpcidentity.UserIDKey, "42", rpcidentity.RoleKey, "seeker"))
	employer := metadata.NewIncomingContext(ctx, metadata.Pairs(rpcidentity.UserIDKey, "42", rpcidentity.RoleKey, "employer"))
	duplicate := metadata.NewIncomingContext(ctx, metadata.Pairs(rpcidentity.UserIDKey, "42", rpcidentity.UserIDKey, "99", rpcidentity.RoleKey, "seeker"))
	check := func(err error, code codes.Code) {
		t.Helper()
		if status.Code(err) != code {
			t.Fatalf("error = %v, want %s", err, code)
		}
	}
	_, err := h.UpdateSeekerProfile(duplicate, nil)
	check(err, codes.Unauthenticated)
	_, err = h.UpdateSeekerProfile(seeker, nil)
	check(err, codes.InvalidArgument)
	_, err = h.UpdateSeekerProfile(employer, nil)
	check(err, codes.PermissionDenied)
	_, err = h.UploadSeekerAvatar(ctx, nil)
	check(err, codes.Unauthenticated)
	_, err = h.DeleteSeekerAvatar(employer, &emptypb.Empty{})
	check(err, codes.PermissionDenied)
	_, err = h.UploadSeekerAvatar(seeker, &pb.UploadSeekerAvatarRequest{Content: []byte("not an image")})
	check(err, codes.InvalidArgument)
	_, err = h.UploadSeekerAvatar(seeker, &pb.UploadSeekerAvatarRequest{Content: make([]byte, profileimage.MaxSize+1)})
	check(err, codes.ResourceExhausted)

	repo.EXPECT().UpsertSeeker(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, p models.SeekerProfile) (models.SeekerProfile, error) {
		if p.Profile.UserID != 42 || p.Career.Skills == nil || len(p.Career.Skills) != 0 || p.Career.Projects != nil ||
			p.PersonalInfo.City == nil || *p.PersonalInfo.City != "" {
			t.Errorf("wrong profile update: %+v", p)
		}
		return p, nil
	})
	updated, err := h.UpdateSeekerProfile(seeker, &pb.UpdateSeekerProfileRequest{
		FirstName: "Anna", LastName: "Example", City: proto.String(""), Career: &pb.CareerInput{Skills: &pb.Skills{}},
	})
	check(err, codes.OK)
	if updated.GetProfile().GetProfile().GetUserId() != 42 {
		t.Fatalf("wrong update response: %v", updated)
	}

	previous := "avatars/42/old"
	existing := models.SeekerProfile{PersonalInfo: models.SeekerPersonalInfo{AvatarKey: &previous}}
	repo.EXPECT().GetSeekerByID(gomock.Any(), 42).Return(existing, nil)
	png := []byte("\x89PNG\r\n\x1a\n")
	var uploaded string
	storage.EXPECT().Upload(gomock.Any(), gomock.Any(), gomock.Any(), "image/png").
		DoAndReturn(func(_ context.Context, key string, body io.ReadSeeker, _ string) error {
			uploaded = key
			data, err := io.ReadAll(body)
			if err != nil || !bytes.Equal(data, png) {
				t.Errorf("wrong image: %v, %v", data, err)
			}
			return nil
		})
	repo.EXPECT().UpdateSeekerAvatarKey(gomock.Any(), 42, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ int, key *string) error {
			if key == nil || *key != uploaded || *key == previous {
				t.Errorf("wrong image key: %v", key)
			}
			return nil
		})
	storage.EXPECT().Delete(gomock.Any(), previous).Return(nil)
	_, err = h.UploadSeekerAvatar(seeker, &pb.UploadSeekerAvatarRequest{Content: png, ContentType: "text/plain"})
	check(err, codes.OK)

	repo.EXPECT().GetSeekerByID(gomock.Any(), 42).
		Return(models.SeekerProfile{PersonalInfo: models.SeekerPersonalInfo{AvatarKey: &uploaded}}, nil)
	repo.EXPECT().UpdateSeekerAvatarKey(gomock.Any(), 42, (*string)(nil)).Return(nil)
	storage.EXPECT().Delete(gomock.Any(), uploaded).Return(nil)
	_, err = h.DeleteSeekerAvatar(seeker, &emptypb.Empty{})
	check(err, codes.OK)
}
