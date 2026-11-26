ALTER TABLE cases
 ADD COLUMN report_type text NOT NULL DEFAULT 'accessible_parking'
 CHECK (report_type IN ('parking', 'accessible_parking'));
