DROP TRIGGER IF EXISTS blocks_no_truncate ON blocks;
DROP TRIGGER IF EXISTS blocks_append_only ON blocks;
DROP FUNCTION IF EXISTS forbid_mutation();
DROP TABLE IF EXISTS blocks;
