package apiserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"web/internal/api/proto/pb"

	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type dbClient struct {
	conn *grpc.ClientConn
	pb.FileServiceClient
}

func newDbClient(addr string) (*dbClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &dbClient{conn: conn, FileServiceClient: pb.NewFileServiceClient(conn)}, nil
}

func (c *dbClient) close() error { return c.conn.Close() }

type cloudClient struct {
	conn *grpc.ClientConn
	pb.CloudServiceClient
}

func newCloudClient(addr string) (*cloudClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &cloudClient{conn: conn, CloudServiceClient: pb.NewCloudServiceClient(conn)}, nil
}

func (c *cloudClient) close() error { return c.conn.Close() }

type APIServer struct {
	config    *Config
	logger    *slog.Logger
	router    chi.Router
	dbSrvc    *dbClient
	cloudSrvc *cloudClient
}

func New(config *Config) *APIServer {
	db, err := newDbClient(config.GrpcAddr)
	if err != nil {
		slog.Error("DB клиент не создался", "error", err)
	}

	cloud, err := newCloudClient(config.CloudAddr)
	if err != nil {
		slog.Error("Cloud клиент не создался", "error", err)
	}

	return &APIServer{
		config:    config,
		logger:    slog.New(slog.NewTextHandler(os.Stdout, nil)),
		router:    chi.NewRouter(),
		dbSrvc:    db,
		cloudSrvc: cloud,
	}
}

func (s *APIServer) Start() error {
	if err := s.configureLogger(); err != nil {
		return err
	}
	s.configureRouter()
	s.logger.Info("Сервер работает", "addr", s.config.BindAddres)
	return http.ListenAndServe(s.config.BindAddres, s.router)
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

func (s *APIServer) configureRouter() {
	s.router.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("оно живое"))
	})
	s.router.Route("/api", func(r chi.Router) {
		r.Post("/File", s.PostFile)
		r.Get("/File", s.GetFile)
		r.Get("/Analys/{id}", s.GetAnalys)
		r.Get("/Cloud/{id}", s.GetCloud)
	})
}

type postFileRequest struct {
	File string `json:"file"`
}

type postFileResponse struct {
	ID int32 `json:"id"`
}

func (s *APIServer) PostFile(w http.ResponseWriter, r *http.Request) {
	var req postFileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	dbResp, err := s.dbSrvc.LoadFile(r.Context(), &pb.LoadFileRequest{File: req.File})
	if err != nil {
		s.logger.Error("LoadFile failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if _, err := s.cloudSrvc.RegisterFile(r.Context(), &pb.RegisterFileRequest{Id: dbResp.Id}); err != nil {
		s.logger.Error("RegisterFile failed", "error", err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(postFileResponse{ID: dbResp.Id})
}

type getFileResponse struct {
	File string `json:"file"`
}

func (s *APIServer) GetFile(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDQuery(r)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	resp, err := s.dbSrvc.IssueFile(r.Context(), &pb.IssueFileRequest{Id: id})
	if err != nil {
		s.logger.Error("IssueFile failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(getFileResponse{File: resp.File})
}

type similarityResult struct {
	ComparedID int32   `json:"compared_id"`
	Similarity float64 `json:"similarity"`
	ImagePath  string  `json:"image_path"`
}

func (s *APIServer) GetAnalys(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	resp, err := s.cloudSrvc.GetAnalys(r.Context(), &pb.GetAnalysRequest{Id: id})
	if err != nil {
		s.logger.Error("GetAnalys failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	results := make([]similarityResult, len(resp.Results))
	for i, sr := range resp.Results {
		results[i] = similarityResult{
			ComparedID: sr.ComparedId,
			Similarity: sr.Similarity,
			ImagePath:  sr.ImagePath,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func (s *APIServer) GetCloud(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	resp, err := s.cloudSrvc.GetWordCloud(r.Context(), &pb.GetWordCloudRequest{Id: id})
	if err != nil {
		s.logger.Error("GetWordCloud failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Write(resp.Image)
}

func parseIDParam(r *http.Request, param string) (int32, error) {
	v, err := strconv.ParseInt(chi.URLParam(r, param), 10, 32)
	return int32(v), err
}

func parseIDQuery(r *http.Request) (int32, error) {
	v, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 32)
	return int32(v), err
}
