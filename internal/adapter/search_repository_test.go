package adapter

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/InSleepMode/VK-SPbU-BackendCourse/internal/domain"
	"github.com/redis/go-redis/v9"
)

type fakeRedisServer struct {
	ln   net.Listener
	mu   sync.Mutex
	sets map[string]map[string]struct{}
	kv   map[string]string
}

func startFakeRedis(t *testing.T) *fakeRedisServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &fakeRedisServer{
		ln:   ln,
		sets: make(map[string]map[string]struct{}),
		kv:   make(map[string]string),
	}
	t.Cleanup(func() {
		_ = ln.Close()
	})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.handleConn(conn)
		}
	}()
	return s
}

func readRESPCommand(r *bufio.Reader) ([]string, error) {
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		if line[0] != '*' {
			return strings.Fields(line), nil
		}
		count, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, err
		}
		args := make([]string, 0, count)
		for i := 0; i < count; i++ {
			hdr, err := r.ReadString('\n')
			if err != nil {
				return nil, err
			}
			hdr = strings.TrimRight(hdr, "\r\n")
			if len(hdr) == 0 || hdr[0] != '$' {
				return nil, fmt.Errorf("unexpected bulk header: %q", hdr)
			}
			n, err := strconv.Atoi(hdr[1:])
			if err != nil {
				return nil, err
			}
			buf := make([]byte, n+2)
			if _, err := io.ReadFull(r, buf); err != nil {
				return nil, err
			}
			args = append(args, string(buf[:n]))
		}
		return args, nil
	}
}

func (s *fakeRedisServer) handleConn(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	for {
		args, err := readRESPCommand(r)
		if err != nil || len(args) == 0 {
			return
		}
		cmd := strings.ToUpper(args[0])
		switch cmd {
		case "HELLO":
			_, _ = fmt.Fprint(conn, "-ERR unknown command 'HELLO'\r\n")
		case "CLIENT":
			_, _ = fmt.Fprint(conn, "+OK\r\n")
		case "PING":
			_, _ = fmt.Fprint(conn, "+PONG\r\n")
		case "QUIT":
			_, _ = fmt.Fprint(conn, "+OK\r\n")
			return
		case "SCAN":
			pattern := ""
			for i := 2; i < len(args)-1; i++ {
				if strings.EqualFold(args[i], "MATCH") {
					pattern = args[i+1]
					break
				}
			}
			prefix := strings.TrimSuffix(pattern, "*")
			s.mu.Lock()
			seen := make(map[string]struct{})
			for k := range s.sets {
				if strings.HasPrefix(k, prefix) {
					seen[k] = struct{}{}
				}
			}
			for k := range s.kv {
				if strings.HasPrefix(k, prefix) {
					seen[k] = struct{}{}
				}
			}
			s.mu.Unlock()

			var sb strings.Builder
			fmt.Fprintf(&sb, "*2\r\n$1\r\n0\r\n*%d\r\n", len(seen))
			for k := range seen {
				fmt.Fprintf(&sb, "$%d\r\n%s\r\n", len(k), k)
			}
			_, _ = fmt.Fprint(conn, sb.String())
		case "DEL":
			s.mu.Lock()
			deleted := 0
			for _, k := range args[1:] {
				if _, ok := s.sets[k]; ok {
					delete(s.sets, k)
					deleted++
				}
				if _, ok := s.kv[k]; ok {
					delete(s.kv, k)
					deleted++
				}
			}
			s.mu.Unlock()
			_, _ = fmt.Fprintf(conn, ":%d\r\n", deleted)
		case "SADD":
			s.mu.Lock()
			key := args[1]
			if s.sets[key] == nil {
				s.sets[key] = make(map[string]struct{})
			}
			added := 0
			for _, member := range args[2:] {
				if _, exists := s.sets[key][member]; !exists {
					s.sets[key][member] = struct{}{}
					added++
				}
			}
			s.mu.Unlock()
			_, _ = fmt.Fprintf(conn, ":%d\r\n", added)
		case "SINTER":
			s.mu.Lock()
			var result []string
			if len(args) > 1 {
				for member := range s.sets[args[1]] {
					inAll := true
					for _, otherKey := range args[2:] {
						if _, ok := s.sets[otherKey][member]; !ok {
							inAll = false
							break
						}
					}
					if inAll {
						result = append(result, member)
					}
				}
			}
			s.mu.Unlock()

			var sb strings.Builder
			fmt.Fprintf(&sb, "*%d\r\n", len(result))
			for _, m := range result {
				fmt.Fprintf(&sb, "$%d\r\n%s\r\n", len(m), m)
			}
			_, _ = fmt.Fprint(conn, sb.String())
		case "SET":
			s.mu.Lock()
			if len(args) >= 3 {
				s.kv[args[1]] = args[2]
			}
			s.mu.Unlock()
			_, _ = fmt.Fprint(conn, "+OK\r\n")
		case "GET":
			s.mu.Lock()
			val, ok := s.kv[args[1]]
			s.mu.Unlock()
			if ok {
				_, _ = fmt.Fprintf(conn, "$%d\r\n%s\r\n", len(val), val)
			} else {
				_, _ = fmt.Fprint(conn, "$-1\r\n")
			}
		default:
			_, _ = fmt.Fprintf(conn, "-ERR unsupported command %s\r\n", cmd)
		}
	}
}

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

	if ids, err := repo.SearchIDs(ctx, "   "); err != nil || ids != nil {
		t.Fatalf("got (%v, %v), want (nil, nil)", ids, err)
	}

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

func TestSearchRepository_WithFakeRedis(t *testing.T) {
	srv := startFakeRedis(t)
	client := redis.NewClient(&redis.Options{
		Addr:       srv.ln.Addr().String(),
		MaxRetries: -1,
	})
	defer client.Close()

	repo := NewSearchRepository(client)
	ctx := context.Background()

	movies := []domain.Movie{
		{ID: 1, Title: "Solaris", Year: 1972, Director: "Andrei Tarkovsky"},
		{ID: 2, Title: "Stalker", Year: 1979, Director: "Andrei Tarkovsky"},
	}

	if err := repo.BuildIndex(ctx, movies); err != nil {
		t.Fatalf("BuildIndex first call: %v", err)
	}
	if err := repo.SetCachedSearch(ctx, "Solaris", movies[:1]); err != nil {
		t.Fatalf("SetCachedSearch: %v", err)
	}
	if err := repo.BuildIndex(ctx, movies); err != nil {
		t.Fatalf("BuildIndex rebuild: %v", err)
	}

	ids, err := repo.SearchIDs(ctx, "Andrei Tarkovsky")
	if err != nil || len(ids) != 2 {
		t.Fatalf("SearchIDs('Andrei Tarkovsky') = (%v, %v), want 2 ids", ids, err)
	}

	if cached, err := repo.GetCachedSearch(ctx, "Solaris"); err != nil || cached != nil {
		t.Fatalf("expected cache miss after rebuild, got (%v, %v)", cached, err)
	}
	if err := repo.SetCachedSearch(ctx, "Solaris", movies[:1]); err != nil {
		t.Fatalf("SetCachedSearch: %v", err)
	}
	cached, err := repo.GetCachedSearch(ctx, "Solaris")
	if err != nil || len(cached) != 1 || cached[0].Title != "Solaris" {
		t.Fatalf("GetCachedSearch = (%v, %v), want Solaris", cached, err)
	}

	srv.mu.Lock()
	srv.sets["index:word:broken"] = map[string]struct{}{"not_a_number": {}}
	srv.kv["cache:search:broken"] = "{invalid-json"
	srv.mu.Unlock()

	if _, err := repo.SearchIDs(ctx, "broken"); err == nil {
		t.Fatal("expected error for non-numeric id in Redis set")
	}
	if _, err := repo.GetCachedSearch(ctx, "broken"); err == nil {
		t.Fatal("expected error for invalid JSON in Redis cache")
	}

	if err := repo.BuildIndex(ctx, nil); err != nil {
		t.Fatalf("BuildIndex(nil): %v", err)
	}
}
