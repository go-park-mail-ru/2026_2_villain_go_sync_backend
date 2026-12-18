package vacancy

import (
	"context"
	"net"
	"testing"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/vacancy"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/usecase/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/usecase/runtimeconfig"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestVacancyRPCOverGRPC(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := usecase.NewMockVacancyRepository(ctrl)
	users := usecase.NewMockUserRepository(ctrl)
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	pb.RegisterVacancyServiceServer(server, NewHandler(usecase.NewVacancyUsecase(repo, users, runtimeconfig.New(nil))))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///vacancy", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := pb.NewVacancyServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	employer := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "12", rpcidentity.RoleKey, "employer")
	seeker := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "12", rpcidentity.RoleKey, "seeker")
	duplicate := metadata.AppendToOutgoingContext(employer, rpcidentity.UserIDKey, "99")
	noRole := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "12")
	badID := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "0", rpcidentity.RoleKey, "employer")
	badRole := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "12", rpcidentity.RoleKey, "admin")

	checkCode := func(err error, want codes.Code) {
		t.Helper()
		if status.Code(err) != want {
			t.Fatalf("error = %v, want %s", err, want)
		}
	}
	create := &pb.CreateVacancyRequest{
		Title: "Go developer", Description: "Backend", Responsibilities: "Build services",
		Requirements: "Go", Currency: "RUB", SalaryFrom: proto.Float64(0),
		City: proto.String("Moscow"), CategoryIds: []int64{3},
	}
	for _, invalid := range []context.Context{ctx, duplicate, noRole, badID, badRole} {
		_, err := client.CreateVacancy(invalid, create)
		checkCode(err, codes.Unauthenticated)
	}
	_, err = client.CreateVacancy(seeker, create)
	checkCode(err, codes.PermissionDenied)
	_, err = client.UpdateVacancy(ctx, &pb.UpdateVacancyRequest{VacancyId: 7})
	checkCode(err, codes.Unauthenticated)
	_, err = client.DeleteVacancy(seeker, &pb.DeleteVacancyRequest{VacancyId: 7})
	checkCode(err, codes.PermissionDenied)
	_, err = client.ListEmployerVacancies(ctx, &pb.ListEmployerVacanciesRequest{})
	checkCode(err, codes.Unauthenticated)
	_, err = client.ListEmployerVacancies(employer, &pb.ListEmployerVacanciesRequest{Limit: proto.Int32(101)})
	checkCode(err, codes.InvalidArgument)
	_, err = client.UpdateVacancy(employer, &pb.UpdateVacancyRequest{VacancyId: 7, SalaryFrom: &pb.SalaryUpdate{}})
	checkCode(err, codes.InvalidArgument)
	_, err = client.UpdateVacancy(employer, &pb.UpdateVacancyRequest{})
	checkCode(err, codes.InvalidArgument)

	users.EXPECT().GetRoleByID(gomock.Any(), int64(12)).Return(models.RoleEmployer, nil).AnyTimes()
	users.EXPECT().HasEmployerProfile(gomock.Any(), int64(12)).Return(true, nil).AnyTimes()
	_, err = client.CreateVacancy(employer, &pb.CreateVacancyRequest{})
	checkCode(err, codes.InvalidArgument)

	stamp := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	saved := models.Vacancy{
		ID: 7, Version: 2, Title: create.Title, CreatedAt: stamp, Categories: []string{"IT"},
		Company:      models.VacancyCompany{EmployerID: 12},
		Content:      models.VacancyContent{Description: create.Description, Responsibilities: create.Responsibilities},
		Requirements: models.VacancyRequirements{Description: create.Requirements},
		Salary:       models.VacancySalary{Currency: models.CurrencyRUB, SalaryFrom: proto.Float64(0)},
		Location:     models.VacancyLocation{City: create.City},
	}
	repo.EXPECT().Create(gomock.Any(), gomock.Any(), []int64{3}).
		DoAndReturn(func(_ context.Context, v models.Vacancy, _ []int64) (models.Vacancy, error) {
			if v.Company.EmployerID != 12 || v.Title != create.Title || v.Salary.SalaryFrom == nil || *v.Salary.SalaryFrom != 0 ||
				v.Location.City == nil || *v.Location.City != "Moscow" || v.Content.Responsibilities != create.Responsibilities {
				t.Errorf("wrong mapped vacancy: %+v", v)
			}
			return saved, nil
		})
	created, err := client.CreateVacancy(employer, create)
	if err != nil || created.GetVacancy().GetId() != 7 || created.GetVacancy().GetSalary().SalaryFrom == nil {
		t.Fatalf("CreateVacancy: %v, %v", created, err)
	}

	repo.EXPECT().GetByID(gomock.Any(), int64(7), (*int64)(nil)).Return(saved, nil).Times(3)
	repo.EXPECT().Update(gomock.Any(), gomock.Any(), (*[]int64)(nil)).
		DoAndReturn(func(_ context.Context, v models.Vacancy, _ *[]int64) (models.Vacancy, error) {
			if v.Salary.SalaryFrom == nil || v.Location.City == nil || *v.Location.City != "Moscow" {
				t.Errorf("omitted fields lost: %+v", v)
			}
			return v, nil
		})
	_, err = client.UpdateVacancy(employer, &pb.UpdateVacancyRequest{VacancyId: 7, Title: proto.String("New title")})
	checkCode(err, codes.OK)

	repo.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, v models.Vacancy, categories *[]int64) (models.Vacancy, error) {
			if categories == nil || len(*categories) != 0 || v.Salary.SalaryFrom != nil || v.Location.City == nil || *v.Location.City != "" ||
				v.Salary.SalaryTo == nil || *v.Salary.SalaryTo != 500 {
				t.Errorf("wrong PATCH mapping: vacancy=%+v categories=%v", v, categories)
			}
			v.Location.City = nil
			v.Categories = nil
			return v, nil
		})
	updated, err := client.UpdateVacancy(employer, &pb.UpdateVacancyRequest{
		VacancyId: 7, CategoryIds: &pb.CategoryIDs{}, City: proto.String(""),
		SalaryFrom: &pb.SalaryUpdate{Change: &pb.SalaryUpdate_Clear{Clear: structpb.NullValue_NULL_VALUE}},
		SalaryTo:   &pb.SalaryUpdate{Change: &pb.SalaryUpdate_Value{Value: 500}},
	})
	if err != nil || updated.GetVacancy().GetLocation().City != nil || len(updated.GetVacancy().GetCategories()) != 0 {
		t.Fatalf("UpdateVacancy: %v, %v", updated, err)
	}

	repo.EXPECT().Update(gomock.Any(), gomock.Any(), (*[]int64)(nil)).Return(models.Vacancy{}, apperrors.ErrConflict)
	_, err = client.UpdateVacancy(employer, &pb.UpdateVacancyRequest{VacancyId: 7})
	checkCode(err, codes.FailedPrecondition)
	notOwned := saved
	notOwned.Company.EmployerID = 99
	repo.EXPECT().GetByID(gomock.Any(), int64(8), (*int64)(nil)).Return(notOwned, nil)
	_, err = client.UpdateVacancy(employer, &pb.UpdateVacancyRequest{VacancyId: 8})
	checkCode(err, codes.PermissionDenied)

	next := saved
	next.ID = 8
	filters := dto.EmployerFilters{Query: "Go", Applications: []string{"new"}, Deadline: []string{"soon"}}
	request := &pb.ListEmployerVacanciesRequest{
		Limit: proto.Int32(1), Query: filters.Query, Applications: filters.Applications, Deadline: filters.Deadline, Sort: "newest",
	}
	repo.EXPECT().ListByEmployer(gomock.Any(), int64(12), pagination.Params{Limit: 2, Sort: "newest"}, filters).
		Return([]models.Vacancy{next, saved}, int64(2), nil)
	page, err := client.ListEmployerVacancies(employer, request)
	if err != nil || len(page.GetItems()) != 1 || page.GetItems()[0].GetId() != 8 || page.GetPagination().GetNextCursor() == "" {
		t.Fatalf("first page: %v, %v", page, err)
	}
	request.Cursor = page.GetPagination().NextCursor
	request.Sort = "oldest"
	_, err = client.ListEmployerVacancies(employer, request)
	checkCode(err, codes.InvalidArgument)

	request.Sort = "newest"
	repo.EXPECT().ListByEmployer(gomock.Any(), int64(12), pagination.Params{
		Limit: 2, Sort: "newest", Cursor: &pagination.Cursor{ID: 8, CreatedAt: stamp, Sort: "newest"},
	}, filters).Return([]models.Vacancy{saved}, int64(2), nil)
	page, err = client.ListEmployerVacancies(employer, request)
	if err != nil || len(page.GetItems()) != 1 || page.GetItems()[0].GetId() != 7 ||
		page.GetPagination().NextCursor != nil || page.GetPagination().GetTotal() != 2 {
		t.Fatalf("second page: %v, %v", page, err)
	}

	repo.EXPECT().Delete(gomock.Any(), int64(7), int64(12)).Return(nil)
	_, err = client.DeleteVacancy(employer, &pb.DeleteVacancyRequest{VacancyId: 7})
	checkCode(err, codes.OK)
	repo.EXPECT().Delete(gomock.Any(), int64(8), int64(12)).Return(apperrors.ErrNotFound)
	_, err = client.DeleteVacancy(employer, &pb.DeleteVacancyRequest{VacancyId: 8})
	checkCode(err, codes.NotFound)
}
