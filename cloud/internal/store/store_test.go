//go:build integration

package store_test

import (
	"context"
	"os"
	"testing"

	"cloud/internal/store"
)

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}
	return "postgres://postgres:password@localhost:5432/cloudservice_test"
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

func TestSaveResult_GetResultsByFileID(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()

	r := store.SimilarityResult{
		FileID1:    1,
		FileID2:    2,
		Similarity: 1.0,
		ImagePath:  "cloud:1",
	}
	if err := s.SaveResult(ctx, r); err != nil {
		t.Fatalf("SaveResult: %v", err)
	}

	results, err := s.GetResultsByFileID(ctx, 1)
	if err != nil {
		t.Fatalf("GetResultsByFileID: %v", err)
	}
	found := false
	for _, res := range results {
		if (res.FileID1 == 1 && res.FileID2 == 2) || (res.FileID1 == 2 && res.FileID2 == 1) {
			found = true
			if res.Similarity != 1.0 {
				t.Errorf("Similarity = %f, want 1.0", res.Similarity)
			}
			if res.ImagePath != "cloud:1" {
				t.Errorf("ImagePath = %q, want %q", res.ImagePath, "cloud:1")
			}
		}
	}
	if !found {
		t.Error("saved result not found in GetResultsByFileID")
	}
}

func TestGetResultsByFileID_BothDirections(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()

	r := store.SimilarityResult{FileID1: 10, FileID2: 20, Similarity: 1.0, ImagePath: "cloud:10"}
	if err := s.SaveResult(ctx, r); err != nil {
		t.Fatalf("SaveResult: %v", err)
	}

	// Запрос по file_id2 тоже должен вернуть результат
	results, err := s.GetResultsByFileID(ctx, 20)
	if err != nil {
		t.Fatalf("GetResultsByFileID(20): %v", err)
	}
	if len(results) == 0 {
		t.Error("expected result when querying by file_id2")
	}
}

func TestResultExists_NotExists(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()

	exists, err := s.ResultExists(ctx, 999998, 999997)
	if err != nil {
		t.Fatalf("ResultExists: %v", err)
	}
	if exists {
		t.Error("expected false for nonexistent pair")
	}
}

func TestResultExists_AfterSave(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()

	r := store.SimilarityResult{FileID1: 100, FileID2: 200, Similarity: 1.0, ImagePath: "cloud:100"}
	if err := s.SaveResult(ctx, r); err != nil {
		t.Fatalf("SaveResult: %v", err)
	}

	exists, err := s.ResultExists(ctx, 100, 200)
	if err != nil {
		t.Fatalf("ResultExists: %v", err)
	}
	if !exists {
		t.Error("expected true after saving result")
	}

	// Также проверяем обратный порядок
	exists, err = s.ResultExists(ctx, 200, 100)
	if err != nil {
		t.Fatalf("ResultExists reversed: %v", err)
	}
	if !exists {
		t.Error("expected true for reversed pair")
	}
}
