package apiserver

import (
	"cloud/internal/proto/pb"
	"cloud/internal/store"
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type cloudStore interface {
	Open(ctx context.Context) error
	Close(ctx context.Context)
	ResultExists(ctx context.Context, id1, id2 int32) (bool, error)
	SaveResult(ctx context.Context, r store.SimilarityResult) error
	GetResultsByFileID(ctx context.Context, fileID int32) ([]store.SimilarityResult, error)
}

type cloudServer struct {
	pb.UnimplementedCloudServiceServer
	config   *Config
	logger   *slog.Logger
	store    cloudStore
	dbClient pb.FileServiceClient

	mu         sync.Mutex
	knownIDs   []int32
	imageCache map[int32][]byte
}

func New(config *Config) *cloudServer {
	return &cloudServer{
		config:     config,
		logger:     slog.New(slog.NewTextHandler(os.Stdout, nil)),
		store:      store.New(config.Store),
		imageCache: make(map[int32][]byte),
	}
}

var _ cloudStore = (*store.Store)(nil)

func (s *cloudServer) Start() error {
	if err := s.configureLogger(); err != nil {
		return err
	}

	ctx := context.Background()
	if err := s.store.Open(ctx); err != nil {
		return err
	}
	defer s.store.Close(ctx)

	conn, err := grpc.NewClient(s.config.DbAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("подключение к DB: %w", err)
	}
	defer conn.Close()
	s.dbClient = pb.NewFileServiceClient(conn)

	lis, err := net.Listen("tcp", s.config.BindAddr)
	if err != nil {
		return err
	}

	grpcServer := grpc.NewServer()
	pb.RegisterCloudServiceServer(grpcServer, s)

	s.logger.Info("Cloud сервер запущен", "addr", s.config.BindAddr)
	return grpcServer.Serve(lis)
}

func (s *cloudServer) RegisterFile(_ context.Context, req *pb.RegisterFileRequest) (*pb.RegisterFileResponse, error) {
	s.mu.Lock()
	s.knownIDs = append(s.knownIDs, req.Id)
	s.mu.Unlock()
	return &pb.RegisterFileResponse{}, nil
}

func (s *cloudServer) GetAnalys(ctx context.Context, req *pb.GetAnalysRequest) (*pb.GetAnalysResponse, error) {
	targetID := req.Id

	targetResp, err := s.dbClient.IssueFile(ctx, &pb.IssueFileRequest{Id: targetID})
	if err != nil {
		return nil, fmt.Errorf("получение файла %d: %w", targetID, err)
	}

	s.mu.Lock()
	ids := make([]int32, len(s.knownIDs))
	copy(ids, s.knownIDs)
	s.mu.Unlock()

	for _, otherID := range ids {
		if otherID == targetID {
			continue
		}

		exists, err := s.store.ResultExists(ctx, targetID, otherID)
		if err != nil {
			s.logger.Error("ResultExists", "error", err)
			continue
		}
		if exists {
			continue
		}

		otherResp, err := s.dbClient.IssueFile(ctx, &pb.IssueFileRequest{Id: otherID})
		if err != nil {
			s.logger.Error("IssueFile", "id", otherID, "error", err)
			continue
		}

		if targetResp.File != otherResp.File {
			continue
		}

		imagePath := fmt.Sprintf("cloud:%d", targetID)

		if err := s.store.SaveResult(ctx, store.SimilarityResult{
			FileID1:    targetID,
			FileID2:    otherID,
			Similarity: 1.0,
			ImagePath:  imagePath,
		}); err != nil {
			s.logger.Error("SaveResult", "error", err)
			continue
		}

		s.mu.Lock()
		if _, ok := s.imageCache[targetID]; !ok {
			s.imageCache[targetID] = []byte{}
		}
		s.mu.Unlock()
	}

	stored, err := s.store.GetResultsByFileID(ctx, targetID)
	if err != nil {
		return nil, err
	}

	results := make([]*pb.SimilarityResult, 0, len(stored))
	for _, r := range stored {
		comparedID := r.FileID2
		if r.FileID1 != targetID {
			comparedID = r.FileID1
		}
		results = append(results, &pb.SimilarityResult{
			ComparedId: comparedID,
			Similarity: r.Similarity,
			ImagePath:  r.ImagePath,
		})
	}

	return &pb.GetAnalysResponse{Results: results}, nil
}

func (s *cloudServer) GetWordCloud(_ context.Context, req *pb.GetWordCloudRequest) (*pb.GetWordCloudResponse, error) {
	s.mu.Lock()
	img, ok := s.imageCache[req.Id]
	if !ok {
		img = []byte{}
		s.imageCache[req.Id] = img
	}
	s.mu.Unlock()

	return &pb.GetWordCloudResponse{Image: img}, nil
}

func (s *cloudServer) configureLogger() error {
	level := parseLogLevel(s.config.LogLevel)
	s.logger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	s.logger.Info("Логгер инициализирован", "level", level.String())
	return nil
}

func parseLogLevel(levelStr string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(levelStr)) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
