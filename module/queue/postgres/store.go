package postgres

import (
	"context"
	_ "embed"
	"errors"
	"github.com/espitman/GoStrix/module/database"
	pg "github.com/espitman/GoStrix/module/database/postgres"
	"github.com/espitman/GoStrix/module/queue"
	"github.com/jackc/pgx/v5"
	"time"
)

//go:embed schema.sql
var Schema string

type Store struct{ Pool *pg.Pool }

func (s Store) Enqueue(ctx context.Context, w *database.Work, j queue.Job) error {
	if j.ID == "" || j.Kind == "" || j.Version < 1 || j.DueAt.IsZero() || j.SequenceKey == "" && j.SequenceNo != 0 {
		return errors.New("invalid job envelope")
	}
	if j.Payload == nil {
		j.Payload = []byte{}
	}
	tx, e := pg.Bind(w)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO gostrix_jobs(id,kind,version,payload,due_at,sequence_key,sequence_no) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),CASE WHEN $6='' THEN NULL ELSE $7::bigint END)`, j.ID, j.Kind, j.Version, j.Payload, j.DueAt, j.SequenceKey, j.SequenceNo)
	return e
}
func (s Store) Reserve(ctx context.Context) (j queue.Job, e error) {
	_, e = s.Pool.Exec(ctx, `UPDATE gostrix_jobs SET state='quarantined' WHERE state='running' AND lease_until<=clock_timestamp() AND attempt>=5`)
	if e != nil {
		return
	}
	e = s.Pool.QueryRow(ctx, `WITH candidate AS (
 SELECT id FROM gostrix_jobs j WHERE due_at<=clock_timestamp() AND attempt<5
 AND (state IN ('pending','retry_wait') OR (state='running' AND lease_until<=clock_timestamp()))
 AND NOT EXISTS (SELECT 1 FROM gostrix_jobs p WHERE p.sequence_key=j.sequence_key AND p.sequence_no<j.sequence_no AND p.state<>'completed')
 ORDER BY due_at,id LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE gostrix_jobs j SET state='running',attempt=attempt+1, attempt_id=gen_random_uuid()::text,lease_until=clock_timestamp()+interval '30 seconds'
 FROM candidate c WHERE j.id=c.id RETURNING j.id,kind,version,payload,due_at,attempt,attempt_id,lease_until,coalesce(sequence_key,''),coalesce(sequence_no,0)`).Scan(&j.ID, &j.Kind, &j.Version, &j.Payload, &j.DueAt, &j.Attempt, &j.AttemptID, &j.LeaseUntil, &j.SequenceKey, &j.SequenceNo)
	if errors.Is(e, pgx.ErrNoRows) {
		e = queue.ErrEmpty
	}
	return
}

const owned = " WHERE id=$1 AND attempt_id=$2 AND state='running' AND lease_until>clock_timestamp()"

func (s Store) Renew(ctx context.Context, j queue.Job) error {
	tag, e := s.Pool.Exec(ctx, "UPDATE gostrix_jobs SET lease_until=clock_timestamp()+interval '30 seconds'"+owned, j.ID, j.AttemptID)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return queue.ErrLost
	}
	return nil
}
func (s Store) Finish(ctx context.Context, j queue.Job, state string, d time.Duration, a database.Action) error {
	if state != "completed" && state != "retry_wait" && state != "quarantined" || d < 0 || (state == "completed") != (a != nil) {
		return errors.New("invalid completion")
	}
	return pg.NewUnit(s.Pool).Within(ctx, database.Options{}, func(c context.Context, w *database.Work) error {
		if a != nil {
			if e := a(c, w); e != nil {
				return e
			}
		}
		tx, e := pg.Bind(w)
		if e != nil {
			return e
		}
		tag, e := tx.Exec(c, "UPDATE gostrix_jobs SET state=$3,due_at=clock_timestamp()+$4::bigint*interval '1 microsecond',lease_until=NULL"+owned, j.ID, j.AttemptID, state, d.Microseconds())
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return queue.ErrLost
		}
		return nil
	})
}
func (s Store) Claim(ctx context.Context, w *database.Work, receiver, id string) (bool, error) {
	tx, e := pg.Bind(w)
	if e != nil {
		return false, e
	}
	t, e := tx.Exec(ctx, "INSERT INTO gostrix_inbox VALUES($1,$2) ON CONFLICT DO NOTHING", receiver, id)
	return t.RowsAffected() == 1, e
}

// Requeue requires a separate host authorization check and records the decision atomically.
func (s Store) Requeue(ctx context.Context, id, operator, reason string, authorize func(context.Context, string, string) error) error {
	if authorize == nil || id == "" || operator == "" || reason == "" {
		return errors.New("recovery requires an operator, reason and authorization")
	}
	if e := authorize(ctx, operator, id); e != nil {
		return e
	}
	return pg.NewUnit(s.Pool).Within(ctx, database.Options{}, func(c context.Context, w *database.Work) error {
		tx, e := pg.Bind(w)
		if e != nil {
			return e
		}
		tag, e := tx.Exec(c, `UPDATE gostrix_jobs SET state='pending',attempt=0,attempt_id=NULL,lease_until=NULL,due_at=clock_timestamp()
 WHERE id=$1 AND state='quarantined'`, id)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return errors.New("job is not quarantined")
		}
		_, e = tx.Exec(c, "INSERT INTO gostrix_recoveries(job_id,operator_id,reason) VALUES ($1,$2,$3)", id, operator, reason)
		return e
	})
}
