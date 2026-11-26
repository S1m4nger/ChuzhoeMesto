LOCK TABLE cases, evidence IN ACCESS EXCLUSIVE MODE;
DO $$
BEGIN
 IF EXISTS (SELECT 1 FROM evidence WHERE evidence_type='vehicle_rear')
    OR EXISTS (SELECT 1 FROM cases WHERE requires_vehicle_rear) THEN
  RAISE EXCEPTION 'Cannot roll back migration 003 while rear photos or three-photo packages exist';
 END IF;
END $$;
ALTER TABLE cases DROP COLUMN requires_vehicle_rear;
DROP INDEX evidence_vehicle_rear_idx;
ALTER TABLE evidence DROP CONSTRAINT evidence_evidence_type_check;
ALTER TABLE evidence ADD CONSTRAINT evidence_evidence_type_check
 CHECK(evidence_type IN ('wide','plate','other'));
