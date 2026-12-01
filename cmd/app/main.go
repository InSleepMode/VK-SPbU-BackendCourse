package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/adapter"
	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/handler"
	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/usecase"
	"github.com/InSleepMode/VK-SPbU-BackendCourse/migrations"
	pb "github.com/InSleepMode/VK-SPbU-BackendCourse/pkg/movieapi"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
	httpSwagger "github.com/swaggo/http-swagger"
	"google.golang.org/grpc"

	_ "github.com/InSleepMode/VK-SPbU-BackendCourse/docs"
)

// @title movie api
// @version 1.0
// @description Go-сервис, который предоставляет HTTP и gRPC API и внутри ходит во внешний фильм-стенд
// @host localhost:8080
// @BasePath /
func main() {

	baseURL := os.Getenv("MOVIE_BASE_URL")
	if baseURL == "" {
		baseURL = "https://homeworksite.site"
	}

	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	grpcAddr := os.Getenv("GRPC_ADDR")
	if grpcAddr == "" {
		grpcAddr = ":50051"
	}

	ctx := context.Background()

	//создаем пул на приложение
	databaseURL := os.Getenv("DATABASE_URL")
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		log.Fatal(err)
	}

	// Накатываем встроенные SQL-миграции до первого запроса.
	// Goose работает через database/sql, поэтому адаптируем пул pgx.
	migrationDB := stdlib.OpenDBFromPool(pool)
	defer migrationDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, migrationDB, migrations.Files)
	if err != nil {
		log.Fatalf("create goose: %v", err)
	}
	// Up применяет только новые миграции, записывая версии в goose_db_version.
	if _, err := provider.Up(ctx); err != nil {
		log.Fatalf("use migrations: %v", err)
	}

	repo := adapter.NewMovieRepository(pool) //сначала репозиторий
	movieClient := adapter.NewHTTPMovieClient(baseURL)

	redisDatabaseURL := os.Getenv("REDIS_ADDR")
	if redisDatabaseURL == "" {
		redisDatabaseURL = "localhost:6379"
	}

	rdb := redis.NewClient(&redis.Options{Addr: redisDatabaseURL})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("failed to connect to RedisDB: %v", err)

	}
	defer rdb.Close()

	searchRepo := adapter.NewSearchRepository(rdb)
	movieUC := usecase.NewMovieUseCase(repo, searchRepo) //теперь ходим в бд, а не во внешний стенд
	httpSrv := handler.NewHTTPServer(movieUC)
	grpcSrv := handler.NewGRPCServer(movieUC)

	go func() {
		if err := movieUC.WarmUpIndex(ctx); err != nil {
			log.Printf("failed to warm up search index: %v", err)
		}

		if err := movieUC.SyncMovies(ctx, movieClient); err != nil {
			log.Printf("failed to sync movies: %v", err)
			return
		}

		if err := movieUC.WarmUpIndex(ctx); err != nil {
			log.Printf("failed to warm up search index: %v", err)
		}
	}()

	go func() {
		lis, err := net.Listen("tcp", grpcAddr)
		if err != nil {
			log.Fatalf("failed to listen grpc: %v", err)
		}

		grpcServer := grpc.NewServer()
		pb.RegisterMovieServiceServer(grpcServer, grpcSrv)

		log.Printf("Starting gRPC server on %s", grpcAddr)
		if err := grpcServer.Serve(lis); err != nil {
			//log.Fatalf("failed to serve grpc: %v", err)
			log.Printf("failed to serve grpc: %v", err)
		}
	}()

	mux := http.NewServeMux()
	httpSrv.RegisterRoutes(mux)

	//handler for swagger
	mux.Handle("/swagger/", httpSwagger.WrapHandler)

	log.Printf("Starting HTTP server on %s", httpAddr)
	if err := http.ListenAndServe(httpAddr, mux); err != nil {
		log.Fatalf("server failed to start: %v", err)
	}
}
