ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS agy_cli_only BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN groups.agy_cli_only IS
    'Restrict Gemini groups to AGY CLI clients';
