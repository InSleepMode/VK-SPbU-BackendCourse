package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/domain"
	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/usecase"
)

type mockMovieUseCase struct {
	searchMoviesFunc func(ctx context.Context, query string) ([]domain.Movie, error)
	getLastMovieFunc func(ctx context.Context) (domain.Movie, error)
	loadMoviesFunc   func(ctx context.Context, from, to int) ([]domain.Movie, error)
	warmUpIndexFunc  func(ctx context.Context) error
	syncMoviesFunc   func(ctx context.Context, client usecase.MovieClient) error
}

func (m *mockMovieUseCase) SearchMovies(ctx context.Context, query string) ([]domain.Movie, error) {
	if m.searchMoviesFunc != nil {
		return m.searchMoviesFunc(ctx, query)
	}
	return nil, nil
}

func (m *mockMovieUseCase) GetLastMovie(ctx context.Context) (domain.Movie, error) {
	if m.getLastMovieFunc != nil {
		return m.getLastMovieFunc(ctx)
	}
	return domain.Movie{}, nil
}

func (m *mockMovieUseCase) LoadMovies(ctx context.Context, from, to int) ([]domain.Movie, error) {
	if m.loadMoviesFunc != nil {
		return m.loadMoviesFunc(ctx, from, to)
	}
	return nil, nil
}

func (m *mockMovieUseCase) WarmUpIndex(ctx context.Context) error {
	if m.warmUpIndexFunc != nil {
		return m.warmUpIndexFunc(ctx)
	}
	return nil
}

func (m *mockMovieUseCase) SyncMovies(ctx context.Context, client usecase.MovieClient) error {
	if m.syncMoviesFunc != nil {
		return m.syncMoviesFunc(ctx, client)
	}
	return nil
}

func TestHTTPServer_HandleIndex(t *testing.T) {
	//создаем сервер с моком
	srv := NewHTTPServer(&mockMovieUseCase{})
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rec.Code, http.StatusOK)
	}

	if !strings.Contains(rec.Body.String(), "/ui/search") {
		t.Errorf("response body does not contain form action /ui/search")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusNotFound {
		t.Errorf("got status %d, want %d", rec2.Code, http.StatusNotFound)
	}

}

func TestHTTPServer_HandleUISearch(t *testing.T) {
	tests := []struct {
		name       string
		targetURL  string
		mockMovies []domain.Movie
		mockErr    error
		wantStatus int
		wantBody   string
	}{
		{
			name:       "empty query",
			targetURL:  "/ui/search?q=",
			wantStatus: http.StatusBadRequest,
			wantBody:   "Empty search query",
		},
		{
			name:       "usecase error",
			targetURL:  "/ui/search?q=Matrix",
			mockErr:    errors.New("db error"),
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "success",
			targetURL:  "/ui/search?q=Matrix",
			mockMovies: []domain.Movie{{Title: "Matrix"}},
			wantStatus: http.StatusOK,
			wantBody:   "Matrix",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := &mockMovieUseCase{
				searchMoviesFunc: func(ctx context.Context, query string) ([]domain.Movie, error) {
					return tc.mockMovies, tc.mockErr
				},
			}
			//создаем сервер с моком
			srv := NewHTTPServer(uc)
			mux := http.NewServeMux()
			srv.RegisterRoutes(mux)

			//фейковый запрос
			req := httptest.NewRequest(http.MethodGet, tc.targetURL, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("got status %d, want %d", rec.Code, tc.wantStatus)
			}

			if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("got body %q, want substring %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestHTTPServer_JSONHandlers(t *testing.T) {
	tests := []struct {
		name       string
		targetURL  string
		mockMovie  domain.Movie
		mockMovies []domain.Movie
		mockErr    error
		wantStatus int
		wantBody   string
	}{
		{
			name:       "usecase error",
			targetURL:  "/last-movie",
			mockErr:    errors.New("db error"),
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "success",
			targetURL:  "/last-movie",
			mockMovie:  domain.Movie{Title: "Inception"},
			wantStatus: http.StatusOK,
			wantBody:   "Inception",
		},
		{
			name:       "empty query",
			targetURL:  "/search?q=",
			wantStatus: http.StatusBadRequest,
			wantBody:   "Empty search query",
		},
		{
			name:       "usecase error",
			targetURL:  "/search?q=Matrix",
			mockErr:    errors.New("db error"),
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "success",
			targetURL:  "/search?q=Matrix",
			mockMovies: []domain.Movie{{Title: "Matrix"}},
			wantStatus: http.StatusOK,
			wantBody:   "Matrix",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := &mockMovieUseCase{
				searchMoviesFunc: func(ctx context.Context, query string) ([]domain.Movie, error) {
					return tc.mockMovies, tc.mockErr
				},
				getLastMovieFunc: func(ctx context.Context) (domain.Movie, error) {
					return tc.mockMovie, tc.mockErr
				},
				loadMoviesFunc: func(ctx context.Context, from, to int) ([]domain.Movie, error) {
					return tc.mockMovies, tc.mockErr
				},
			}
			//создаем сервер с моком
			srv := NewHTTPServer(uc)
			mux := http.NewServeMux()
			srv.RegisterRoutes(mux)

			//фейковый запрос
			req := httptest.NewRequest(http.MethodGet, tc.targetURL, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("got status %d, want %d", rec.Code, tc.wantStatus)
			}

			if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("got body %q, want substring %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestHTTPServer_HandleLoadMovies(t *testing.T) {
	tests := []struct {
		name       string
		targetURL  string
		mockMovie  domain.Movie
		mockMovies []domain.Movie
		mockErr    error
		wantStatus int
		wantBody   string
	}{
		{
			name:       "load-movies invalid-from",
			targetURL:  "/load-movies?from=abc&to=5",
			wantStatus: http.StatusBadRequest,
			wantBody:   "invalid from",
		},
		{
			name:       "load-movies invalid-to",
			targetURL:  "/load-movies?from=1&to=abc",
			wantStatus: http.StatusBadRequest,
			wantBody:   "invalid to",
		},
		{
			name:       "load-movies invalid-range",
			targetURL:  "/load-movies?from=5&to=1",
			wantStatus: http.StatusBadRequest,
			wantBody:   "invalid range",
		},
		{
			name:       "usecase error",
			targetURL:  "/load-movies?from=1&to=5",
			mockErr:    errors.New("db error"),
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "success",
			targetURL:  "/load-movies?from=1&to=5",
			mockMovies: []domain.Movie{{Title: "Batman"}},
			wantStatus: http.StatusOK,
			wantBody:   "Batman",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := &mockMovieUseCase{
				searchMoviesFunc: func(ctx context.Context, query string) ([]domain.Movie, error) {
					return tc.mockMovies, tc.mockErr
				},
				getLastMovieFunc: func(ctx context.Context) (domain.Movie, error) {
					return tc.mockMovie, tc.mockErr
				},
				loadMoviesFunc: func(ctx context.Context, from, to int) ([]domain.Movie, error) {
					return tc.mockMovies, tc.mockErr
				},
			}
			//создаем сервер с моком
			srv := NewHTTPServer(uc)
			mux := http.NewServeMux()
			srv.RegisterRoutes(mux)

			//фейковый запрос
			req := httptest.NewRequest(http.MethodGet, tc.targetURL, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("got status %d, want %d", rec.Code, tc.wantStatus)
			}

			if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("got body %q, want substring %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}
