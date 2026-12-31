package postgres

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/module/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
)

type Pool struct{ *pgxpool.Pool }

func Module(dsn string, max int32) fx.Option {
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil || dsn == "" || max < 1 {
		return fx.Error(errors.New("invalid postgres configuration"))
	}
	cfg.MaxConns = max
	return fx.Module("postgres", fx.Provide(func(l fx.Lifecycle) *Pool {
		p := &Pool{}
		l.Append(fx.Hook{OnStart: func(ctx context.Context) error {
			pool, e := pgxpool.NewWithConfig(ctx, cfg.Copy())
			if e != nil {
				return errors.New("pool initialization failed")
			}
			if pool.Ping(ctx) != nil {
				pool.Close()
				return errors.New("postgres unavailable")
			}
			p.Pool = pool
			return nil
		}, OnStop: func(context.Context) error { p.Close(); return nil }})
		return p
	}, NewUnit))
}
func NewUnit(p *Pool) database.Unit {
	return database.Unit{Begin: func(ctx context.Context, o database.Options) (database.Tx, error) {
		iso := pgx.TxIsoLevel(o.Isolation)
		switch iso {
		case "", pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable:
		default:
			return nil, errors.New("invalid isolation")
		}
		opt := pgx.TxOptions{IsoLevel: iso}
		if o.ReadOnly {
			opt.AccessMode = pgx.ReadOnly
		}
		return p.BeginTx(ctx, opt)
	}}
}
func Bind(w *database.Work) (pgx.Tx, error) {
	t, e := w.Transaction()
	if e != nil {
		return nil, e
	}
	tx, ok := t.(pgx.Tx)
	if !ok {
		return nil, errors.New("expected pgx transaction")
	}
	return tx, nil
}
