package adapter

import (
	"context"
	"testing"
	"time"

	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/domain"
	"github.com/redis/go-redis/v9"
)

func TestSearchHelpers(t *testing.T) {
	words := tokenize("Solaris: Andrei Tarkovsky!")
	if len(words) != 3 || words[0] != "solaris" || words[2] != "tarkovsky" {
		t.Fatalf("unexpected tokens: %v", words)
	}

	if got := buildCacheKey("Andrei Tarkovsky"); got != "cache:search:andrei_tarkovsky" {
		t.Fatalf("got key %q, want %q", got, "cache:search:andrei_tarkovsky")
	}

	nums, err := stringsToInts([]string{"1", "2"})
	if err != nil || len(nums) != 2 || nums[1] != 2 {
		t.Fatalf("got nums=%v, err=%v", nums, err)
	}

	if _, err := stringsToInts([]string{"1", "bad"}); err == nil {
		t.Fatal("expected error for non-numeric id")
	}
}

func TestSearchRepository(t *testing.T) {
	client := redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:0",
		MaxRetries:  -1,
		DialTimeout: 20 * time.Millisecond,
	})
	defer client.Close()

	repo := NewSearchRepository(client)
	ctx := context.Background()

	// Пустой запрос отсекается до обращения к Redis
	if ids, err := repo.SearchIDs(ctx, "   "); err != nil || ids != nil {
		t.Fatalf("got (%v, %v), want (nil, nil)", ids, err)
	}

	// Проверка обработки ошибок соединения
	if _, err := repo.SearchIDs(ctx, "Solaris"); err == nil {
		t.Fatal("expected error from SearchIDs")
	}
	if err := repo.BuildIndex(ctx, []domain.Movie{{ID: 1, Title: "Solaris"}}); err == nil {
		t.Fatal("expected error from BuildIndex")
	}
	if err := repo.SetCachedSearch(ctx, "Solaris", nil); err == nil {
		t.Fatal("expected error from SetCachedSearch")
	}
	if _, err := repo.GetCachedSearch(ctx, "Solaris"); err == nil {
		t.Fatal("expected error from GetCachedSearch")
	}
}
