package store_test

import (
	"context"
	"os"
	"testing"

	"db/internal/store"
)

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://postgres:password@localhost:5432/dbservice_test"
	}
	return url
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	cfg := &store.Config{DatabaseURL: testDatabaseURL(t)}
	s := store.New(cfg)
	if err := s.Open(context.Background()); err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	return s
}

func TestLoadFile_IssueFile_RoundTrip(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()

	id, err := s.LoadFile(ctx, "integration test content")
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if id <= 0 {
		t.Errorf("expected positive id, got %d", id)
	}

	got, err := s.IssueFile(ctx, id)
	if err != nil {
		t.Fatalf("IssueFile: %v", err)
	}
	if got != "integration test content" {
		t.Errorf("content = %q, want %q", got, "integration test content")
	}
}

func TestIssueFile_NotFound(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()

	_, err := s.IssueFile(ctx, 999999999)
	if err == nil {
		t.Fatal("expected error for nonexistent id, got nil")
	}
}

func TestLoadFile_MultipleFiles(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()

	contents := []string{"file one", "file two", "file three"}
	ids := make([]int32, len(contents))

	for i, c := range contents {
		id, err := s.LoadFile(ctx, c)
		if err != nil {
			t.Fatalf("LoadFile(%q): %v", c, err)
		}
		ids[i] = id
	}

	seen := make(map[int32]bool)
	for _, id := range ids {
		if seen[id] {
			t.Errorf("duplicate id: %d", id)
		}
		seen[id] = true
	}

	for i, id := range ids {
		got, err := s.IssueFile(ctx, id)
		if err != nil {
			t.Fatalf("IssueFile(%d): %v", id, err)
		}
		if got != contents[i] {
			t.Errorf("id=%d: content = %q, want %q", id, got, contents[i])
		}
	}
}
