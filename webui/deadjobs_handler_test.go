package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gojek/work"
	"github.com/gomodule/redigo/redis"
)

// deadJobBytes serializes a work.Job into the dead-queue wire format used by the tests.
func deadJobBytes(j *work.Job) ([]byte, error) {
	return json.Marshal(struct {
		Name     string `json:"name"`
		ID       string `json:"id"`
		Fails    int64  `json:"fails,omitempty"`
		LastErr  string `json:"err,omitempty"`
		FailedAt int64  `json:"failed_at,omitempty"`
	}{
		Name:     j.Name,
		ID:       j.ID,
		Fails:    j.Fails,
		LastErr:  j.LastErr,
		FailedAt: j.FailedAt,
	})
}

func seedDeadJobs(t *testing.T, pool *redis.Pool, names ...string) {
	t.Helper()
	conn := pool.Get()
	defer conn.Close()
	for i, name := range names {
		job := &work.Job{Name: name, ID: fmt.Sprintf("id-%d", i), Fails: 1, LastErr: "oops", FailedAt: int64(2000 + i)}
		raw, err := deadJobBytes(job)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Do("ZADD", "work:dead", job.FailedAt, raw); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDeadJobs_DeleteAllByJobName(t *testing.T) {
	pool := newTestPool(t)
	ns := "work"
	cleanKeyspace(ns, pool)

	seedDeadJobs(t, pool, "alpha", "beta", "alpha", "alpha")

	srv := httptest.NewServer(NewHandler(work.NewClient(ns, pool)))
	defer srv.Close()

	resp, err := srv.Client().Post(srv.URL+"/delete_all_dead_jobs?job_name=alpha", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["deleted"] != float64(3) {
		t.Fatalf("expected deleted=3, got %v", body["deleted"])
	}

	conn := pool.Get()
	defer conn.Close()
	left, err := redis.Int64(conn.Do("ZCARD", "work:dead"))
	if err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Fatalf("expected 1 dead job left, got %d", left)
	}
}

func TestDeadJobs_RetryAllByJobName(t *testing.T) {
	pool := newTestPool(t)
	ns := "work"
	cleanKeyspace(ns, pool)

	seedDeadJobs(t, pool, "alpha", "beta", "alpha")

	srv := httptest.NewServer(NewHandler(work.NewClient(ns, pool)))
	defer srv.Close()

	resp, err := srv.Client().Post(srv.URL+"/retry_all_dead_jobs?job_name=alpha", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["retried"] != float64(2) {
		t.Fatalf("expected retried=2, got %v", body["retried"])
	}

	conn := pool.Get()
	defer conn.Close()
	left, err := redis.Int64(conn.Do("ZCARD", "work:dead"))
	if err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Fatalf("expected 1 dead job left, got %d", left)
	}
	llen, err := redis.Int64(conn.Do("LLEN", "work:jobs:alpha"))
	if err != nil {
		t.Fatal(err)
	}
	if llen != 2 {
		t.Fatalf("expected 2 requeued to work:jobs:alpha, got %d", llen)
	}
}

// Without a job_name, the existing all-dead endpoints keep their original behavior.
func TestDeadJobs_DeleteAll_NoFilter(t *testing.T) {
	pool := newTestPool(t)
	ns := "work"
	cleanKeyspace(ns, pool)

	seedDeadJobs(t, pool, "alpha", "beta")

	srv := httptest.NewServer(NewHandler(work.NewClient(ns, pool)))
	defer srv.Close()

	resp, err := srv.Client().Post(srv.URL+"/delete_all_dead_jobs", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	conn := pool.Get()
	defer conn.Close()
	left, err := redis.Int64(conn.Do("ZCARD", "work:dead"))
	if err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("expected all dead jobs cleared, got %d", left)
	}
}
