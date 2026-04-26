package apiserver

import (
	"context"
	"db/internal/proto/pb"
	"db/internal/store"
	"log/slog"
	"net"
	"os"
	"strings"

	"google.golang.org/grpc"
)

type fileStore interface {
	Open(ctx context.Context) error
	Close(ctx context.Context)
	LoadFile(ctx context.Context, content string) (int32, error)
	IssueFile(ctx context.Context, id int32) (string, error)
}

type APIServer struct {
	pb.UnimplementedFileServiceServer
	config *Config
	logger *slog.Logger
	store  fileStore
}

func New(config *Config) *APIServer {
	return &APIServer{
		config: config,
		logger: slog.New(slog.NewTextHandler(os.Stdout, nil)),
		store:  store.New(config.Store),
	}
}

var _ fileStore = (*store.Store)(nil)

func (s *APIServer) Start() error {
	if err := s.configureLogger(); err != nil {
		return err
	}

	ctx := context.Background()
	if err := s.store.Open(ctx); err != nil {
		return err
	}
	defer s.store.Close(ctx)

	lis, err := net.Listen("tcp", s.config.BindAddr)
	if err != nil {
		return err
	}

	grpcServer := grpc.NewServer()
	pb.RegisterFileServiceServer(grpcServer, s)

	s.logger.Info("DB сервер запущен", "addr", s.config.BindAddr)
	return grpcServer.Serve(lis)
}

func (s *APIServer) LoadFile(ctx context.Context, req *pb.LoadFileRequest) (*pb.LoadFileResponse, error) {
	id, err := s.store.LoadFile(ctx, req.File)
	if err != nil {
		s.logger.Error("LoadFile failed", "error", err)
		return nil, err
	}
	return &pb.LoadFileResponse{Id: id}, nil
}

func (s *APIServer) IssueFile(ctx context.Context, req *pb.IssueFileRequest) (*pb.IssueFileResponse, error) {
	content, err := s.store.IssueFile(ctx, req.Id)
	if err != nil {
		s.logger.Error("IssueFile failed", "error", err)
		return nil, err
	}
	return &pb.IssueFileResponse{File: content}, nil
}

func (s *APIServer) configureLogger() error {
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
