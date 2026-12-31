CREATE TABLE gostrix_jobs (
 id text PRIMARY KEY, kind text NOT NULL, version integer NOT NULL CHECK(version>0),
 payload bytea NOT NULL, due_at timestamptz NOT NULL,
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','running','completed','retry_wait','quarantined')),
 attempt integer NOT NULL DEFAULT 0, attempt_id text, lease_until timestamptz,
 sequence_key text, sequence_no bigint,
 CHECK ((sequence_key IS NULL) = (sequence_no IS NULL)),
 UNIQUE(sequence_key,sequence_no)
);
CREATE INDEX gostrix_due ON gostrix_jobs(due_at,id) WHERE state IN ('pending','retry_wait','running');
CREATE TABLE gostrix_inbox(receiver text, event_id text, PRIMARY KEY(receiver,event_id));
CREATE TABLE gostrix_recoveries(
 job_id text NOT NULL REFERENCES gostrix_jobs(id), operator_id text NOT NULL,
 reason text NOT NULL, recovered_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
