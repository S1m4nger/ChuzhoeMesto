-- Preserve the information needed to remove private blobs.
DO $$
BEGIN
 IF EXISTS (SELECT 1 FROM evidence WHERE preview_object_key IS NOT NULL)
    OR EXISTS (SELECT 1 FROM object_deletions) THEN
  RAISE EXCEPTION 'Remove photo attachments and drain object deletions before rolling back migration 002';
 END IF;
END $$;
DROP TABLE object_deletions;
DROP TABLE maintenance_cursors;
DROP INDEX evidence_required_type_idx;
DROP INDEX evidence_expiry_idx;
ALTER TABLE evidence DROP COLUMN preview_object_key;
ALTER TABLE evidence DROP COLUMN expires_at;
