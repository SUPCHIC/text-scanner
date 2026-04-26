package apiserver

import (
	"cloud/internal/proto/pb"
	"cloud/internal/store"
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"

	"google.golang.org/grpc"
)

type mockCloudStore struct {
	openFn               func(ctx context.Context) error
	closeFn              func(ctx context.Context)
	resultExistsFn       func(ctx context.Context, id1, id2 int32) (bool, error)
	saveResultFn         func(ctx context.Context, r store.SimilarityResult) error
	getResultsByFileIDFn func(ctx context.Context, fileID int32) ([]store.SimilarityResult, error)
}

func (m *mockCloudStore) Open(ctx context.Context) error {
	if m.openFn != nil {
		return m.openFn(ctx)
	}
	return nil
}
func (m *mockCloudStore) Close(ctx context.Context) {
	if m.closeFn != nil {
		m.closeFn(ctx)
	}
}
func (m *mockCloudStore) ResultExists(ctx context.Context, id1, id2 int32) (bool, error) {
	return m.resultExistsFn(ctx, id1, id2)
}
func (m *mockCloudStore) SaveResult(ctx context.Context, r store.SimilarityResult) error {
	return m.saveResultFn(ctx, r)
}
func (m *mockCloudStore) GetResultsByFileID(ctx context.Context, fileID int32) ([]store.SimilarityResult, error) {
	return m.getResultsByFileIDFn(ctx, fileID)
}

type mockFileServiceClient struct {
	issueFileFn func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error)
	loadFileFn  func(ctx context.Context, in *pb.LoadFileRequest, opts ...grpc.CallOption) (*pb.LoadFileResponse, error)
}

func (m *mockFileServiceClient) LoadFile(ctx context.Context, in *pb.LoadFileRequest, opts ...grpc.CallOption) (*pb.LoadFileResponse, error) {
	if m.loadFileFn != nil {
		return m.loadFileFn(ctx, in, opts...)
	}
	return nil, errors.New("not implemented")
}
func (m *mockFileServiceClient) IssueFile(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
	return m.issueFileFn(ctx, in, opts...)
}

func newTestCloudServer(s cloudStore, db pb.FileServiceClient) *cloudServer {
	return &cloudServer{
		logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		store:      s,
		dbClient:   db,
		imageCache: make(map[int32][]byte),
	}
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

func TestRegisterFile_AppendsSingleID(t *testing.T) {
	s := newTestCloudServer(nil, nil)

	_, err := s.RegisterFile(context.Background(), &pb.RegisterFileRequest{Id: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(s.knownIDs) != 1 || s.knownIDs[0] != 1 {
		t.Errorf("knownIDs = %v, want [1]", s.knownIDs)
	}
}

func TestRegisterFile_AppendsMultipleIDs(t *testing.T) {
	s := newTestCloudServer(nil, nil)

	for _, id := range []int32{10, 20, 30} {
		if _, err := s.RegisterFile(context.Background(), &pb.RegisterFileRequest{Id: id}); err != nil {
			t.Fatalf("RegisterFile(%d): %v", id, err)
		}
	}
	if len(s.knownIDs) != 3 {
		t.Errorf("knownIDs length = %d, want 3", len(s.knownIDs))
	}
}

func TestRegisterFile_Concurrent(t *testing.T) {
	s := newTestCloudServer(nil, nil)

	const n = 100
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(id int32) {
			defer wg.Done()
			s.RegisterFile(context.Background(), &pb.RegisterFileRequest{Id: id})
		}(int32(i))
	}
	wg.Wait()

	if len(s.knownIDs) != n {
		t.Errorf("knownIDs length = %d, want %d", len(s.knownIDs), n)
	}
}

func TestGetWordCloud_NotCachedReturnsEmpty(t *testing.T) {
	s := newTestCloudServer(nil, nil)

	resp, err := s.GetWordCloud(context.Background(), &pb.GetWordCloudRequest{Id: 42})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Image == nil {
		t.Error("Image must not be nil")
	}
	if len(resp.Image) != 0 {
		t.Errorf("Image length = %d, want 0 (stub)", len(resp.Image))
	}

	if _, ok := s.imageCache[42]; !ok {
		t.Error("expected id 42 to be added to imageCache after GetWordCloud")
	}
}

func TestGetWordCloud_ReturnsCachedImage(t *testing.T) {
	s := newTestCloudServer(nil, nil)
	s.imageCache[7] = []byte{0x89, 0x50, 0x4E, 0x47}

	resp, err := s.GetWordCloud(context.Background(), &pb.GetWordCloudRequest{Id: 7})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Image) != 4 {
		t.Errorf("Image length = %d, want 4", len(resp.Image))
	}
}

func TestGetWordCloud_ConcurrentSafe(t *testing.T) {
	s := newTestCloudServer(nil, nil)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(id int32) {
			defer wg.Done()
			s.GetWordCloud(context.Background(), &pb.GetWordCloudRequest{Id: id % 5})
		}(int32(i))
	}
	wg.Wait()
}

func TestGetAnalys_NoKnownFiles(t *testing.T) {
	st := &mockCloudStore{
		getResultsByFileIDFn: func(ctx context.Context, fileID int32) ([]store.SimilarityResult, error) {
			return nil, nil
		},
	}
	db := &mockFileServiceClient{
		issueFileFn: func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
			return &pb.IssueFileResponse{File: "content"}, nil
		},
	}
	s := newTestCloudServer(st, db)

	resp, err := s.GetAnalys(context.Background(), &pb.GetAnalysRequest{Id: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) != 0 {
		t.Errorf("expected 0 results, got %d", len(resp.Results))
	}
}

func TestGetAnalys_SkipsSelf(t *testing.T) {
	st := &mockCloudStore{
		getResultsByFileIDFn: func(ctx context.Context, fileID int32) ([]store.SimilarityResult, error) {
			return nil, nil
		},
	}
	db := &mockFileServiceClient{
		issueFileFn: func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
			return &pb.IssueFileResponse{File: "text"}, nil
		},
	}
	s := newTestCloudServer(st, db)
	s.knownIDs = []int32{5} // только сам файл

	resp, err := s.GetAnalys(context.Background(), &pb.GetAnalysRequest{Id: 5})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) != 0 {
		t.Errorf("expected 0 results, got %d", len(resp.Results))
	}
}

func TestGetAnalys_DifferentContentNoMatch(t *testing.T) {
	st := &mockCloudStore{
		resultExistsFn: func(ctx context.Context, id1, id2 int32) (bool, error) {
			return false, nil
		},
		saveResultFn: func(ctx context.Context, r store.SimilarityResult) error {
			t.Error("SaveResult must not be called for non-matching files")
			return nil
		},
		getResultsByFileIDFn: func(ctx context.Context, fileID int32) ([]store.SimilarityResult, error) {
			return nil, nil
		},
	}
	files := map[int32]string{1: "aaa", 2: "bbb"}
	db := &mockFileServiceClient{
		issueFileFn: func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
			return &pb.IssueFileResponse{File: files[in.Id]}, nil
		},
	}
	s := newTestCloudServer(st, db)
	s.knownIDs = []int32{1, 2}

	resp, err := s.GetAnalys(context.Background(), &pb.GetAnalysRequest{Id: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) != 0 {
		t.Errorf("expected 0 results, got %d", len(resp.Results))
	}
}

func TestGetAnalys_IdenticalContentSavesResult(t *testing.T) {
	var saved []store.SimilarityResult
	st := &mockCloudStore{
		resultExistsFn: func(ctx context.Context, id1, id2 int32) (bool, error) {
			return false, nil
		},
		saveResultFn: func(ctx context.Context, r store.SimilarityResult) error {
			saved = append(saved, r)
			return nil
		},
		getResultsByFileIDFn: func(ctx context.Context, fileID int32) ([]store.SimilarityResult, error) {
			return saved, nil
		},
	}
	db := &mockFileServiceClient{
		issueFileFn: func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
			return &pb.IssueFileResponse{File: "identical"}, nil
		},
	}
	s := newTestCloudServer(st, db)
	s.knownIDs = []int32{1, 2}

	resp, err := s.GetAnalys(context.Background(), &pb.GetAnalysRequest{Id: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(resp.Results))
	}
	if resp.Results[0].Similarity != 1.0 {
		t.Errorf("Similarity = %f, want 1.0", resp.Results[0].Similarity)
	}
	if resp.Results[0].ComparedId != 2 {
		t.Errorf("ComparedId = %d, want 2", resp.Results[0].ComparedId)
	}
	if resp.Results[0].ImagePath != "cloud:1" {
		t.Errorf("ImagePath = %q, want %q", resp.Results[0].ImagePath, "cloud:1")
	}
}

func TestGetAnalys_SkipsAlreadyExistingResult(t *testing.T) {
	existingResult := store.SimilarityResult{FileID1: 1, FileID2: 2, Similarity: 1.0, ImagePath: "cloud:1"}
	st := &mockCloudStore{
		resultExistsFn: func(ctx context.Context, id1, id2 int32) (bool, error) {
			return true, nil
		},
		saveResultFn: func(ctx context.Context, r store.SimilarityResult) error {
			t.Error("SaveResult must not be called when result already exists")
			return nil
		},
		getResultsByFileIDFn: func(ctx context.Context, fileID int32) ([]store.SimilarityResult, error) {
			return []store.SimilarityResult{existingResult}, nil
		},
	}
	db := &mockFileServiceClient{
		issueFileFn: func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
			return &pb.IssueFileResponse{File: "text"}, nil
		},
	}
	s := newTestCloudServer(st, db)
	s.knownIDs = []int32{1, 2}

	resp, err := s.GetAnalys(context.Background(), &pb.GetAnalysRequest{Id: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("expected 1 result from store, got %d", len(resp.Results))
	}
}

func TestGetAnalys_DBFetchTargetError(t *testing.T) {
	db := &mockFileServiceClient{
		issueFileFn: func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
			return nil, errors.New("db unreachable")
		},
	}
	s := newTestCloudServer(nil, db)
	s.knownIDs = []int32{1}

	_, err := s.GetAnalys(context.Background(), &pb.GetAnalysRequest{Id: 1})
	if err == nil {
		t.Fatal("expected error when db client fails for target file")
	}
}

func TestGetAnalys_ImageCachePopulated(t *testing.T) {
	var saved []store.SimilarityResult
	st := &mockCloudStore{
		resultExistsFn: func(ctx context.Context, id1, id2 int32) (bool, error) {
			return false, nil
		},
		saveResultFn: func(ctx context.Context, r store.SimilarityResult) error {
			saved = append(saved, r)
			return nil
		},
		getResultsByFileIDFn: func(ctx context.Context, fileID int32) ([]store.SimilarityResult, error) {
			return saved, nil
		},
	}
	db := &mockFileServiceClient{
		issueFileFn: func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
			return &pb.IssueFileResponse{File: "same"}, nil
		},
	}
	s := newTestCloudServer(st, db)
	s.knownIDs = []int32{1, 2}

	s.GetAnalys(context.Background(), &pb.GetAnalysRequest{Id: 1})

	s.mu.Lock()
	_, ok := s.imageCache[1]
	s.mu.Unlock()
	if !ok {
		t.Error("imageCache must contain entry for target id=1 after match found")
	}
}

func TestGetAnalys_ComparedIDResolvedCorrectly(t *testing.T) {
	storedResult := store.SimilarityResult{FileID1: 2, FileID2: 1, Similarity: 1.0, ImagePath: "cloud:2"}
	st := &mockCloudStore{
		resultExistsFn: func(ctx context.Context, id1, id2 int32) (bool, error) {
			return false, nil
		},
		saveResultFn: func(ctx context.Context, r store.SimilarityResult) error { return nil },
		getResultsByFileIDFn: func(ctx context.Context, fileID int32) ([]store.SimilarityResult, error) {
			return []store.SimilarityResult{storedResult}, nil
		},
	}
	db := &mockFileServiceClient{
		issueFileFn: func(ctx context.Context, in *pb.IssueFileRequest, opts ...grpc.CallOption) (*pb.IssueFileResponse, error) {
			return &pb.IssueFileResponse{File: "same"}, nil
		},
	}
	s := newTestCloudServer(st, db)
	s.knownIDs = []int32{1, 2}

	resp, err := s.GetAnalys(context.Background(), &pb.GetAnalysRequest{Id: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) == 0 {
		t.Fatal("expected at least 1 result")
	}
	if resp.Results[0].ComparedId != 2 {
		t.Errorf("ComparedId = %d, want 2", resp.Results[0].ComparedId)
	}
}
