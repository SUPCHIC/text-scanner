package apiserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"web/internal/api/proto/pb"

	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"
)

type mockFileServiceClient struct {
	loadFileFn  func(ctx context.Context, in *pb.LoadFileRequest, opts ...grpc.CallOption) (*pb.LoadFileResponse, error)
	issueFileFn func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error)
}

func (m *mockFileServiceClient) LoadFile(ctx context.Context, in *pb.LoadFileRequest, opts ...grpc.CallOption) (*pb.LoadFileResponse, error) {
	return m.loadFileFn(ctx, in, opts...)
}
func (m *mockFileServiceClient) IssueFile(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
	return m.issueFileFn(ctx, in, opts...)
}

type mockCloudServiceClient struct {
	registerFileFn func(ctx context.Context, in *pb.RegisterFileRequest, opts ...grpc.CallOption) (*pb.RegisterFileResponse, error)
	getAnalysFn    func(ctx context.Context, in *pb.GetAnalysRequest, opts ...grpc.CallOption) (*pb.GetAnalysResponse, error)
	getWordCloudFn func(ctx context.Context, in *pb.GetWordCloudRequest, opts ...grpc.CallOption) (*pb.GetWordCloudResponse, error)
}

func (m *mockCloudServiceClient) RegisterFile(ctx context.Context, in *pb.RegisterFileRequest, opts ...grpc.CallOption) (*pb.RegisterFileResponse, error) {
	return m.registerFileFn(ctx, in, opts...)
}
func (m *mockCloudServiceClient) GetAnalys(ctx context.Context, in *pb.GetAnalysRequest, opts ...grpc.CallOption) (*pb.GetAnalysResponse, error) {
	return m.getAnalysFn(ctx, in, opts...)
}
func (m *mockCloudServiceClient) GetWordCloud(ctx context.Context, in *pb.GetWordCloudRequest, opts ...grpc.CallOption) (*pb.GetWordCloudResponse, error) {
	return m.getWordCloudFn(ctx, in, opts...)
}

func newTestAPIServer(db pb.FileServiceClient, cloud pb.CloudServiceClient) *APIServer {
	s := &APIServer{
		config:    NewConfig(),
		logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		router:    chi.NewRouter(),
		dbSrvc:    &dbClient{FileServiceClient: db},
		cloudSrvc: &cloudClient{CloudServiceClient: cloud},
	}
	s.configureRouter()
	return s
}

func TestParseLogLevel(t *testing.T) {
	tests := []struct {
		input string
		want  slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"DEBUG", slog.LevelDebug},
		{"  debug  ", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"INFO", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"warning", slog.LevelWarn},
		{"WARN", slog.LevelWarn},
		{"WARNING", slog.LevelWarn},
		{"error", slog.LevelError},
		{"ERROR", slog.LevelError},
		{"unknown", slog.LevelInfo},
		{"", slog.LevelInfo},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parseLogLevel(tt.input)
			if got != tt.want {
				t.Errorf("parseLogLevel(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseIDQuery_Valid(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?id=42", nil)
	id, err := parseIDQuery(req)
	if err != nil {
		t.Fatal(err)
	}
	if id != 42 {
		t.Errorf("id = %d, want 42", id)
	}
}

func TestParseIDQuery_Zero(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?id=0", nil)
	id, err := parseIDQuery(req)
	if err != nil {
		t.Fatal(err)
	}
	if id != 0 {
		t.Errorf("id = %d, want 0", id)
	}
}

func TestParseIDQuery_Missing(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	_, err := parseIDQuery(req)
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestParseIDQuery_NonNumeric(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?id=abc", nil)
	_, err := parseIDQuery(req)
	if err == nil {
		t.Fatal("expected error for non-numeric id")
	}
}

func TestHealthCheck(t *testing.T) {
	s := newTestAPIServer(nil, nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestPostFile_Success(t *testing.T) {
	db := &mockFileServiceClient{
		loadFileFn: func(ctx context.Context, in *pb.LoadFileRequest, opts ...grpc.CallOption) (*pb.LoadFileResponse, error) {
			if in.File != "hello world" {
				t.Errorf("File = %q, want %q", in.File, "hello world")
			}
			return &pb.LoadFileResponse{Id: 10}, nil
		},
	}
	cloud := &mockCloudServiceClient{
		registerFileFn: func(ctx context.Context, in *pb.RegisterFileRequest, opts ...grpc.CallOption) (*pb.RegisterFileResponse, error) {
			if in.Id != 10 {
				t.Errorf("RegisterFile id = %d, want 10", in.Id)
			}
			return &pb.RegisterFileResponse{}, nil
		},
	}

	s := newTestAPIServer(db, cloud)
	body, _ := json.Marshal(postFileRequest{File: "hello world"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/File", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusCreated)
	}
	var resp postFileResponse
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp.ID != 10 {
		t.Errorf("ID = %d, want 10", resp.ID)
	}
}

func TestPostFile_InvalidBody(t *testing.T) {
	s := newTestAPIServer(nil, nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/File", strings.NewReader("not-json"))
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestPostFile_DBError(t *testing.T) {
	db := &mockFileServiceClient{
		loadFileFn: func(ctx context.Context, in *pb.LoadFileRequest, opts ...grpc.CallOption) (*pb.LoadFileResponse, error) {
			return nil, errors.New("db unavailable")
		},
	}
	cloud := &mockCloudServiceClient{}

	s := newTestAPIServer(db, cloud)
	body, _ := json.Marshal(postFileRequest{File: "text"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/File", bytes.NewReader(body))
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
}

func TestPostFile_CloudRegisterError_NonFatal(t *testing.T) {
	// Ошибка RegisterFile не критична: запрос должен завершиться успехом
	db := &mockFileServiceClient{
		loadFileFn: func(ctx context.Context, in *pb.LoadFileRequest, opts ...grpc.CallOption) (*pb.LoadFileResponse, error) {
			return &pb.LoadFileResponse{Id: 5}, nil
		},
	}
	cloud := &mockCloudServiceClient{
		registerFileFn: func(ctx context.Context, in *pb.RegisterFileRequest, opts ...grpc.CallOption) (*pb.RegisterFileResponse, error) {
			return nil, errors.New("cloud unavailable")
		},
	}

	s := newTestAPIServer(db, cloud)
	body, _ := json.Marshal(postFileRequest{File: "text"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/File", bytes.NewReader(body))
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d (cloud error must be non-fatal)", rr.Code, http.StatusCreated)
	}
}

func TestGetFile_Success(t *testing.T) {
	db := &mockFileServiceClient{
		issueFileFn: func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
			if in.Id != 3 {
				t.Errorf("IssueFile id = %d, want 3", in.Id)
			}
			return &pb.IssueFileResponse{File: "content"}, nil
		},
	}
	s := newTestAPIServer(db, nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/File?id=3", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	var resp getFileResponse
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp.File != "content" {
		t.Errorf("File = %q, want %q", resp.File, "content")
	}
}

func TestGetFile_InvalidID(t *testing.T) {
	s := newTestAPIServer(nil, nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/File?id=abc", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestGetFile_MissingID(t *testing.T) {
	s := newTestAPIServer(nil, nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/File", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestGetFile_DBError(t *testing.T) {
	db := &mockFileServiceClient{
		issueFileFn: func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
			return nil, errors.New("not found")
		},
	}
	s := newTestAPIServer(db, nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/File?id=99", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
}

func TestGetAnalys_Success(t *testing.T) {
	cloud := &mockCloudServiceClient{
		getAnalysFn: func(ctx context.Context, in *pb.GetAnalysRequest, opts ...grpc.CallOption) (*pb.GetAnalysResponse, error) {
			return &pb.GetAnalysResponse{
				Results: []*pb.SimilarityResult{
					{ComparedId: 2, Similarity: 1.0, ImagePath: "cloud:1"},
				},
			}, nil
		},
	}
	s := newTestAPIServer(nil, cloud)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/Analys/1", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	var results []similarityResult
	json.NewDecoder(rr.Body).Decode(&results)
	if len(results) != 1 {
		t.Fatalf("results count = %d, want 1", len(results))
	}
	if results[0].ComparedID != 2 {
		t.Errorf("ComparedID = %d, want 2", results[0].ComparedID)
	}
	if results[0].Similarity != 1.0 {
		t.Errorf("Similarity = %f, want 1.0", results[0].Similarity)
	}
	if results[0].ImagePath != "cloud:1" {
		t.Errorf("ImagePath = %q, want %q", results[0].ImagePath, "cloud:1")
	}
}

func TestGetAnalys_EmptyResults(t *testing.T) {
	cloud := &mockCloudServiceClient{
		getAnalysFn: func(ctx context.Context, in *pb.GetAnalysRequest, opts ...grpc.CallOption) (*pb.GetAnalysResponse, error) {
			return &pb.GetAnalysResponse{Results: nil}, nil
		},
	}
	s := newTestAPIServer(nil, cloud)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/Analys/1", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestGetAnalys_InvalidID(t *testing.T) {
	s := newTestAPIServer(nil, nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/Analys/abc", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestGetAnalys_CloudError(t *testing.T) {
	cloud := &mockCloudServiceClient{
		getAnalysFn: func(ctx context.Context, in *pb.GetAnalysRequest, opts ...grpc.CallOption) (*pb.GetAnalysResponse, error) {
			return nil, errors.New("cloud error")
		},
	}
	s := newTestAPIServer(nil, cloud)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/Analys/1", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
}

func TestGetCloud_Success(t *testing.T) {
	imgData := []byte{0x89, 0x50, 0x4E, 0x47}
	cloud := &mockCloudServiceClient{
		getWordCloudFn: func(ctx context.Context, in *pb.GetWordCloudRequest, opts ...grpc.CallOption) (*pb.GetWordCloudResponse, error) {
			if in.Id != 5 {
				t.Errorf("GetWordCloud id = %d, want 5", in.Id)
			}
			return &pb.GetWordCloudResponse{Image: imgData}, nil
		},
	}
	s := newTestAPIServer(nil, cloud)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/Cloud/5", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want %q", ct, "image/png")
	}
	if !bytes.Equal(rr.Body.Bytes(), imgData) {
		t.Errorf("body = %v, want %v", rr.Body.Bytes(), imgData)
	}
}

func TestGetCloud_EmptyImage(t *testing.T) {
	cloud := &mockCloudServiceClient{
		getWordCloudFn: func(ctx context.Context, in *pb.GetWordCloudRequest, opts ...grpc.CallOption) (*pb.GetWordCloudResponse, error) {
			return &pb.GetWordCloudResponse{Image: []byte{}}, nil
		},
	}
	s := newTestAPIServer(nil, cloud)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/Cloud/1", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestGetCloud_InvalidID(t *testing.T) {
	s := newTestAPIServer(nil, nil)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/Cloud/xyz", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestGetCloud_CloudError(t *testing.T) {
	cloud := &mockCloudServiceClient{
		getWordCloudFn: func(ctx context.Context, in *pb.GetWordCloudRequest, opts ...grpc.CallOption) (*pb.GetWordCloudResponse, error) {
			return nil, errors.New("unavailable")
		},
	}
	s := newTestAPIServer(nil, cloud)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/Cloud/1", nil)
	s.router.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
}
