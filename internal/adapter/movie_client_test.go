package adapter

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/domain"
)

func TestHTTPMovieClient_GetMovie(t *testing.T) {
	t.Run("success with optional fields", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"id": 1,
				"title": "Solaris",
				"release_year": 1972,
				"director": "Andrei Tarkovsky",
				"genre": "Sci-Fi",
				"duration_minutes": 167,
				"wikidata_id": "Q125772",
				"ratings": 8.1
			}`))
		}))
		defer srv.Close()

		client := NewHTTPMovieClient(srv.URL)
		movie, err := client.GetMovie(context.Background(), 1)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if movie.ID != 1 || movie.Title != "Solaris" {
			t.Fatalf("unexpected movie: %+v", movie)
		}
	})

	t.Run("not found", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		client := NewHTTPMovieClient(srv.URL)
		if _, err := client.GetMovie(context.Background(), 999); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("got err %v, want ErrNotFound", err)
		}
	})

	t.Run("server error and bad json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/1/info.0.json" {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte("{broken"))
		}))
		defer srv.Close()

		client := NewHTTPMovieClient(srv.URL)
		if _, err := client.GetMovie(context.Background(), 1); err == nil {
			t.Fatal("expected error for 500 status")
		}
		if _, err := client.GetMovie(context.Background(), 2); err == nil {
			t.Fatal("expected error for invalid json")
		}
	})
}
