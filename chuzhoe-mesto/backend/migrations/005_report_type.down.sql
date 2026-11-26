DO $$
BEGIN
 IF EXISTS (SELECT 1 FROM cases WHERE report_type='parking') THEN
  RAISE EXCEPTION 'Cannot roll back migration 005 while ordinary parking reports exist';
 END IF;
END;
$$;
ALTER TABLE cases DROP COLUMN report_type;
