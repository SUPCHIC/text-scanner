package apiserver

import (
	"context"
	"db/internal/proto/pb"
	"errors"
	"io"
	"log/slog"
	"testing"
)

type mockFileStore struct {
	openFn      func(ctx context.Context) error
	closeFn     func(ctx context.Context)
	loadFileFn  func(ctx context.Context, content string) (int32, error)
	issueFileFn func(ctx context.Context, id int32) (string, error)
}

func (m *mockFileStore) Open(ctx context.Context) error {
	if m.openFn != nil {
		return m.openFn(ctx)
	}
	return nil
}
func (m *mockFileStore) Close(ctx context.Context) {
	if m.closeFn != nil {
		m.closeFn(ctx)
	}
}
func (m *mockFileStore) LoadFile(ctx context.Context, content string) (int32, error) {
	return m.loadFileFn(ctx, content)
}
func (m *mockFileStore) IssueFile(ctx context.Context, id int32) (string, error) {
	return m.issueFileFn(ctx, id)
}

func newTestDBServer(s fileStore) *APIServer {
	return &APIServer{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		store:  s,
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
		{"verbose", slog.LevelInfo},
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

func TestLoadFile_Success(t *testing.T) {
	s := newTestDBServer(&mockFileStore{
		loadFileFn: func(ctx context.Context, content string) (int32, error) {
			if content != "hello" {
				t.Errorf("unexpected content: %q", content)
			}
			return 42, nil
		},
	})

	resp, err := s.LoadFile(context.Background(), &pb.LoadFileRequest{File: "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Id != 42 {
		t.Errorf("Id = %d, want 42", resp.Id)
	}
}

func TestLoadFile_StoreError(t *testing.T) {
	storeErr := errors.New("insert failed")
	s := newTestDBServer(&mockFileStore{
		loadFileFn: func(ctx context.Context, content string) (int32, error) {
			return 0, storeErr
		},
	})

	_, err := s.LoadFile(context.Background(), &pb.LoadFileRequest{File: "text"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, storeErr) {
		t.Errorf("error = %v, want %v", err, storeErr)
	}
}

func TestLoadFile_EmptyContent(t *testing.T) {
	s := newTestDBServer(&mockFileStore{
		loadFileFn: func(ctx context.Context, content string) (int32, error) {
			return 1, nil
		},
	})

	resp, err := s.LoadFile(context.Background(), &pb.LoadFileRequest{File: ""})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Id != 1 {
		t.Errorf("Id = %d, want 1", resp.Id)
	}
}

func TestIssueFile_Success(t *testing.T) {
	s := newTestDBServer(&mockFileStore{
		issueFileFn: func(ctx context.Context, id int32) (string, error) {
			if id != 7 {
				t.Errorf("unexpected id: %d", id)
			}
			return "file content", nil
		},
	})

	resp, err := s.IssueFile(context.Background(), &pb.IssueFileRequest{Id: 7})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.File != "file content" {
		t.Errorf("File = %q, want %q", resp.File, "file content")
	}
}

func TestIssueFile_StoreError(t *testing.T) {
	storeErr := errors.New("not found")
	s := newTestDBServer(&mockFileStore{
		issueFileFn: func(ctx context.Context, id int32) (string, error) {
			return "", storeErr
		},
	})

	_, err := s.IssueFile(context.Background(), &pb.IssueFileRequest{Id: 99})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, storeErr) {
		t.Errorf("error = %v, want %v", err, storeErr)
	}
}
