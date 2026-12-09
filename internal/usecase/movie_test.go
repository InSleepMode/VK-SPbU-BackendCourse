package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/domain"
)

type mockMovieClient struct {
	getMovieFunc func(ctx context.Context, id int) (domain.Movie, error)
}

func (m *mockMovieClient) GetMovie(ctx context.Context, id int) (domain.Movie, error) {
	if m.getMovieFunc != nil {
		return m.getMovieFunc(ctx, id)
	}
	return domain.Movie{}, nil
}

type mockMovieProvider struct {
	getMovieFunc       func(ctx context.Context, id int) (domain.Movie, error)
	getAllMoviesFunc   func(ctx context.Context) ([]domain.Movie, error)
	getMoviesByIDsFunc func(ctx context.Context, ids []int) ([]domain.Movie, error)
	saveMovieFunc      func(ctx context.Context, movie domain.Movie) error
}

func (m *mockMovieProvider) GetMovie(ctx context.Context, id int) (domain.Movie, error) {
	if m.getMovieFunc != nil {
		return m.getMovieFunc(ctx, id)
	}
	return domain.Movie{}, nil
}

func (m *mockMovieProvider) GetAllMovies(ctx context.Context) ([]domain.Movie, error) {
	if m.getAllMoviesFunc != nil {
		return m.getAllMoviesFunc(ctx)
	}
	return nil, nil
}

func (m *mockMovieProvider) GetMoviesByIDs(ctx context.Context, ids []int) ([]domain.Movie, error) {
	if m.getMoviesByIDsFunc != nil {
		return m.getMoviesByIDsFunc(ctx, ids)
	}
	return nil, nil
}

func (m *mockMovieProvider) SaveMovie(ctx context.Context, movie domain.Movie) error {
	if m.saveMovieFunc != nil {
		return m.saveMovieFunc(ctx, movie)
	}
	return nil
}

type mockSearchProvider struct {
	buildIndexFunc      func(ctx context.Context, movies []domain.Movie) error
	searchIDsFunc       func(ctx context.Context, query string) ([]int, error)
	setCachedSearchFunc func(ctx context.Context, query string, movies []domain.Movie) error
	getCachedSearchFunc func(ctx context.Context, query string) ([]domain.Movie, error)
}

func (m *mockSearchProvider) BuildIndex(ctx context.Context, movies []domain.Movie) error {
	if m.buildIndexFunc != nil {
		return m.buildIndexFunc(ctx, movies)
	}
	return nil
}

func (m *mockSearchProvider) SearchIDs(ctx context.Context, query string) ([]int, error) {
	if m.searchIDsFunc != nil {
		return m.searchIDsFunc(ctx, query)
	}
	return nil, nil
}

func (m *mockSearchProvider) SetCachedSearch(ctx context.Context, query string, movies []domain.Movie) error {
	if m.setCachedSearchFunc != nil {
		return m.setCachedSearchFunc(ctx, query, movies)
	}
	return nil
}

func (m *mockSearchProvider) GetCachedSearch(ctx context.Context, query string) ([]domain.Movie, error) {
	if m.getCachedSearchFunc != nil {
		return m.getCachedSearchFunc(ctx, query)
	}
	return nil, nil
}

func TestMovieUseCase_WarmUpIndex(t *testing.T) {
	t.Run("db error", func(t *testing.T) {
		mp := &mockMovieProvider{
			getAllMoviesFunc: func(ctx context.Context) ([]domain.Movie, error) {
				return nil, errors.New("db error")
			},
		}
		uc := NewMovieUseCase(mp, &mockSearchProvider{})

		if err := uc.WarmUpIndex(context.Background()); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("success", func(t *testing.T) {
		var indexed []domain.Movie
		mp := &mockMovieProvider{
			getAllMoviesFunc: func(ctx context.Context) ([]domain.Movie, error) {
				return []domain.Movie{{ID: 1, Title: "Matrix"}}, nil
			},
		}
		sp := &mockSearchProvider{
			buildIndexFunc: func(ctx context.Context, movies []domain.Movie) error {
				indexed = movies
				return nil
			},
		}
		uc := NewMovieUseCase(mp, sp)

		if err := uc.WarmUpIndex(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(indexed) != 1 || indexed[0].Title != "Matrix" {
			t.Fatalf("unexpected indexed movies: %+v", indexed)
		}
	})
}

func TestMovieUseCase_SyncMovies(t *testing.T) {
	t.Run("stops on ErrNotFound", func(t *testing.T) {
		saved := 0
		client := &mockMovieClient{
			getMovieFunc: func(ctx context.Context, id int) (domain.Movie, error) {
				if id > 3 {
					return domain.Movie{}, domain.ErrNotFound
				}
				return domain.Movie{ID: id, Title: "Movie"}, nil
			},
		}
		mp := &mockMovieProvider{
			saveMovieFunc: func(ctx context.Context, movie domain.Movie) error {
				saved++
				return nil
			},
		}
		uc := NewMovieUseCase(mp, &mockSearchProvider{})

		if err := uc.SyncMovies(context.Background(), client); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if saved != 3 {
			t.Fatalf("saved %d movies, want 3", saved)
		}
	})

	t.Run("client error", func(t *testing.T) {
		client := &mockMovieClient{
			getMovieFunc: func(ctx context.Context, id int) (domain.Movie, error) {
				return domain.Movie{}, errors.New("api error")
			},
		}
		uc := NewMovieUseCase(&mockMovieProvider{}, &mockSearchProvider{})

		if err := uc.SyncMovies(context.Background(), client); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("save error", func(t *testing.T) {
		client := &mockMovieClient{
			getMovieFunc: func(ctx context.Context, id int) (domain.Movie, error) {
				return domain.Movie{ID: id}, nil
			},
		}
		mp := &mockMovieProvider{
			saveMovieFunc: func(ctx context.Context, movie domain.Movie) error {
				return errors.New("db error")
			},
		}
		uc := NewMovieUseCase(mp, &mockSearchProvider{})

		if err := uc.SyncMovies(context.Background(), client); err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestMovieUseCase_LoadMovies(t *testing.T) {
	tests := []struct {
		name      string
		from, to  int
		mockErr   error
		wantCount int
		wantErr   bool
	}{
		{name: "invalid from", from: 0, to: 5, wantErr: true},
		{name: "from greater than to", from: 5, to: 1, wantErr: true},
		{name: "db error", from: 1, to: 3, mockErr: errors.New("db error"), wantErr: true},
		{name: "skips missing id", from: 1, to: 3, wantCount: 2},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mp := &mockMovieProvider{
				getMovieFunc: func(ctx context.Context, id int) (domain.Movie, error) {
					if tc.mockErr != nil {
						return domain.Movie{}, tc.mockErr
					}
					if id == 2 {
						return domain.Movie{}, domain.ErrNotFound
					}
					return domain.Movie{ID: id}, nil
				},
			}
			uc := NewMovieUseCase(mp, &mockSearchProvider{})

			movies, err := uc.LoadMovies(context.Background(), tc.from, tc.to)
			if (err != nil) != tc.wantErr {
				t.Fatalf("got err=%v, wantErr=%v", err, tc.wantErr)
			}
			if !tc.wantErr && len(movies) != tc.wantCount {
				t.Fatalf("got %d movies, want %d", len(movies), tc.wantCount)
			}
		})
	}
}

func TestMovieUseCase_GetLastMovie(t *testing.T) {
	t.Run("finds last existing id", func(t *testing.T) {
		mp := &mockMovieProvider{
			getMovieFunc: func(ctx context.Context, id int) (domain.Movie, error) {
				if id >= 1 && id <= 5 {
					return domain.Movie{ID: id}, nil
				}
				return domain.Movie{}, domain.ErrNotFound
			},
		}
		uc := NewMovieUseCase(mp, &mockSearchProvider{})

		movie, err := uc.GetLastMovie(context.Background())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if movie.ID != 5 {
			t.Fatalf("got ID %d, want 5", movie.ID)
		}
	})

	t.Run("db error", func(t *testing.T) {
		mp := &mockMovieProvider{
			getMovieFunc: func(ctx context.Context, id int) (domain.Movie, error) {
				return domain.Movie{}, errors.New("db error")
			},
		}
		uc := NewMovieUseCase(mp, &mockSearchProvider{})

		if _, err := uc.GetLastMovie(context.Background()); err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestMovieUseCase_SearchMovies(t *testing.T) {
	t.Run("empty query", func(t *testing.T) {
		uc := NewMovieUseCase(&mockMovieProvider{}, &mockSearchProvider{})
		if _, err := uc.SearchMovies(context.Background(), "   "); err == nil {
			t.Fatal("expected error for empty query")
		}
	})

	t.Run("cache hit", func(t *testing.T) {
		sp := &mockSearchProvider{
			getCachedSearchFunc: func(ctx context.Context, query string) ([]domain.Movie, error) {
				return []domain.Movie{{ID: 1, Title: "Solaris"}}, nil
			},
		}
		uc := NewMovieUseCase(&mockMovieProvider{}, sp)

		movies, err := uc.SearchMovies(context.Background(), "Solaris")
		if err != nil || len(movies) != 1 || movies[0].Title != "Solaris" {
			t.Fatalf("unexpected result: movies=%+v, err=%v", movies, err)
		}
	})

	t.Run("cache error", func(t *testing.T) {
		sp := &mockSearchProvider{
			getCachedSearchFunc: func(ctx context.Context, query string) ([]domain.Movie, error) {
				return nil, errors.New("redis error")
			},
		}
		uc := NewMovieUseCase(&mockMovieProvider{}, sp)

		if _, err := uc.SearchMovies(context.Background(), "Solaris"); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("no matches found", func(t *testing.T) {
		uc := NewMovieUseCase(&mockMovieProvider{}, &mockSearchProvider{})

		movies, err := uc.SearchMovies(context.Background(), "Unknown")
		if err != nil || len(movies) != 0 {
			t.Fatalf("got movies=%+v, err=%v; want empty slice", movies, err)
		}
	})

	t.Run("cache miss loads from db and caches", func(t *testing.T) {
		var cached []domain.Movie
		sp := &mockSearchProvider{
			searchIDsFunc: func(ctx context.Context, query string) ([]int, error) {
				return []int{1}, nil
			},
			setCachedSearchFunc: func(ctx context.Context, query string, movies []domain.Movie) error {
				cached = movies
				return nil
			},
		}
		mp := &mockMovieProvider{
			getMoviesByIDsFunc: func(ctx context.Context, ids []int) ([]domain.Movie, error) {
				return []domain.Movie{{ID: 1, Title: "Solaris"}}, nil
			},
		}
		uc := NewMovieUseCase(mp, sp)

		movies, err := uc.SearchMovies(context.Background(), "Solaris")
		if err != nil || len(movies) != 1 || len(cached) != 1 {
			t.Fatalf("unexpected result: movies=%+v, cached=%+v, err=%v", movies, cached, err)
		}
	})
}
