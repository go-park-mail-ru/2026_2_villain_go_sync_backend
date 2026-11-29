package profile

import (
	"bytes"
	"context"
	"io"
	"strconv"
	"strings"

	seekerv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/profile"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/structured"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/delivery/rpcutil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/seekerrpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type ProfileUsecase interface {
	UpdateSeeker(context.Context, int, models.Role, models.SeekerProfile) (models.SeekerProfile, error)
	UploadSeekerAvatar(context.Context, int, models.Role, io.ReadSeeker, string) error
	DeleteSeekerAvatar(context.Context, int, models.Role) error
	GetSeekerByID(ctx context.Context, seekerID int) (models.SeekerProfile, error)
	GetSeekerAvatar(ctx context.Context, userID int) (io.ReadCloser, string, error)
	ListSeekers(ctx context.Context, query string, afterID int64, limit int) ([]models.SeekerSearchItem, int64, error)
}

type Handler struct {
	seekerv1.UnimplementedSeekerServiceServer
	usecase ProfileUsecase
}

var _ seekerv1.SeekerServiceServer = (*Handler)(nil)

func NewHandler(usecase ProfileUsecase) *Handler {
	return &Handler{usecase: usecase}
}

func (h *Handler) GetSeekerProfile(ctx context.Context, req *seekerv1.GetSeekerProfileRequest) (*seekerv1.GetSeekerProfileResponse, error) {
	id, err := rpcutil.ID(req.GetSeekerId(), "invalid seeker id")
	if err != nil {
		return nil, err
	}
	profile, err := h.usecase.GetSeekerByID(ctx, id)
	if err != nil {
		return nil, rpcutil.Error(err, "seeker profile not found")
	}
	return &seekerv1.GetSeekerProfileResponse{Profile: toProtoSeekerProfile(profile)}, nil
}

func (h *Handler) GetSeekerAvatar(ctx context.Context, req *seekerv1.GetSeekerAvatarRequest) (*seekerv1.GetSeekerAvatarResponse, error) {
	id, err := rpcutil.ID(req.GetSeekerId(), "invalid seeker id")
	if err != nil {
		return nil, err
	}
	body, contentType, err := h.usecase.GetSeekerAvatar(ctx, id)
	if err != nil {
		return nil, rpcutil.Error(err, "seeker avatar not found")
	}

	content, readErr := io.ReadAll(io.LimitReader(body, profileimage.MaxSize+1))
	closeErr := body.Close()
	if readErr != nil {
		return nil, rpcutil.Error(readErr, "seeker avatar not found")
	}
	if len(content) > profileimage.MaxSize {
		return nil, status.Error(codes.ResourceExhausted, "seeker avatar exceeds 10 MiB")
	}
	if closeErr != nil {
		return nil, rpcutil.Error(closeErr, "seeker avatar not found")
	}

	return &seekerv1.GetSeekerAvatarResponse{Content: content, ContentType: contentType}, nil
}

func (h *Handler) UpdateSeekerProfile(ctx context.Context, req *seekerv1.UpdateSeekerProfileRequest) (*seekerv1.UpdateSeekerProfileResponse, error) {
	id, role, err := seekerIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if err := dto.ValidateSeekerName(req.GetFirstName(), req.GetLastName()); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	career, err := seekerrpc.CareerInputFromProto(req.GetCareer())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := structured.ValidateCareerDetails(career, true); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	profile, err := h.usecase.UpdateSeeker(ctx, id, role, models.SeekerProfile{
		Profile:      models.Profile{Description: req.Description},
		PersonalInfo: models.SeekerPersonalInfo{FirstName: req.FirstName, LastName: req.LastName, City: req.City},
		Contacts:     models.SeekerContacts{Phone: req.Phone, Messenger: req.Messenger, ContactEmail: req.ContactEmail},
		Preferences:  models.SeekerPreferences{PreferredPosition: req.PreferredPosition, PreferredCities: req.PreferredCities, WorkFormat: (*models.WorkFormat)(req.WorkFormat)},
		Career:       career,
	})
	if err != nil {
		return nil, rpcutil.Error(err, "seeker profile not found")
	}
	return &seekerv1.UpdateSeekerProfileResponse{Profile: toProtoSeekerProfile(profile)}, nil
}

func (h *Handler) UploadSeekerAvatar(ctx context.Context, req *seekerv1.UploadSeekerAvatarRequest) (*emptypb.Empty, error) {
	id, role, err := seekerIdentity(ctx)
	if err != nil {
		return nil, err
	}
	content := req.GetContent()
	if len(content) > profileimage.MaxSize {
		return nil, status.Error(codes.ResourceExhausted, "seeker avatar exceeds 10 MiB")
	}
	body := bytes.NewReader(content)
	contentType, err := profileimage.DetectContentType(body)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := h.usecase.UploadSeekerAvatar(ctx, id, role, body, contentType); err != nil {
		return nil, rpcutil.Error(err, "seeker profile not found")
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) DeleteSeekerAvatar(ctx context.Context, _ *emptypb.Empty) (*emptypb.Empty, error) {
	id, role, err := seekerIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.usecase.DeleteSeekerAvatar(ctx, id, role); err != nil {
		return nil, rpcutil.Error(err, "seeker avatar not found")
	}
	return &emptypb.Empty{}, nil
}

func seekerIdentity(ctx context.Context) (int, models.Role, error) {
	id, role, err := rpcutil.Identity(ctx)
	if err != nil {
		return 0, "", err
	}
	if !role.IsSeeker() {
		return 0, "", status.Error(codes.PermissionDenied, "forbidden")
	}
	return id, role, nil
}

func (h *Handler) ListSeekers(ctx context.Context, req *seekerv1.ListSeekersRequest) (*seekerv1.ListSeekersResponse, error) {
	if req == nil {
		req = &seekerv1.ListSeekersRequest{}
	}
	_, role, err := rpcutil.Identity(ctx)
	if err != nil {
		return nil, err
	}
	if !role.IsEmployer() {
		return nil, status.Error(codes.PermissionDenied, "forbidden")
	}

	limit := int(req.GetLimit())
	if limit == 0 {
		limit = 12
	}
	if limit < 1 || limit > 100 {
		return nil, status.Error(codes.InvalidArgument, "limit must be between 1 and 100")
	}

	var afterID int64
	if cursor := req.GetCursor(); cursor != "" {
		id, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || id <= 0 {
			return nil, status.Error(codes.InvalidArgument, "invalid cursor")
		}
		afterID = id
	}

	query := strings.TrimSpace(req.GetQuery())

	// запрашиваем на одну запись больше, чтобы определить,
	// существует ли следующая страница
	items, total, err := h.usecase.ListSeekers(ctx, query, afterID, limit+1)
	if err != nil {
		return nil, rpcutil.Error(err, "failed to list seekers")
	}

	var nextCursor *string
	if len(items) > limit {
		items = items[:limit]
		cursor := strconv.FormatInt(items[len(items)-1].UserID, 10)
		nextCursor = &cursor
	}

	result := make([]*seekerv1.SeekerSearchItem, 0, len(items))

	for _, item := range items {
		var avatarURL *string

		if item.AvatarKey != nil && *item.AvatarKey != "" {
			url := "/api/seekers/" +
				strconv.FormatInt(item.UserID, 10) + "/avatar"
			avatarURL = &url
		}

		result = append(result, &seekerv1.SeekerSearchItem{
			UserId:            item.UserID,
			FirstName:         item.FirstName,
			LastName:          item.LastName,
			PreferredPosition: item.PreferredPosition,
			AvatarUrl:         avatarURL,
		})
	}

	return &seekerv1.ListSeekersResponse{
		Items:      result,
		Total:      total,
		NextCursor: nextCursor,
	}, nil
}
