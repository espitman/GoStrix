package acceptance_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/espitman/GoStrix/module/database"
	pg "github.com/espitman/GoStrix/module/database/postgres"
	"github.com/espitman/GoStrix/module/event"
	"github.com/espitman/GoStrix/module/event/outbox"
	"github.com/espitman/GoStrix/module/queue"
	jobs "github.com/espitman/GoStrix/module/queue/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Each scenario gets one pinned backend in the existing database. Exclude every
// persistent user schema from search_path, even if a temporary relation disappears.
func local(t *testing.T) (context.Context, *pg.Pool) {
	t.Helper()
	dsn := os.Getenv("GOSTRIX_LOCAL_TEST_DSN")
	if dsn == "" || os.Getenv("GOSTRIX_TEMP_TABLE_TESTS") != "1" {
		t.Skip("opt in to connection-local PostgreSQL tests")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil || !net.ParseIP(cfg.ConnConfig.Host).IsLoopback() || len(cfg.ConnConfig.Fallbacks) > 0 {
		t.Fatal("expected numeric local loopback with sslmode=disable")
	}
	cfg.MaxConns = 1
	cfg.MinConns = 0
	cfg.ConnConfig.RuntimeParams["search_path"] = "pg_temp,pg_catalog"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "3000"
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	p, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal("local connection configuration failed")
	}
	t.Cleanup(p.Close)
	for _, schema := range []string{pg.ReceiptSchema, jobs.Schema, "CREATE TABLE effects(id text)"} {
		for _, statement := range strings.Split(schema, ";") {
			statement = strings.TrimSpace(statement)
			if statement == "" {
				continue
			}
			switch {
			case strings.HasPrefix(statement, "CREATE TABLE "):
				statement = strings.Replace(statement, "CREATE TABLE ", "CREATE TEMP TABLE ", 1)
			case strings.HasPrefix(statement, "CREATE INDEX gostrix_due ON gostrix_jobs("):
			default:
				t.Fatal("unexpected fixture DDL")
			}
			if _, e = p.Exec(ctx, statement); e != nil {
				t.Fatal(e)
			}
		}
	}
	return ctx, &pg.Pool{Pool: p}
}
func effect(c context.Context, w *database.Work) error {
	tx, e := pg.Bind(w)
	if e != nil {
		return e
	}
	_, e = tx.Exec(c, "INSERT INTO pg_temp.effects VALUES ('done')")
	return e
}
func count(t *testing.T, c context.Context, p *pg.Pool, want int) {
	t.Helper()
	var got int
	if e := p.QueryRow(c, "SELECT count(*) FROM pg_temp.effects").Scan(&got); e != nil || got != want {
		t.Fatalf("effects %d, want %d: %v", got, want, e)
	}
}
func TestK15PostgresRollback(t *testing.T) {
	c, p := local(t)
	u := pg.NewUnit(p)
	abort := errors.New("nested failure")
	err := u.Within(c, database.Options{}, func(c context.Context, w *database.Work) error {
		if e := effect(c, w); e != nil {
			return e
		}
		_ = w.Required(c, database.Options{}, func(context.Context, *database.Work) error { return abort })
		return nil
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	count(t, c, p, 0)
	child, cancel := context.WithCancel(c)
	defer cancel()
	err = u.Within(child, database.Options{}, func(ctx context.Context, w *database.Work) error {
		if e := effect(ctx, w); e != nil {
			return e
		}
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	count(t, c, p, 0)
	if err = u.Within(c, database.Options{}, effect); err != nil {
		t.Fatal(err)
	}
	count(t, c, p, 1)
}

// Lose the acknowledgement above pgx after the real server has committed.
type lostAck struct{ pgx.Tx }

func (tx lostAck) Commit(ctx context.Context) error {
	if e := tx.Tx.Commit(ctx); e != nil {
		return e
	}
	return io.ErrUnexpectedEOF
}
func TestK16ReceiptReconciliation(t *testing.T) {
	c, p := local(t)
	u := pg.NewUnit(p)
	ambiguous := database.Unit{Begin: func(c context.Context, _ database.Options) (database.Tx, error) {
		tx, e := p.Begin(c)
		return lostAck{tx}, e
	}}
	k := database.Key{Account: "account", Tenant: "tenant", Operation: "write", Intent: "same"}
	run := func(unit database.Unit, f string) error {
		return unit.Within(c, database.Options{Retry: true}, func(ctx context.Context, w *database.Work) error {
			b, e := database.Once(ctx, w, pg.Receipts{}, k, []byte(f), func() ([]byte, error) { return []byte("result"), effect(ctx, w) })
			if e == nil && string(b) != "result" {
				return errors.New("bad result")
			}
			return e
		})
	}
	if e := run(ambiguous, "original"); !errors.Is(e, database.ErrUnknown) {
		t.Fatal(e)
	}
	if e := run(u, "original"); e != nil {
		t.Fatal(e)
	}
	if e := run(u, "changed"); !errors.Is(e, database.ErrConflict) {
		t.Fatal(e)
	}
	count(t, c, p, 1)
}
func TestK16ConcurrentReceiptLock(t *testing.T) {
	c, p := local(t)
	_, q := local(t)
	k := database.Key{Operation: "lock", Intent: fmt.Sprint(time.Now().UnixNano())}
	err := pg.NewUnit(p).Within(c, database.Options{}, func(ctx context.Context, w *database.Work) error {
		if _, _, e := (pg.Receipts{}).Lock(ctx, w, k); e != nil {
			return e
		}
		return pg.NewUnit(q).Within(c, database.Options{}, func(ctx context.Context, other *database.Work) error {
			tx, e := pg.Bind(other)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, "SET LOCAL lock_timeout='100ms'"); e != nil {
				return e
			}
			_, _, e = (pg.Receipts{}).Lock(ctx, other, k)
			return e
		})
	})
	var state interface{ SQLState() string }
	if !errors.As(err, &state) || state.SQLState() != "55P03" {
		t.Fatalf("expected competing transaction to block: %v", err)
	}
}
func TestK18LeaseAndOrder(t *testing.T) {
	c, p := local(t)
	s := jobs.Store{Pool: p}
	u := pg.NewUnit(p)
	err := u.Within(c, database.Options{}, func(ctx context.Context, w *database.Work) error {
		for i := 1; i <= 2; i++ {
			if e := s.Enqueue(ctx, w, queue.Job{ID: fmt.Sprint(i), Kind: "item", Payload: []byte("ok"), Version: 1, DueAt: time.Now().Add(-time.Minute), SequenceKey: "a", SequenceNo: int64(i)}); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	j, e := s.Reserve(c)
	if e != nil || j.ID != "1" {
		t.Fatal(j, e)
	}
	if e = s.Renew(c, j); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Reserve(c); !errors.Is(e, queue.ErrEmpty) {
		t.Fatal("successor reserved", e)
	}
	if _, e = p.Exec(c, "UPDATE pg_temp.gostrix_jobs SET lease_until=clock_timestamp()-interval '1 second' WHERE id='1'"); e != nil {
		t.Fatal(e)
	}
	next, e := s.Reserve(c)
	if e != nil || next.Attempt != 2 || next.AttemptID == j.AttemptID {
		t.Fatal(next, e)
	}
	if !errors.Is(s.Renew(c, j), queue.ErrLost) {
		t.Fatal("stale renewal")
	}
	if e = s.Finish(c, j, "completed", 0, effect); !errors.Is(e, queue.ErrLost) {
		t.Fatal("stale completion", e)
	}
	count(t, c, p, 0)
	if e = s.Finish(c, next, "quarantined", 0, nil); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Reserve(c); !errors.Is(e, queue.ErrEmpty) {
		t.Fatal("passed quarantine", e)
	}
	if e = s.Requeue(c, "1", "operator", "corrected payload", nil); e == nil {
		t.Fatal("unauthorized requeue")
	}
	if e = s.Requeue(c, "1", "operator", "corrected payload", func(context.Context, string, string) error { return nil }); e != nil {
		t.Fatal(e)
	}
	next, e = s.Reserve(c)
	if e != nil || next.ID != "1" || next.Attempt != 1 {
		t.Fatal(next, e)
	}
	if e = s.Finish(c, next, "completed", 0, effect); e != nil {
		t.Fatal(e)
	}
	next, e = s.Reserve(c)
	if e != nil || next.ID != "2" {
		t.Fatal(next, e)
	}
	count(t, c, p, 1)
}
func TestK19PostCommitRedelivery(t *testing.T) {
	ctx, p := local(t)
	s := jobs.Store{Pool: p}
	u := pg.NewUnit(p)
	pub := outbox.Publisher{Store: s, Receivers: map[event.Key][]string{{Type: "created", Version: 1}: {"audit", "notify"}}}
	emit := func(c context.Context, w *database.Work) error {
		return pub.Emit(c, w, event.Event{ID: "one", Type: "created", Version: 1, OccurredAt: time.Now().Add(-time.Minute), Revision: 1}, "docs")
	}
	abort := errors.New("abort")
	err := u.Within(ctx, database.Options{}, func(c context.Context, w *database.Work) error {
		if e := emit(c, w); e != nil {
			return e
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if _, e := s.Reserve(ctx); !errors.Is(e, queue.ErrEmpty) {
		t.Fatal("early publish", e)
	}
	if e := u.Within(ctx, database.Options{}, emit); e != nil {
		t.Fatal(e)
	}
	for i, name := range []string{"audit", "notify"} {
		j, e := s.Reserve(ctx)
		if e != nil || j.Kind != name+"/created" {
			t.Fatal(j, e)
		}
		h := outbox.Consumer(s, event.Listener{Name: name, Handle: func(c context.Context, w *database.Work, _ event.Event) error { return effect(c, w) }})
		a, e := h(ctx, j)
		if e != nil {
			t.Fatal(e)
		}
		// The receiving side commits, then delivery acknowledgement is lost.
		if e = u.Within(ctx, database.Options{}, a); e != nil {
			t.Fatal(e)
		}
		if _, e = p.Exec(ctx, "UPDATE pg_temp.gostrix_jobs SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1", j.ID); e != nil {
			t.Fatal(e)
		}
		again, e := s.Reserve(ctx)
		if e != nil || again.ID != j.ID || again.AttemptID == j.AttemptID {
			t.Fatal(again, e)
		}
		a, e = h(ctx, again)
		if e != nil {
			t.Fatal(e)
		}
		if e = s.Finish(ctx, again, "completed", 0, a); e != nil {
			t.Fatal(e)
		}
		count(t, ctx, p, i+1)
	}
}
