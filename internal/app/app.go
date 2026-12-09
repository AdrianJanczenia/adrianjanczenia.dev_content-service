package app

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	apiCVCodes "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/logic/api"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/api/proto/v1"
	handlerCreateCVCode "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/create_cv_code"
	handlerDeactivateCVCode "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/deactivate_cv_code"
	handlerDownloadCV "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/download_cv"
	handlerGetContent "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/get_content"
	handlerGetCvToken "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/get_cv_token"
	handlerListCVCodeEvents "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/list_cv_code_events"
	handlerListCVCodes "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/handler/list_cv_codes"
	middlewareAdminAPI "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/middleware/admin_api"
	processCVCodes "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes"
	taskCVCodes "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes/task"
	processDownloadCv "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/download_cv"
	taskDownloadCv "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/download_cv/task"
	processGetContent "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/get_content"
	processGetCvToken "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/get_cv_token"
	taskGetCvToken "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/get_cv_token/task"
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/registry"
	servicePostgres "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/service/postgres"
	serviceRabbitmq "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/service/rabbitmq"
	serviceRedis "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/service/redis"
)

type App struct {
	grpcServer   *grpc.Server
	httpServer   *http.Server
	rabbitBroker *serviceRabbitmq.Broker
	redisClient  *serviceRedis.Client
	postgres     *pgxpool.Pool
	codes        *servicePostgres.CVCodes
	grpcPort     string
}

func Build(cfg *registry.Config) (*App, error) {
	if cfg == nil || cfg.Infrastructure.Retry.MaxAttempts < 1 || cfg.Infrastructure.Retry.DelaySeconds < 0 || cfg.Cv.TokenTTL <= 0 || len(cfg.Cv.Files) == 0 || cfg.Server.HTTPPort == "" || cfg.Server.GRPCPort == "" || cfg.Redis.URL == "" || cfg.RabbitMQ.URL == "" || cfg.RabbitMQ.Topology.Queues["cv_requests"].Name == "" || cfg.Postgres.Host == "" || cfg.Postgres.Port == 0 || cfg.Postgres.Database == "" || cfg.Postgres.User == "" || cfg.Postgres.Password == "" || len(cfg.AdminAPI.Token) < 32 {
		return nil, fmt.Errorf("invalid content-service configuration")
	}

	prepareCodeTask, err := taskCVCodes.NewPrepareCodeTask(cfg.Cv.CodeHashKey)
	if err != nil {
		return nil, err
	}

	pgCtx, pgCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer pgCancel()

	pool, err := servicePostgres.NewClient(pgCtx, servicePostgres.Config{
		Host: cfg.Postgres.Host, Port: cfg.Postgres.Port, Database: cfg.Postgres.Database,
		User: cfg.Postgres.User, Password: cfg.Postgres.Password, SSLMode: cfg.Postgres.SSLMode,
	})
	if err != nil {
		return nil, err
	}

	if err := servicePostgres.Migrate(pgCtx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	cleanupPostgres := true

	defer func() {
		if cleanupPostgres {
			pool.Close()
		}
	}()

	maxRetries := cfg.Infrastructure.Retry.MaxAttempts
	retryDelay := cfg.Infrastructure.Retry.DelaySeconds

	var redisClient *serviceRedis.Client
	for i := range maxRetries {
		redisClient, err = serviceRedis.NewClient(cfg.Redis.URL)
		if err == nil {
			pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err = redisClient.Ping(pingCtx)
			cancel()
			if err == nil {
				log.Println("INFO: successfully connected to Redis")
				break
			}
			_ = redisClient.Close()
		}
		if i+1 < maxRetries {
			log.Printf("INFO: could not connect to Redis, retrying in %v... (%d/%d)", retryDelay, i+1, maxRetries)
			time.Sleep(retryDelay)
		}
	}
	if err != nil {
		return nil, err
	}

	cleanupRedis := true

	defer func() {
		if cleanupRedis {
			_ = redisClient.Close()
		}
	}()

	var rabbitBroker *serviceRabbitmq.Broker
	for i := range maxRetries {
		if rabbitBroker, err = serviceRabbitmq.NewBroker(cfg.RabbitMQ.URL); err == nil {
			log.Println("INFO: successfully connected to RabbitMQ")
			break
		}
		if i+1 < maxRetries {
			log.Printf("INFO: could not connect to RabbitMQ, retrying in %v... (%d/%d)", retryDelay, i+1, maxRetries)
			time.Sleep(retryDelay)
		}
	}
	if err != nil {
		return nil, err
	}

	cleanupRabbit := true

	defer func() {
		if cleanupRabbit {
			_ = rabbitBroker.Shutdown()
		}
	}()

	if err := rabbitBroker.DeclareTopology(cfg.RabbitMQ.Topology); err != nil {
		return nil, err
	}

	getContentProcess, err := processGetContent.NewProcess(cfg.Content.Files, cfg.Content.DefaultLang)
	if err != nil {
		return nil, err
	}

	codes := servicePostgres.NewCVCodes(pool)
	reserveGrantTask, err := taskGetCvToken.NewReserveGrantTask(codes, cfg.Cv.CodeHashKey, cfg.Cv.TokenTTL)
	if err != nil {
		return nil, err
	}
	redeemTokenTask, err := taskDownloadCv.NewRedeemTokenTask(codes, cfg.Cv.CodeHashKey)
	if err != nil {
		return nil, err
	}
	getCvTokenProcess := processGetCvToken.NewProcess(
		taskGetCvToken.NewValidateRequestTask(cfg.Cv.Files),
		taskGetCvToken.NewFindCodeTask(codes, prepareCodeTask),
		taskGetCvToken.NewIssueTokenTask(redisClient, taskGetCvToken.NewCreateTokenTask(), cfg.Cv.TokenTTL),
		reserveGrantTask,
	)
	downloadCvProcess := processDownloadCv.NewProcess(
		taskDownloadCv.NewOpenFileTask(cfg.Cv.Files),
		redeemTokenTask,
	)

	validateID := taskCVCodes.NewValidateIDTask()
	validatePage := taskCVCodes.NewValidatePageTask()
	createCodeProcess := processCVCodes.NewCreateProcess(
		taskCVCodes.NewValidateCreateTask(time.Now), prepareCodeTask,
		taskCVCodes.NewCreateCodeTask(codes),
	)
	listCodesProcess := processCVCodes.NewListProcess(validatePage, taskCVCodes.NewValidateStatusTask(), taskCVCodes.NewListCodesTask(codes))
	deactivateCodeProcess := processCVCodes.NewDeactivateProcess(validateID, taskCVCodes.NewDeactivateCodeTask(codes))
	listEventsProcess := processCVCodes.NewEventsProcess(validateID, validatePage,
		taskCVCodes.NewListEventsTask(codes), taskCVCodes.NewCountEventsTask(codes))
	adminAPI := middlewareAdminAPI.NewMiddleware(cfg.AdminAPI.Token)

	getContentHandler := handlerGetContent.NewHandler(getContentProcess)
	downloadCvHandler := handlerDownloadCV.NewHandler(downloadCvProcess)
	getCvTokenHandler := handlerGetCvToken.NewHandler(getCvTokenProcess)

	consumerCount := cfg.RabbitMQ.Consumers.DefaultCount
	if consumerCount <= 0 {
		consumerCount = 1
	}

	rabbitBroker.RegisterConsumer(cfg.RabbitMQ.Topology.Queues["cv_requests"].Name, consumerCount, getCvTokenHandler.Handle)

	grpcServer := grpc.NewServer()
	contentv1.RegisterContentServiceServer(grpcServer, getContentHandler)

	mux := http.NewServeMux()
	mux.HandleFunc("/download/cv", downloadCvHandler.Handle)
	mux.Handle("POST /internal/cv-codes", adminAPI.Require(http.HandlerFunc(handlerCreateCVCode.NewHandler(createCodeProcess).Handle)))
	mux.Handle("GET /internal/cv-codes", adminAPI.Require(http.HandlerFunc(handlerListCVCodes.NewHandler(listCodesProcess).Handle)))
	mux.Handle("POST /internal/cv-codes/{id}/deactivate", adminAPI.Require(http.HandlerFunc(handlerDeactivateCVCode.NewHandler(deactivateCodeProcess).Handle)))
	mux.Handle("GET /internal/cv-codes/{id}/events", adminAPI.Require(http.HandlerFunc(handlerListCVCodeEvents.NewHandler(listEventsProcess).Handle)))
	methodNotAllowed := func(allowed string) http.Handler {
		return adminAPI.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", allowed)
			apiCVCodes.Write(w, http.StatusMethodNotAllowed, nil,
				&apiCVCodes.APIError{Code: "method_not_allowed", Message: "Method not allowed."})
		}))
	}
	mux.Handle("/internal/cv-codes", methodNotAllowed("GET, POST"))
	mux.Handle("/internal/cv-codes/{id}/deactivate", methodNotAllowed("POST"))
	mux.Handle("/internal/cv-codes/{id}/events", methodNotAllowed("GET"))
	mux.Handle("/internal/", adminAPI.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiCVCodes.Write(w, http.StatusNotFound, nil,
			&apiCVCodes.APIError{Code: "not_found", Message: "Endpoint not found."})
	})))

	httpServer := &http.Server{
		Addr: ":" + cfg.Server.HTTPPort,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			r.URL.Path = strings.TrimSuffix(r.URL.Path, "/")
			mux.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	cleanupRedis, cleanupRabbit, cleanupPostgres = false, false, false

	return &App{
		grpcServer:   grpcServer,
		httpServer:   httpServer,
		rabbitBroker: rabbitBroker,
		redisClient:  redisClient,
		postgres:     pool,
		codes:        codes,
		grpcPort:     cfg.Server.GRPCPort,
	}, nil
}

func (a *App) RunGrantExpiry(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			expireCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := a.codes.ExpirePending(expireCtx); err != nil && ctx.Err() == nil {
				log.Printf("ERROR: expire CV reservations: %v", err)
			}
			cancel()
		}
	}
}

func (a *App) RunGRPC() error {
	lis, err := net.Listen("tcp", ":"+a.grpcPort)
	if err != nil {
		return err
	}
	log.Printf("INFO: gRPC server listening on %s", lis.Addr().String())

	return a.grpcServer.Serve(lis)
}

func (a *App) RunHTTP() error {
	log.Printf("INFO: HTTP server listening on %s", a.httpServer.Addr)

	return a.httpServer.ListenAndServe()
}

func (a *App) RunRabbitMQConsumers(ctx context.Context) error {
	log.Println("INFO: starting RabbitMQ consumers")

	return a.rabbitBroker.Start(ctx)
}

func (a *App) Shutdown(ctx context.Context) {
	log.Println("INFO: shutting down servers...")

	stopped := make(chan struct{})
	go func() {
		a.grpcServer.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-ctx.Done():
		a.grpcServer.Stop()
	}
	_ = a.httpServer.Shutdown(ctx)
	_ = a.rabbitBroker.Shutdown()
	_ = a.redisClient.Close()
	a.postgres.Close()
}
