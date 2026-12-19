package resume

import (
	"context"
	"errors"
	"strings"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/structured"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/delivery/rpcutil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/seekerrpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
)

const notFound = "resume not found"

type Handler struct {
	pb.UnimplementedResumeServiceServer
	usecase *resume.ResumeUsecase
}

var _ pb.ResumeServiceServer = (*Handler)(nil)

func NewHandler(usecase *resume.ResumeUsecase) *Handler {
	return &Handler{usecase: usecase}
}

func (h *Handler) CreateResume(ctx context.Context, req *pb.CreateResumeRequest) (*pb.CreateResumeResponse, error) {
	userID, role, err := rpcutil.Identity(ctx)
	if err != nil {
		return nil, err
	}
	var salary *float64
	if req != nil {
		salary = req.SalaryFrom
	}
	input, err := resumeInput(req.GetResume(), salary)
	if err != nil {
		return nil, err
	}
	result, err := h.usecase.Create(ctx, userID, role, input)
	if err != nil {
		return nil, rpcutil.Error(err, notFound)
	}
	return &pb.CreateResumeResponse{Resume: seekerrpc.ResumeToProto(result)}, nil
}

func (h *Handler) UpdateResume(ctx context.Context, req *pb.UpdateResumeRequest) (*pb.UpdateResumeResponse, error) {
	userID, role, err := rpcutil.Identity(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpcutil.ID(req.GetResumeId(), "invalid resume id")
	if err != nil {
		return nil, err
	}
	var salary *float64
	var clear bool
	switch change := req.GetSalaryChange().(type) {
	case *pb.UpdateResumeRequest_SalaryFrom:
		salary = &change.SalaryFrom
	case *pb.UpdateResumeRequest_ClearSalaryFrom:
		if change.ClearSalaryFrom != structpb.NullValue_NULL_VALUE {
			return nil, status.Error(codes.InvalidArgument, "invalid salary change")
		}
		clear = true
	}
	input, err := resumeInput(req.GetResume(), salary)
	if err != nil {
		return nil, err
	}
	input.ID = id
	result, err := h.usecase.Update(ctx, userID, role, dto.UpdateInput{Resume: input, ClearSalaryFrom: clear})
	if err != nil {
		return nil, rpcutil.Error(err, notFound)
	}
	return &pb.UpdateResumeResponse{Resume: seekerrpc.ResumeToProto(result)}, nil
}

func (h *Handler) DeleteResume(ctx context.Context, req *pb.DeleteResumeRequest) (*emptypb.Empty, error) {
	userID, role, err := rpcutil.Identity(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpcutil.ID(req.GetResumeId(), "invalid resume id")
	if err != nil {
		return nil, err
	}
	if err := h.usecase.Delete(ctx, userID, role, id); err != nil && !errors.Is(err, apperrors.ErrNoContent) {
		return nil, rpcutil.Error(err, notFound)
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) GetResume(ctx context.Context, req *pb.GetResumeRequest) (*pb.GetResumeResponse, error) {
	userID, role, err := rpcutil.Identity(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpcutil.ID(req.GetResumeId(), "invalid resume id")
	if err != nil {
		return nil, err
	}
	result, err := h.usecase.GetByID(ctx, id, userID, role)
	if err != nil {
		return nil, rpcutil.Error(err, notFound)
	}
	return &pb.GetResumeResponse{Resume: seekerrpc.ResumeToProto(result)}, nil
}

func (h *Handler) GenerateResumePDF(ctx context.Context, req *pb.GenerateResumePDFRequest) (*pb.GenerateResumePDFResponse, error) {
	userID, role, err := rpcutil.Identity(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpcutil.ID(req.GetResumeId(), "invalid resume id")
	if err != nil {
		return nil, err
	}
	data, err := h.usecase.GeneratePDF(ctx, id, userID, role)
	if err != nil {
		return nil, rpcutil.Error(err, notFound)
	}
	return &pb.GenerateResumePDFResponse{PdfData: data}, nil
}

func (h *Handler) ListResumes(ctx context.Context, req *pb.ListResumesRequest) (*pb.ListResumesResponse, error) {
	userID, role, err := rpcutil.Identity(ctx)
	if err != nil {
		return nil, err
	}
	seekerID, err := rpcutil.ID(req.GetSeekerId(), "invalid seeker id")
	if err != nil {
		return nil, err
	}
	filters := dto.ListFilters{Query: req.GetQuery(), Sort: req.GetSort()}
	switch req.GetUpdated() {
	case "", "all":
	case "week":
		filters.Days = 7
	case "month":
		filters.Days = 30
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid updated filter")
	}
	if !pagination.ValidSort(filters.Sort) {
		return nil, status.Error(codes.InvalidArgument, "invalid sort")
	}
	resumes, err := h.usecase.ListAccessible(ctx, seekerID, userID, role, filters)
	if err != nil {
		return nil, rpcutil.Error(err, "resumes not found")
	}
	result := &pb.ListResumesResponse{Items: make([]*pb.Resume, 0, len(resumes))}
	for _, resume := range resumes {
		result.Items = append(result.Items, seekerrpc.ResumeToProto(resume))
	}
	return result, nil
}

func resumeInput(input *pb.ResumeInput, salary *float64) (models.Resume, error) {
	if err := dto.ValidateRequired(input.GetTitle(), input.GetTargetPosition()); err != nil {
		return models.Resume{}, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := dto.ValidateSalary(salary); err != nil {
		return models.Resume{}, status.Error(codes.InvalidArgument, err.Error())
	}
	career, err := seekerrpc.CareerInputFromProto(input.GetCareer())
	if err != nil {
		return models.Resume{}, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := structured.ValidateCareerDetails(career, false); err != nil {
		return models.Resume{}, status.Error(codes.InvalidArgument, err.Error())
	}
	target := strings.TrimSpace(input.TargetPosition)
	return models.Resume{
		Title: input.Title, Content: seekerrpc.ResumeContentFromProto(input.Content), Career: career,
		Preferences: models.ResumePreferences{
			TargetPosition: &target, City: input.City, EmploymentType: (*models.EmploymentType)(input.EmploymentType),
			WorkFormat: (*models.WorkFormat)(input.WorkFormat), WorkSchedule: (*models.WorkSchedule)(input.WorkSchedule), SalaryFrom: salary,
		},
	}, nil
}
