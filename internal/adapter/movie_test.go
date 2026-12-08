package adapter

import (
	"context"
	"testing"
	"time"

	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMovieRepository(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://test:test@127.0.0.1:1/test?sslmode=disable")
	if err != nil {
		t.Fatalf("failed to create pool: %v", err)
	}
	defer pool.Close()

	repo := NewMovieRepository(pool)

	// Пустой список ID возвращается сразу без запроса в БД
	movies, err := repo.GetMoviesByIDs(context.Background(), nil)
	if err != nil || len(movies) != 0 {
		t.Fatalf("got movies=%v, err=%v; want empty slice", movies, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	if _, err := repo.GetMovie(ctx, 1); err == nil {
		t.Error("expected error from GetMovie")
	}
	if _, err := repo.GetMaxID(ctx); err == nil {
		t.Error("expected error from GetMaxID")
	}
	if err := repo.SaveMovie(ctx, domain.Movie{ID: 1, Title: "Solaris"}); err == nil {
		t.Error("expected error from SaveMovie")
	}
	if _, err := repo.GetMoviesByIDs(ctx, []int{1}); err == nil {
		t.Error("expected error from GetMoviesByIDs")
	}
	if _, err := repo.GetAllMovies(ctx); err == nil {
		t.Error("expected error from GetAllMovies")
	}
}
