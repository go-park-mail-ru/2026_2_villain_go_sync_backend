package seeker

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type endpointClient struct {
	seekerClient
	get    func(*pb.GetSeekerProfileRequest) (*pb.GetSeekerProfileResponse, error)
	avatar func(*pb.GetSeekerAvatarRequest) (*pb.GetSeekerAvatarResponse, error)
	upload func(*pb.UploadSeekerAvatarRequest) (*emptypb.Empty, error)
	delete func() (*emptypb.Empty, error)
}

func (c endpointClient) GetSeekerProfile(_ context.Context, req *pb.GetSeekerProfileRequest, _ ...grpc.CallOption) (*pb.GetSeekerProfileResponse, error) {
	return c.get(req)
}

func (c endpointClient) GetSeekerAvatar(_ context.Context, req *pb.GetSeekerAvatarRequest, _ ...grpc.CallOption) (*pb.GetSeekerAvatarResponse, error) {
	return c.avatar(req)
}

func (c endpointClient) UploadSeekerAvatar(_ context.Context, req *pb.UploadSeekerAvatarRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	return c.upload(req)
}

func (c endpointClient) DeleteSeekerAvatar(_ context.Context, _ *emptypb.Empty, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	return c.delete()
}

func TestGetSeekerByID(t *testing.T) {
	h := NewHandler(endpointClient{get: func(req *pb.GetSeekerProfileRequest) (*pb.GetSeekerProfileResponse, error) {
		switch req.SeekerId {
		case 42:
			return &pb.GetSeekerProfileResponse{Profile: &pb.SeekerProfile{Profile: &pb.SeekerProfile_Profile{UserId: 42}}}, nil
		case 43:
			return &pb.GetSeekerProfileResponse{}, nil
		default:
			return nil, status.Error(codes.NotFound, "missing")
		}
	}})
	for _, tc := range []struct {
		id   string
		code int
	}{
		{"bad", 400}, {"0", 400}, {"42", 200}, {"43", 404}, {"44", 404},
	} {
		t.Run(tc.id, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/seekers/"+tc.id, nil)
			req.SetPathValue("id", tc.id)
			rec := httptest.NewRecorder()
			h.GetSeekerByID(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("got %v, want %v", rec.Code, tc.code)
			}
			if tc.code == http.StatusOK {
				if !strings.Contains(rec.Body.String(), `"user_id":42`) {
					t.Fatalf("unexpected response %q when checking for %q", rec.Body.String(), `"user_id":42`)
				}
			}
		})
	}
}

func TestSeekerAvatar(t *testing.T) {
	content := []byte("\x89PNG\r\n\x1a\n")
	h := NewHandler(endpointClient{
		avatar: func(req *pb.GetSeekerAvatarRequest) (*pb.GetSeekerAvatarResponse, error) {
			switch req.SeekerId {
			case 42:
				return &pb.GetSeekerAvatarResponse{Content: content}, nil
			case 43:
				return &pb.GetSeekerAvatarResponse{}, nil
			default:
				return nil, status.Error(codes.NotFound, "missing")
			}
		},
		upload: func(req *pb.UploadSeekerAvatarRequest) (*emptypb.Empty, error) {
			if !bytes.Equal(req.Content, content) {
				t.Fatalf("got %v, want %v", req.Content, content)
			}
			if req.ContentType != "image/png" {
				t.Fatalf("got %v, want %v", req.ContentType, "image/png")
			}
			return &emptypb.Empty{}, nil
		},
		delete: func() (*emptypb.Empty, error) { return &emptypb.Empty{}, nil },
	})
	for _, tc := range []struct {
		id   string
		code int
	}{{"x", 400}, {"42", 200}, {"43", 404}, {"44", 404}} {
		req := httptest.NewRequest(http.MethodGet, "/avatar", nil)
		req.SetPathValue("id", tc.id)
		rec := httptest.NewRecorder()
		h.GetSeekerAvatar(rec, req)
		if rec.Code != tc.code {
			t.Fatalf("got %v, want %v", rec.Code, tc.code)
		}
		if tc.code == 200 {
			if !bytes.Equal(rec.Body.Bytes(), content) {
				t.Fatalf("got %v, want %v", rec.Body.Bytes(), content)
			}
			if rec.Header().Get("Content-Type") != "image/png" {
				t.Fatalf("got %v, want %v", rec.Header().Get("Content-Type"), "image/png")
			}
		}
	}

	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		method  string
	}{
		{"upload", h.UploadSeekerAvatar, http.MethodPost},
		{"delete", h.DeleteSeekerAvatar, http.MethodDelete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler(rec, httptest.NewRequest(tc.method, "/avatar", nil))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("got %v, want %v", rec.Code, http.StatusUnauthorized)
			}

			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			file, err := writer.CreateFormFile("avatar", "avatar.png")
			if err != nil {
				t.Fatal(err)
			}
			_, err = file.Write(content)
			if err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(tc.method, "/avatar", &body)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			ctx := security.WithRole(security.WithUserID(req.Context(), 42), models.RoleSeeker)
			rec = httptest.NewRecorder()
			tc.handler(rec, req.WithContext(ctx))
			if rec.Code != http.StatusNoContent {
				t.Fatalf("got %v, want %v: %s", rec.Code, http.StatusNoContent, rec.Body.String())
			}
		})
	}
}

func TestUpdateSeekerRejectsInvalidRequests(t *testing.T) {
	h := NewHandler(nil)
	for _, tc := range []struct {
		body string
		code int
	}{
		{"{", 400}, {`{}`, 422}, {`{"first_name":"Anna","last_name":"Example","projects":[{}]}`, 422},
	} {
		req := httptest.NewRequest(http.MethodPut, "/profile", strings.NewReader(tc.body))
		ctx := security.WithRole(security.WithUserID(req.Context(), 42), models.RoleSeeker)
		rec := httptest.NewRecorder()
		h.UpdateSeeker(rec, req.WithContext(ctx))
		if rec.Code != tc.code {
			t.Fatalf("got %v, want %v", rec.Code, tc.code)
		}
	}
}

func TestSeekerGRPCErrors(t *testing.T) {
	for _, tc := range []struct {
		code     codes.Code
		httpCode int
	}{
		{codes.InvalidArgument, 422}, {codes.Unauthenticated, 401}, {codes.PermissionDenied, 403}, {codes.NotFound, 404},
		{codes.AlreadyExists, 409}, {codes.ResourceExhausted, 413}, {codes.Internal, 500},
	} {
		t.Run(tc.code.String(), func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeGRPCError(rec, status.Error(tc.code, "RPC message"), "fallback")
			if rec.Code != tc.httpCode {
				t.Fatalf("got %v, want %v", rec.Code, tc.httpCode)
			}
			if tc.code == codes.Internal {
				if strings.Contains(rec.Body.String(), "RPC message") {
					t.Fatalf("unexpected response %q when checking for %q", rec.Body.String(), "RPC message")
				}
			}
		})
	}
}
