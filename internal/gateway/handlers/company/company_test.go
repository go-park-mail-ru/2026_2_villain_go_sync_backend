package company

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

type fakeCompanyClient struct {
	get    func(*pb.GetCompanyProfileRequest) (*pb.GetCompanyProfileResponse, error)
	update func(context.Context, *pb.UpdateCompanyProfileRequest) (*pb.UpdateCompanyProfileResponse, error)
	logo   func(*pb.GetCompanyLogoRequest) (*pb.GetCompanyLogoResponse, error)
	upload func(context.Context, *pb.UploadCompanyLogoRequest) error
	delete func(context.Context) error
}

func (f *fakeCompanyClient) GetCompanyProfile(_ context.Context, req *pb.GetCompanyProfileRequest, _ ...grpc.CallOption) (*pb.GetCompanyProfileResponse, error) {
	return f.get(req)
}
func (f *fakeCompanyClient) UpdateCompanyProfile(ctx context.Context, req *pb.UpdateCompanyProfileRequest, _ ...grpc.CallOption) (*pb.UpdateCompanyProfileResponse, error) {
	return f.update(ctx, req)
}
func (f *fakeCompanyClient) GetCompanyLogo(_ context.Context, req *pb.GetCompanyLogoRequest, _ ...grpc.CallOption) (*pb.GetCompanyLogoResponse, error) {
	return f.logo(req)
}
func (f *fakeCompanyClient) UploadCompanyLogo(ctx context.Context, req *pb.UploadCompanyLogoRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, f.upload(ctx, req)
}
func (f *fakeCompanyClient) DeleteCompanyLogo(ctx context.Context, _ *emptypb.Empty, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, f.delete(ctx)
}

func checkIdentity(t *testing.T, ctx context.Context, role models.Role) {
	t.Helper()
	md, _ := metadata.FromOutgoingContext(ctx)
	if !slices.Equal(md.Get(rpcidentity.UserIDKey), []string{"11"}) || !slices.Equal(md.Get(rpcidentity.RoleKey), []string{string(role)}) {
		t.Errorf("unexpected outbound metadata: %v", md)
	}
}

func withIdentity(r *http.Request, role models.Role) *http.Request {
	if role == "" {
		return r
	}
	return r.WithContext(security.WithRole(security.WithUserID(r.Context(), 11), role))
}

func TestCompanyProfileHTTP(t *testing.T) {
	p := &pb.CompanyProfile{
		Profile: &pb.CompanyProfile_Profile{UserId: 11, Description: "Desc"},
		Company: &pb.CompanyProfile_Company{CompanyName: "Example", LogoUrl: proto.String("/api/employers/11/logo")},
	}
	for _, tc := range []struct {
		id   string
		grpc codes.Code
		http int
	}{{"11", codes.OK, 200}, {"11", codes.NotFound, 404}, {"abc", codes.OK, 400}} {
		client := &fakeCompanyClient{get: func(req *pb.GetCompanyProfileRequest) (*pb.GetCompanyProfileResponse, error) {
			if req.GetEmployerId() != 11 {
				t.Errorf("unexpected request: %v", req)
			}
			return &pb.GetCompanyProfileResponse{Profile: p}, status.Error(tc.grpc, "not found")
		}}
		req := httptest.NewRequest(http.MethodGet, "/api/employers/"+tc.id, nil)
		req.SetPathValue("id", tc.id)
		rec := httptest.NewRecorder()
		NewHandler(client).GetPublicEmployer(rec, req)
		if rec.Code != tc.http {
			t.Fatalf("GET profile status = %d, want %d", rec.Code, tc.http)
		}
		if tc.http == http.StatusOK {
			for _, field := range []string{`"user_id":11`, `"company_name":"Example"`, `"logo_url":"/api/employers/11/logo"`, `"website":""`, `"technologies":[]`, `"industry":null`} {
				if !strings.Contains(rec.Body.String(), field) {
					t.Errorf("GET profile missing %s: %s", field, rec.Body)
				}
			}
		}
	}

	for _, tc := range []struct {
		name, body string
		role       models.Role
		want       int
	}{
		{"success", `{"company_name":"Example","technology":"ignored","technologies":[{"name":" Go "}],"office_address":""}`, models.RoleEmployer, 200},
		{"unauthorized", `{"company_name":"Example"}`, "", 401},
		{"forbidden", `{"company_name":"Example"}`, models.RoleSeeker, 403},
		{"bad JSON", "{", models.RoleEmployer, 400},
		{"missing company name", `{}`, models.RoleEmployer, 422},
		{"invalid details", `{"company_name":"Example","technologies":[{"name":""}]}`, models.RoleEmployer, 422},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeCompanyClient{}
			if tc.want == 200 || tc.want == 403 {
				client.update = func(ctx context.Context, req *pb.UpdateCompanyProfileRequest) (*pb.UpdateCompanyProfileResponse, error) {
					checkIdentity(t, ctx, tc.role)
					if tc.want == 403 {
						return nil, status.Error(codes.PermissionDenied, "forbidden")
					}
					if req.GetCompanyName() != "Example" || req.GetTechnologies()[0].GetName() != "Go" || req.OfficeAddress == nil || *req.OfficeAddress != "" {
						t.Errorf("wrong gRPC request: %v", req)
					}
					return &pb.UpdateCompanyProfileResponse{Profile: p}, nil
				}
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPut, "/api/profile/employer", strings.NewReader(tc.body))
			NewHandler(client).UpdateEmployer(rec, withIdentity(req, tc.role))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

func TestCompanyLogoHTTP(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n")
	for _, tc := range []struct {
		id   string
		grpc codes.Code
		want int
	}{{"11", codes.OK, 200}, {"11", codes.NotFound, 404}, {"abc", codes.OK, 400}} {
		client := &fakeCompanyClient{logo: func(req *pb.GetCompanyLogoRequest) (*pb.GetCompanyLogoResponse, error) {
			if req.GetEmployerId() != 11 {
				t.Errorf("wrong logo request: %v", req)
			}
			return &pb.GetCompanyLogoResponse{Content: png, ContentType: "image/png"}, status.Error(tc.grpc, "missing")
		}}
		req := httptest.NewRequest(http.MethodGet, "/api/employers/"+tc.id+"/logo", nil)
		req.SetPathValue("id", tc.id)
		rec := httptest.NewRecorder()
		NewHandler(client).GetEmployerLogo(rec, req)
		if rec.Code != tc.want || tc.want == 200 && (!bytes.Equal(rec.Body.Bytes(), png) || rec.Header().Get("Content-Type") != "image/png") {
			t.Errorf("GET logo status=%d, headers=%v, body=%q", rec.Code, rec.Header(), rec.Body.Bytes())
		}
	}

	for _, tc := range []struct {
		name, field string
		role        models.Role
		data        []byte
		want        int
	}{
		{"success", "logo", models.RoleEmployer, png, 204},
		{"unauthorized", "logo", "", png, 401},
		{"forbidden", "logo", models.RoleSeeker, png, 403},
		{"wrong field", "avatar", models.RoleEmployer, png, 400},
		{"empty", "logo", models.RoleEmployer, nil, 400},
		{"unsupported", "logo", models.RoleEmployer, []byte("not an image"), 415},
		{"too large", "logo", models.RoleEmployer, make([]byte, profileimage.MaxSize+1), 413},
	} {
		t.Run("upload "+tc.name, func(t *testing.T) {
			client := &fakeCompanyClient{}
			if tc.want == 204 || tc.want == 403 {
				client.upload = func(ctx context.Context, req *pb.UploadCompanyLogoRequest) error {
					checkIdentity(t, ctx, tc.role)
					if !bytes.Equal(req.GetContent(), png) || req.GetContentType() != "image/png" {
						t.Error("wrong logo payload")
					}
					if tc.want == 403 {
						return status.Error(codes.PermissionDenied, "forbidden")
					}
					return nil
				}
			}
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			file, err := writer.CreateFormFile(tc.field, "logo.png")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write(tc.data); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPut, "/api/me/logo", &body)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			rec := httptest.NewRecorder()
			NewHandler(client).UploadEmployerLogo(rec, withIdentity(req, tc.role))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body)
			}
		})
	}

	for _, tc := range []struct {
		role models.Role
		code codes.Code
		want int
	}{{models.RoleEmployer, codes.OK, 204}, {models.RoleSeeker, codes.PermissionDenied, 403}, {"", codes.OK, 401},
		{models.RoleEmployer, codes.NotFound, 404}, {models.RoleEmployer, codes.Aborted, 409}, {models.RoleEmployer, codes.Internal, 500}} {
		client := &fakeCompanyClient{delete: func(ctx context.Context) error {
			checkIdentity(t, ctx, tc.role)
			return status.Error(tc.code, "error")
		}}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodDelete, "/api/me/logo", nil)
		NewHandler(client).DeleteEmployerLogo(rec, withIdentity(req, tc.role))
		if rec.Code != tc.want {
			t.Errorf("DELETE logo status = %d, want %d: %s", rec.Code, tc.want, rec.Body)
		}
	}
}
