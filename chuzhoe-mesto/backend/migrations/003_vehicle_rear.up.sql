-- Existing finalized packages used two photos. Mark the requirement at new finalizations
-- so expiration or cleanup of a third photo cannot turn a new package into a legacy one.
ALTER TABLE cases ADD COLUMN requires_vehicle_rear boolean NOT NULL DEFAULT false;
ALTER TABLE evidence DROP CONSTRAINT evidence_evidence_type_check;
ALTER TABLE evidence ADD CONSTRAINT evidence_evidence_type_check
 CHECK(evidence_type IN ('wide','plate','vehicle_rear','other'));
CREATE UNIQUE INDEX evidence_vehicle_rear_idx ON evidence(case_id) WHERE evidence_type='vehicle_rear';
