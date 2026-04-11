package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kaungmyathan22/golang-chat-service/internal/cache"
	"github.com/kaungmyathan22/golang-chat-service/internal/config"
	"github.com/kaungmyathan22/golang-chat-service/internal/database"
	"github.com/kaungmyathan22/golang-chat-service/internal/handler"
	"github.com/kaungmyathan22/golang-chat-service/internal/observability"
	"github.com/kaungmyathan22/golang-chat-service/internal/queue"
	"github.com/kaungmyathan22/golang-chat-service/internal/repository"
	"github.com/kaungmyathan22/golang-chat-service/internal/service"
	"github.com/kaungmyathan22/golang-chat-service/internal/websocket"
	"github.com/kaungmyathan22/golang-chat-service/internal/worker"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/joho/godotenv"
	"go.uber.org/zap"
)

func main() {
	_ = godotenv.Load()

	cfg := config.DefaultConfig("chat-service")

	logger, err := observability.NewLogger(cfg.Log)
	if err != nil {
		fmt.Fprintf(os.Stderr, "logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	logger.Info("starting", zap.String("app", cfg.App.Name))

	shutdownTracer, err := observability.NewTracerProvider(cfg.Otel)
	if err != nil {
		logger.Fatal("tracer", zap.Error(err))
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTracer.Shutdown(ctx)
	}()

	metrics, err := observability.NewMetrics()
	if err != nil {
		logger.Fatal("metrics", zap.Error(err))
	}

	ctx := context.Background()
	db, err := database.New(ctx, cfg.Database)
	if err != nil {
		logger.Fatal("database", zap.Error(err))
	}
	defer func() { _ = db.Close() }()
	if cfg.Database.AutoMigrate {
		if err := database.RunMigrations(ctx, db, cfg.Database.MigrationsPath); err != nil {
			logger.Fatal("migrate", zap.Error(err))
		}
	}

	cacheClient, err := cache.New(cfg.Cache)
	if err != nil {
		logger.Fatal("cache", zap.Error(err))
	}
	defer func() { _ = cacheClient.Close() }()

	queueClient, err := queue.New(cfg.Queue)
	if err != nil {
		logger.Fatal("queue", zap.Error(err))
	}
	defer func() { _ = queueClient.Close() }()

	repo := repository.NewUserRepository(db, logger)

	svc := service.NewUserService(repo, queueClient, logger, metrics)

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	wp := worker.NewPool(cfg.Worker, queueClient, svc, logger)
	wp.Start(workerCtx)

	health := handler.NewHealthHandler(
		logger,
		db,
		cacheClient,
		queueClient,
	)
	api := handler.NewAPIHandler(svc, logger, metrics)

	wsHub := websocket.NewHub(logger)
	defer wsHub.Stop()

	wsHandler := handler.NewWSHandler(wsHub, logger, metrics)
	presenceHandler := handler.NewPresenceHandler(wsHub, logger, metrics)
	router := setupRouter(cfg, logger, metrics, health, api, wsHandler, presenceHandler)
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:           router,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
		ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listen", zap.Int("port", cfg.Server.Port))
		errCh <- srv.ListenAndServe()
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			logger.Fatal("server", zap.Error(err))
		}
	case <-sig:
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

func setupRouter(
	cfg *config.Config,
	logger *zap.Logger,
	metrics *observability.Metrics,
	health *handler.HealthHandler,
	api *handler.APIHandler,
	ws *handler.WSHandler,
	presenceHandler *handler.PresenceHandler,
) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(middleware.Timeout(60 * time.Second))
	if cfg.Server.CORS.Enabled {
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins:   cfg.Server.CORS.AllowedOrigins,
			AllowedMethods:   cfg.Server.CORS.AllowedMethods,
			AllowedHeaders:   cfg.Server.CORS.AllowedHeaders,
			ExposedHeaders:   cfg.Server.CORS.ExposedHeaders,
			AllowCredentials: cfg.Server.CORS.AllowCredentials,
			MaxAge:           cfg.Server.CORS.MaxAge,
		}))
	}
	r.Use(observability.LoggingMiddleware(logger))
	r.Use(metrics.Middleware())
	r.Use(observability.TracingMiddleware)

	r.Route("/health", func(sr chi.Router) {
		sr.Get("/live", health.Live)
		sr.Get("/ready", health.Ready)
	})

	r.Handle("/metrics", metrics.Handler())
	r.Route("/ws", func(sr chi.Router) {
		sr.Use(cors.Handler(cors.Options{
			AllowedOrigins: cfg.Server.CORS.AllowedOrigins,
		}))
		sr.Get("/{room}", ws.ServeHTTP)
	})

	r.Route("/api/v1/chat", func(chat chi.Router) {
		chat.Get("/rooms/{room}/history", ws.GetRoomHistory)
		chat.Get("/rooms/{room}/stats", ws.GetRoomStats)
		chat.Get("/presence/users/{id}", presenceHandler.GetUserPresence)
		chat.Get("/presence/rooms/{room}/users", presenceHandler.RoomPresence)
		chat.Get("/presence/users", presenceHandler.GetAllActiveUsers)
	})
	r.Route("/api/v1", func(ar chi.Router) {
		ar.Post("/users", api.CreateUser)
		ar.Get("/users/{id}", api.GetUser)
		ar.Get("/users", api.ListUsers)
	})
	fileServer := http.FileServer(http.Dir("./public"))
	r.Handle("/*", http.StripPrefix("/", fileServer))
	return r
}
