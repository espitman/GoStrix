package postgres

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/module/database"
	"github.com/jackc/pgx/v5"
)

// ReceiptSchema is applied by the host's migration process, never on startup.
const ReceiptSchema = `CREATE TABLE gostrix_receipts(
 account text,tenant text,operation text,intent text,
 fingerprint bytea NOT NULL, result bytea NOT NULL,
 PRIMARY KEY(account,tenant,operation,intent)
)`

type Receipts struct{}

func (Receipts) Lock(ctx context.Context, w *database.Work, k database.Key) (database.Receipt, bool, error) {
	var r database.Receipt
	tx, e := Bind(w)
	if e != nil {
		return r, false, e
	}
	args := []any{k.Account, k.Tenant, k.Operation, k.Intent}
	// A transaction-scoped advisory lock serializes first writers before a row exists.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(json_build_array($1::text,$2::text,$3::text,$4::text)::text,0))`, args...); e != nil {
		return r, false, e
	}
	e = tx.QueryRow(ctx, `SELECT fingerprint,result FROM gostrix_receipts WHERE account=$1 AND tenant=$2 AND operation=$3 AND intent=$4 FOR UPDATE`, args...).Scan(&r.Fingerprint, &r.Result)
	if errors.Is(e, pgx.ErrNoRows) {
		return r, false, nil
	}
	return r, e == nil, e
}
func (Receipts) Save(ctx context.Context, w *database.Work, k database.Key, r database.Receipt) error {
	tx, e := Bind(w)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO gostrix_receipts(account,tenant,operation,intent,fingerprint,result) VALUES($1,$2,$3,$4,$5,$6)`, k.Account, k.Tenant, k.Operation, k.Intent, r.Fingerprint, r.Result)
	return e
}
