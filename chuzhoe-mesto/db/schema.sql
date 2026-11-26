-- Reference snapshot. Apply migrations from backend/migrations.
-- Initial schema.
-- PostgreSQL 16+, generate real app migrations in backend/migrations.
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE TABLE users (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 email text NOT NULL UNIQUE CHECK(email = lower(btrim(email))),
 display_name text NOT NULL,
 password_hash text NOT NULL,
 account_state text NOT NULL DEFAULT 'active' CHECK(account_state IN ('active','disabled')),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE user_roles (
 user_id uuid NOT NULL REFERENCES users(id),
 role text NOT NULL CHECK(role IN ('reporter','moderator','analyst','admin','superadmin')),
 scope_code text NOT NULL DEFAULT 'self',
 assigned_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(user_id,role,scope_code)
);
CREATE TABLE cases (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 creator_id uuid NOT NULL REFERENCES users(id),
 scope_code text NOT NULL DEFAULT 'default',
 report_type text NOT NULL DEFAULT 'accessible_parking' CHECK (report_type IN ('parking', 'accessible_parking')),
 plate_raw text NOT NULL,
 plate_normalized text NOT NULL,
 captured_at timestamptz NOT NULL,
 latitude numeric(9,6), longitude numeric(9,6),
 address_raw text NOT NULL,
 address_normalized text NOT NULL DEFAULT '',
 locality text NOT NULL DEFAULT '',
 narrative text NOT NULL DEFAULT '',
 case_status text NOT NULL DEFAULT 'draft' CHECK(case_status IN ('draft','ready','submitted_by_user','external_response_recorded','archived')),
 review_status text NOT NULL DEFAULT 'unreviewed' CHECK(review_status IN ('unreviewed','needs_more_info','reviewed','possible_duplicate')),
 revision integer NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 deleted_at timestamptz,
 CHECK((latitude IS NULL AND longitude IS NULL) OR (latitude IS NOT NULL AND longitude IS NOT NULL AND latitude BETWEEN -90 AND 90 AND longitude BETWEEN -180 AND 180))
);
CREATE TABLE evidence (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 case_id uuid NOT NULL REFERENCES cases(id),
 evidence_type text NOT NULL CHECK(evidence_type IN ('wide','plate','vehicle_rear','other')),
 private_object_key text NOT NULL UNIQUE,
 content_sha256 char(64) NOT NULL,
 mime text NOT NULL,
 byte_size bigint NOT NULL CHECK(byte_size > 0),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE case_events (
 id bigserial PRIMARY KEY,
 case_id uuid NOT NULL REFERENCES cases(id),
 actor_id uuid REFERENCES users(id),
 event_type text NOT NULL,
 details jsonb NOT NULL DEFAULT '{}'::jsonb,
 happened_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE audit_events (
 id bigserial PRIMARY KEY,
 actor_id uuid REFERENCES users(id),
 action text NOT NULL,
 target_kind text NOT NULL,
 target_id text,
 access_reason text,
 request_id text,
 occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE export_jobs (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 requested_by uuid NOT NULL REFERENCES users(id),
 filter_json jsonb NOT NULL DEFAULT '{}'::jsonb,
 purpose text NOT NULL,
 state text NOT NULL DEFAULT 'queued' CHECK(state IN ('queued','ready','failed','expired')),
 private_object_key text,
 expires_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX cases_plate_idx ON cases(plate_normalized);
CREATE INDEX cases_search_plate_idx ON cases (
    (translate(plate_normalized, 'ABEKMHOPCTYX', 'АВЕКМНОРСТУХ')),
    created_at DESC,
    id DESC
) WHERE deleted_at IS NULL;
CREATE INDEX cases_creator_created_idx ON cases(creator_id,created_at DESC);
CREATE INDEX cases_status_created_idx ON cases(case_status,created_at DESC);
CREATE INDEX cases_scope_status_created_idx ON cases(scope_code,case_status,created_at DESC);
CREATE INDEX cases_addr_idx ON cases(address_normalized);
CREATE INDEX cases_locality_created_idx ON cases(locality,created_at DESC);
CREATE INDEX evidence_case_idx ON evidence(case_id);
CREATE INDEX audit_actor_time_idx ON audit_events(actor_id,occurred_at DESC);
-- SECURITY: These indexes do not grant read access. Enforce scope/role permissions in all queries.

CREATE TABLE sessions (
 token_hash bytea PRIMARY KEY CHECK(octet_length(token_hash)=32),
 user_id uuid NOT NULL REFERENCES users(id),
 expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_idx ON sessions(user_id);
CREATE INDEX sessions_expiry_idx ON sessions(expires_at);

-- Existing originals remain valid; migration does not rewrite or delete uploaded data.
ALTER TABLE evidence ADD COLUMN preview_object_key text UNIQUE;
ALTER TABLE evidence ADD COLUMN expires_at timestamptz;
UPDATE evidence SET expires_at=created_at+interval '30 days' WHERE expires_at IS NULL;
ALTER TABLE evidence ALTER COLUMN expires_at SET NOT NULL;
CREATE UNIQUE INDEX evidence_required_type_idx ON evidence(case_id,evidence_type) WHERE evidence_type IN ('wide','plate');
CREATE UNIQUE INDEX evidence_vehicle_rear_idx ON evidence(case_id) WHERE evidence_type='vehicle_rear';
ALTER TABLE cases ADD COLUMN requires_vehicle_rear boolean NOT NULL DEFAULT false;
CREATE INDEX evidence_expiry_idx ON evidence(expires_at);
CREATE TABLE object_deletions (
 object_key text PRIMARY KEY,
 queued_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE maintenance_cursors (
 name text PRIMARY KEY,
 object_key text NOT NULL DEFAULT ''
);
