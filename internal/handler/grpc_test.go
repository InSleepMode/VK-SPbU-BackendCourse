package handler

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/domain"
	pb "github.com/InSleepMode/VK-SPbU-BackendCourse/pkg/movieapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func TestGRPCServer(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}

	var getLastErr, loadErr error
	uc := &mockMovieUseCase{
		getLastMovieFunc: func(ctx context.Context) (domain.Movie, error) {
			if getLastErr != nil {
				return domain.Movie{}, getLastErr
			}
			return domain.Movie{ID: 42}, nil
		},
		loadMoviesFunc: func(ctx context.Context, from, to int) ([]domain.Movie, error) {
			if loadErr != nil {
				return nil, loadErr
			}
			return []domain.Movie{{ID: 1}, {ID: 2}}, nil
		},
	}

	srv := grpc.NewServer()
	pb.RegisterMovieServiceServer(srv, NewGRPCServer(uc))
	go func() {
		_ = srv.Serve(lis)
	}()
	defer srv.Stop()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewMovieServiceClient(conn)
	ctx := context.Background()

	// GetLastMovie: успех и ошибка юзкейса
	movieResp, err := client.GetLastMovie(ctx, &pb.GetLastMovieRequest{})
	if err != nil || movieResp.GetId() != 42 {
		t.Fatalf("GetLastMovie got (%v, %v), want id=42", movieResp, err)
	}

	getLastErr = errors.New("db error")
	if _, err := client.GetLastMovie(ctx, &pb.GetLastMovieRequest{}); err == nil {
		t.Fatal("expected error from GetLastMovie, got nil")
	}

	// LoadMovies: невалидный диапазон, ошибка юзкейса и успешный ответ
	if _, err := client.LoadMovies(ctx, &pb.LoadMoviesRequest{From: 5, To: 1}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got code %v, want InvalidArgument", status.Code(err))
	}

	loadErr = errors.New("db error")
	if _, err := client.LoadMovies(ctx, &pb.LoadMoviesRequest{From: 1, To: 2}); err == nil {
		t.Fatal("expected error from LoadMovies, got nil")
	}

	loadErr = nil
	loadResp, err := client.LoadMovies(ctx, &pb.LoadMoviesRequest{From: 1, To: 2})
	if err != nil || len(loadResp.GetMovies()) != 2 {
		t.Fatalf("LoadMovies got (%v, %v), want 2 movies", loadResp, err)
	}
}
