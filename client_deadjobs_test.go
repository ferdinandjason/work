package work

import (
	"testing"

	"github.com/gomodule/redigo/redis"
	"github.com/stretchr/testify/assert"
)

func TestClient_DeleteAllDeadJobsByJobName(t *testing.T) {
	pool := newTestPool(t)
	ns := "testwork"
	cleanKeyspace(ns, pool)

	insertDeadJob(ns, pool, "alpha", 1, 100)
	insertDeadJob(ns, pool, "alpha", 2, 200)
	insertDeadJob(ns, pool, "beta", 3, 300)
	insertDeadJob(ns, pool, "alpha", 4, 400)

	c := NewClient(ns, pool)

	deleted, err := c.DeleteAllDeadJobsByJobName("alpha")
	assert.NoError(t, err)
	assert.EqualValues(t, 3, deleted)

	jobs, count, err := c.DeadJobs(1)
	assert.NoError(t, err)
	assert.EqualValues(t, 1, count)
	if assert.Equal(t, 1, len(jobs)) {
		assert.Equal(t, "beta", jobs[0].Name)
	}

	// Empty arg is rejected.
	_, err = c.DeleteAllDeadJobsByJobName("")
	assert.Error(t, err)

	// No matches is fine, returns 0.
	deleted, err = c.DeleteAllDeadJobsByJobName("does-not-exist")
	assert.NoError(t, err)
	assert.EqualValues(t, 0, deleted)
}

func TestClient_DeleteAllDeadJobsByJobName_Paginated(t *testing.T) {
	pool := newTestPool(t)
	ns := "testwork"
	cleanKeyspace(ns, pool)

	for i := range 250 {
		insertDeadJob(ns, pool, "alpha", int64(i), int64(1000+i))
	}
	insertDeadJob(ns, pool, "beta", 999, 9999)

	c := NewClient(ns, pool)
	deleted, err := c.DeleteAllDeadJobsByJobName("alpha")
	assert.NoError(t, err)
	assert.EqualValues(t, 250, deleted)

	jobs, count, err := c.DeadJobs(1)
	assert.NoError(t, err)
	assert.EqualValues(t, 1, count)
	if assert.Equal(t, 1, len(jobs)) {
		assert.Equal(t, "beta", jobs[0].Name)
	}
}

func TestClient_RetryAllDeadJobsByJobName(t *testing.T) {
	pool := newTestPool(t)
	ns := "testwork"
	cleanKeyspace(ns, pool)

	insertDeadJob(ns, pool, "alpha", 1, 100)
	insertDeadJob(ns, pool, "alpha", 2, 200)
	insertDeadJob(ns, pool, "beta", 3, 300)
	insertDeadJob(ns, pool, "alpha", 4, 400)

	c := NewClient(ns, pool)

	retried, err := c.RetryAllDeadJobsByJobName("alpha")
	assert.NoError(t, err)
	assert.EqualValues(t, 3, retried)

	jobs, count, err := c.DeadJobs(1)
	assert.NoError(t, err)
	assert.EqualValues(t, 1, count)
	if assert.Equal(t, 1, len(jobs)) {
		assert.Equal(t, "beta", jobs[0].Name)
	}

	conn := pool.Get()
	defer conn.Close()
	llen, err := redis.Int64(conn.Do("LLEN", redisKeyJobs(ns, "alpha")))
	assert.NoError(t, err)
	assert.EqualValues(t, 3, llen)

	_, err = c.RetryAllDeadJobsByJobName("")
	assert.Error(t, err)

	retried, err = c.RetryAllDeadJobsByJobName("does-not-exist")
	assert.NoError(t, err)
	assert.EqualValues(t, 0, retried)
}

func TestClient_RetryAllDeadJobsByJobName_Paginated(t *testing.T) {
	pool := newTestPool(t)
	ns := "testwork"
	cleanKeyspace(ns, pool)

	for i := range 250 {
		insertDeadJob(ns, pool, "alpha", int64(i), int64(1000+i))
	}
	insertDeadJob(ns, pool, "beta", 999, 9999)

	c := NewClient(ns, pool)
	retried, err := c.RetryAllDeadJobsByJobName("alpha")
	assert.NoError(t, err)
	assert.EqualValues(t, 250, retried)

	_, count, err := c.DeadJobs(1)
	assert.NoError(t, err)
	assert.EqualValues(t, 1, count)

	conn := pool.Get()
	defer conn.Close()
	llen, err := redis.Int64(conn.Do("LLEN", redisKeyJobs(ns, "alpha")))
	assert.NoError(t, err)
	assert.EqualValues(t, 250, llen)
}
