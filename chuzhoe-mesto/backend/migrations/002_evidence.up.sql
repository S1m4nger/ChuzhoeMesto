-- Existing originals remain valid; migration does not rewrite or delete uploaded data.
ALTER TABLE evidence ADD COLUMN preview_object_key text UNIQUE;
ALTER TABLE evidence ADD COLUMN expires_at timestamptz;
UPDATE evidence SET expires_at=created_at+interval '30 days' WHERE expires_at IS NULL;
ALTER TABLE evidence ALTER COLUMN expires_at SET NOT NULL;
CREATE UNIQUE INDEX evidence_required_type_idx ON evidence(case_id,evidence_type) WHERE evidence_type IN ('wide','plate');
CREATE INDEX evidence_expiry_idx ON evidence(expires_at);
CREATE TABLE object_deletions (
 object_key text PRIMARY KEY,
 queued_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE maintenance_cursors (
 name text PRIMARY KEY,
 object_key text NOT NULL DEFAULT ''
);
