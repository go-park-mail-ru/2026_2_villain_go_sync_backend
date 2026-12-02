package company

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/usecase/company"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

type companyDependencies struct {
	get      func(int) (models.EmployerProfile, error)
	upsert   func(models.EmployerProfile) (models.EmployerProfile, error)
	set      func(int, *string, *string) error
	upload   func(string, io.ReadSeeker, string) error
	download func(string) (io.ReadCloser, string, error)
	remove   func(context.Context, string) error
}

func (d *companyDependencies) GetEmployerByID(_ context.Context, id int) (models.EmployerProfile, error) {
	return d.get(id)
}
func (d *companyDependencies) UpsertEmployer(_ context.Context, p models.EmployerProfile) (models.EmployerProfile, error) {
	return d.upsert(p)
}
func (d *companyDependencies) UpdateEmployerLogoKey(_ context.Context, id int, old, next *string) error {
	return d.set(id, old, next)
}
func (d *companyDependencies) Upload(_ context.Context, key string, body io.ReadSeeker, ct string) error {
	return d.upload(key, body, ct)
}
func (d *companyDependencies) Download(_ context.Context, key string) (io.ReadCloser, string, error) {
	return d.download(key)
}
func (d *companyDependencies) Delete(ctx context.Context, key string) error {
	return d.remove(ctx, key)
}

func TestCompanyRPCIntegration(t *testing.T) {
	d := &companyDependencies{}
	h := NewHandler(usecase.NewCompanyUsecase(d, d))
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer(grpc.MaxRecvMsgSize(profileimage.MaxRPCMessageSize))
	pb.RegisterCompanyServiceServer(server, h)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///company-integration",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := pb.NewCompanyServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	employer := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "42", rpcidentity.RoleKey, "employer")
	seeker := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "42", rpcidentity.RoleKey, "seeker")
	duplicate := metadata.AppendToOutgoingContext(employer, rpcidentity.UserIDKey, "99")
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, profileimage.MaxSize-8)...)
	empty := &emptypb.Empty{}
	update := &pb.UpdateCompanyProfileRequest{
		CompanyName: "Example", Technologies: []*pb.Technology{{Name: " Go "}},
		Culture: []*pb.CultureItem{{}},
	}
	checkCode := func(err error, want codes.Code) {
		t.Helper()
		if status.Code(err) != want {
			t.Fatalf("error = %v, want %v", err, want)
		}
	}
	for _, tc := range []struct {
		ctx  context.Context
		code codes.Code
	}{{ctx, codes.Unauthenticated}, {duplicate, codes.Unauthenticated}, {seeker, codes.PermissionDenied}} {
		_, err := client.UpdateCompanyProfile(tc.ctx, update)
		checkCode(err, tc.code)
		_, err = client.UploadCompanyLogo(tc.ctx, &pb.UploadCompanyLogoRequest{})
		checkCode(err, tc.code)
		_, err = client.DeleteCompanyLogo(tc.ctx, empty)
		checkCode(err, tc.code)
	}
	_, err = client.UpdateCompanyProfile(employer, &pb.UpdateCompanyProfileRequest{})
	checkCode(err, codes.InvalidArgument)
	_, err = client.UpdateCompanyProfile(employer, &pb.UpdateCompanyProfileRequest{
		CompanyName: "Example", Technologies: []*pb.Technology{{Name: "Go"}, {Name: "go"}},
	})
	checkCode(err, codes.InvalidArgument)
	for _, data := range [][]byte{nil, []byte("not an image")} {
		_, err := client.UploadCompanyLogo(employer, &pb.UploadCompanyLogoRequest{Content: data})
		checkCode(err, codes.InvalidArgument)
	}
	_, err = client.UploadCompanyLogo(employer, &pb.UploadCompanyLogoRequest{Content: append(bytes.Clone(png), 0)})
	checkCode(err, codes.ResourceExhausted)

	var stored models.EmployerProfile
	var dbErr, s3Err error
	objects := map[string][]byte{}
	d.upsert = func(p models.EmployerProfile) (models.EmployerProfile, error) {
		if dbErr != nil {
			return models.EmployerProfile{}, dbErr
		}
		stored = p
		return p, nil
	}
	d.get = func(id int) (models.EmployerProfile, error) {
		if id != stored.Profile.UserID {
			return models.EmployerProfile{}, apperrors.ErrNotFound
		}
		return stored, nil
	}
	d.set = func(id int, old, next *string) error {
		if dbErr != nil {
			return dbErr
		}
		if id != 42 || old != stored.Company.LogoKey {
			return apperrors.ErrConflict
		}
		stored.Company.LogoKey = next
		return nil
	}
	d.upload = func(key string, body io.ReadSeeker, ct string) error {
		if s3Err != nil {
			return s3Err
		}
		if !strings.HasPrefix(key, "logos/42/") || ct != "image/png" {
			t.Errorf("unexpected storage upload: %q %q", key, ct)
		}
		data, err := io.ReadAll(body)
		objects[key] = data
		return err
	}
	d.download = func(key string) (io.ReadCloser, string, error) {
		if s3Err != nil {
			return nil, "", s3Err
		}
		return io.NopCloser(bytes.NewReader(objects[key])), "image/png", nil
	}
	d.remove = func(_ context.Context, key string) error {
		delete(objects, key)
		return nil
	}

	dbErr = errors.New("database offline")
	_, err = client.UpdateCompanyProfile(employer, update)
	checkCode(err, codes.Internal)
	dbErr = nil
	updated, err := client.UpdateCompanyProfile(employer, update)
	checkCode(err, codes.OK)
	if p := updated.GetProfile(); p.GetProfile().GetUserId() != 42 || p.GetDetails().GetTechnologies()[0].GetName() != "Go" {
		t.Fatalf("incorrect profile: %v", p)
	}
	profileReq := &pb.GetCompanyProfileRequest{EmployerId: 42}
	logoReq := &pb.GetCompanyLogoRequest{EmployerId: 42}
	_, err = client.GetCompanyProfile(ctx, &pb.GetCompanyProfileRequest{EmployerId: 99})
	checkCode(err, codes.NotFound)
	_, err = client.GetCompanyLogo(ctx, logoReq)
	checkCode(err, codes.NotFound)
	upload := &pb.UploadCompanyLogoRequest{Content: png, ContentType: "text/plain"}
	s3Err = errors.New("storage offline")
	_, err = client.UploadCompanyLogo(employer, upload)
	checkCode(err, codes.Internal)
	if stored.Company.LogoKey != nil || len(objects) != 0 {
		t.Fatal("failed S3 upload changed state")
	}
	s3Err = nil
	_, err = client.UploadCompanyLogo(employer, upload)
	checkCode(err, codes.OK)
	first := stored.Company.LogoKey
	dbErr = errors.New("cannot update logo")
	_, err = client.UploadCompanyLogo(employer, upload)
	checkCode(err, codes.Internal)
	_, err = client.DeleteCompanyLogo(employer, empty)
	checkCode(err, codes.Internal)
	if stored.Company.LogoKey != first || len(objects) != 1 {
		t.Fatal("failed DB operation changed the active logo or leaked the new object")
	}
	dbErr = apperrors.ErrConflict
	_, err = client.UploadCompanyLogo(employer, upload)
	checkCode(err, codes.Aborted)
	if stored.Company.LogoKey != first || len(objects) != 1 {
		t.Fatal("conflicting replacement leaked its object or changed the active logo")
	}
	dbErr = nil
	_, err = client.UploadCompanyLogo(employer, upload)
	checkCode(err, codes.OK)
	if stored.Company.LogoKey == first || len(objects) != 1 || objects[*first] != nil {
		t.Fatal("replacing the logo did not delete the previous object")
	}
	got, err := client.GetCompanyProfile(ctx, profileReq)
	checkCode(err, codes.OK)
	if got.GetProfile().GetCompany().GetLogoUrl() != "/api/employers/42/logo" {
		t.Fatalf("unexpected public logo URL: %v", got)
	}
	s3Err = errors.New("cannot download")
	_, err = client.GetCompanyLogo(ctx, logoReq)
	checkCode(err, codes.Internal)
	s3Err = nil
	logo, err := client.GetCompanyLogo(ctx, logoReq, grpc.MaxCallRecvMsgSize(profileimage.MaxRPCMessageSize))
	checkCode(err, codes.OK)
	if !bytes.Equal(logo.GetContent(), png) || logo.GetContentType() != "image/png" {
		t.Fatal("downloaded logo differs")
	}
	_, err = client.DeleteCompanyLogo(employer, empty)
	checkCode(err, codes.OK)
	_, err = client.DeleteCompanyLogo(employer, empty)
	checkCode(err, codes.NotFound)
	if stored.Company.LogoKey != nil || len(objects) != 0 {
		t.Fatal("deleting the logo left a reference or an object")
	}
}

func TestCompanyUsecaseRejectsOtherProfile(t *testing.T) {
	u := usecase.NewCompanyUsecase(nil, nil)
	_, err := u.UpdateEmployer(t.Context(), 42, models.RoleEmployer, models.EmployerProfile{Profile: models.Profile{UserID: 99}})
	if !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("error = %v, want forbidden", err)
	}
}
