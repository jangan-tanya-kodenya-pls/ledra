CREATE TABLE blocks (
    height       BIGINT PRIMARY KEY,
    hash         CHAR(64) NOT NULL UNIQUE,
    prev_hash    CHAR(64) NOT NULL,
    timestamp_ms BIGINT NOT NULL,
    proposer     TEXT NOT NULL,
    tx_count     INT NOT NULL,
    raw          BYTEA NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE FUNCTION forbid_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'ledger is append-only: % on % is forbidden', TG_OP, TG_TABLE_NAME;
END $$;

CREATE TRIGGER blocks_append_only BEFORE UPDATE OR DELETE ON blocks
    FOR EACH ROW EXECUTE FUNCTION forbid_mutation();
CREATE TRIGGER blocks_no_truncate BEFORE TRUNCATE ON blocks
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_mutation();
