-- A repository keeps its id through a rename, and its path changes. Every
-- statement was kept under the path alone, so after a rename of the
-- repository or of its owner, a pull request open across it read only the
-- rows sent after it, and each rule's override record and demotion started
-- again.
--
-- From here on, each statement a verified CI token makes keeps the id the
-- token states for its repository beside the path: a row, a key's
-- attestation and its spend, a failing verdict, a demotion and a request's
-- write ids. The path is still kept as the token states it. A statement the
-- ledger did not verify keeps no id. No stored statement is given one: the id
-- of a path stated before this migration is not known, and a lookup of the
-- path today can answer another repository that took it since.
--
-- Each column is nullable with no default, and each constraint is added NOT
-- VALID, so the migration changes only the catalog: it rewrites no table and
-- scans none. The constraints bind every statement written from here on.

ALTER TABLE focus_rows ADD COLUMN repo_id text;
ALTER TABLE focus_rows ADD CONSTRAINT repo_id_is_a_verified_number
    CHECK (repo_id IS NULL OR (run_identity = 'token_verified' AND repo_id ~ '^[1-9][0-9]{0,19}$')) NOT VALID;

ALTER TABLE credential_attestations ADD COLUMN repo_id text;
ALTER TABLE credential_attestations ADD CONSTRAINT repo_id_is_a_number
    CHECK (repo_id ~ '^[1-9][0-9]{0,19}$') NOT VALID;

ALTER TABLE credential_spend ADD COLUMN attesting_repo_id text;
ALTER TABLE credential_spend ADD CONSTRAINT attesting_repo_id_is_a_number
    CHECK (attesting_repo_id ~ '^[1-9][0-9]{0,19}$') NOT VALID;

ALTER TABLE failing_verdicts ADD COLUMN repo_id text;
ALTER TABLE failing_verdicts ADD CONSTRAINT repo_id_is_a_number
    CHECK (repo_id ~ '^[1-9][0-9]{0,19}$') NOT VALID;

ALTER TABLE rule_demotions ADD COLUMN repo_id text;
ALTER TABLE rule_demotions ADD CONSTRAINT repo_id_is_a_number
    CHECK (repo_id ~ '^[1-9][0-9]{0,19}$') NOT VALID;

ALTER TABLE request_write_ids ADD COLUMN repo_id text;
ALTER TABLE request_write_ids ADD CONSTRAINT repo_id_is_a_verified_number
    CHECK (repo_id IS NULL OR (verified AND repo_id ~ '^[1-9][0-9]{0,19}$')) NOT VALID;

-- repository_names holds each path a repository's id has carried in a
-- tenant: one row for each pair of id and path that a verified CI token of a
-- bound owner presented. A read under such a token takes every path its
-- repository's id has carried, and of those paths' statements, the ones that
-- keep this id or none. An ingest key's rows add no pair, nor does a webhook
-- delivery, so no sender without a token maps a path to an id.
--
-- An id is a number on its host: GitHub's repository_id, or a GitLab
-- instance's project_id.
--
-- The table only grows. The application role may read and insert, and holds
-- no grant to update or delete a row.

CREATE TABLE repository_names (
    tenant_id  uuid NOT NULL REFERENCES tenants (id),
    host       text NOT NULL CHECK (host ~ '^[a-z0-9.-]+$'),
    repo_id    text NOT NULL CHECK (repo_id ~ '^[1-9][0-9]{0,19}$'),
    repo       text NOT NULL CHECK (repo ~ '^[a-z0-9.-]+(/[a-z0-9._~%-]+){1,8}$' AND starts_with(repo, host || '/')),
    first_seen timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, host, repo_id, repo)
);

ALTER TABLE repository_names ENABLE ROW LEVEL SECURITY;
ALTER TABLE repository_names FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON repository_names
    USING (tenant_id = costroid_tenant())
    WITH CHECK (tenant_id = costroid_tenant());

GRANT SELECT, INSERT ON repository_names TO costroid_app;

-- ledger_rows named focus_rows' columns when it was made, so it is made
-- again to carry repo_id, with the same rows.

DROP VIEW ledger_rows;

CREATE VIEW ledger_rows WITH (security_invoker = true) AS
SELECT f.*,
    (SELECT count(*) FROM focus_rows o
        WHERE o.tenant_id = f.tenant_id AND o.row_id = f.row_id AND o.run_identity = 'token_verified') > 1 AS contested,
    EXISTS (
        SELECT FROM focus_rows u
        WHERE u.tenant_id = f.tenant_id AND u.row_id = f.row_id AND u.run_identity <> 'token_verified')
    OR (f.sku_meter LIKE 'cache\_write\_%' AND EXISTS (
        SELECT FROM request_write_ids w
        JOIN request_write_ids s ON s.tenant_id = w.tenant_id AND s.request_key = w.request_key
        JOIN focus_rows u ON u.tenant_id = s.tenant_id AND u.row_id = s.row_id AND u.run_identity <> 'token_verified'
        WHERE w.tenant_id = f.tenant_id AND w.row_id = f.row_id)) AS outranked
FROM focus_rows f
WHERE f.run_identity = 'token_verified'
UNION ALL
SELECT f.*,
    false AS contested,
    false AS outranked
FROM focus_rows f
WHERE f.run_identity <> 'token_verified'
    AND NOT EXISTS (
        SELECT FROM focus_rows v
        WHERE v.tenant_id = f.tenant_id AND v.row_id = f.row_id AND v.run_identity = 'token_verified')
    AND NOT EXISTS (
        SELECT FROM request_write_ids w
        JOIN request_write_ids s ON s.tenant_id = w.tenant_id AND s.request_key = w.request_key
        JOIN focus_rows v ON v.tenant_id = s.tenant_id AND v.row_id = s.row_id AND v.run_identity = 'token_verified'
        WHERE w.tenant_id = f.tenant_id AND w.row_id = f.row_id);

GRANT SELECT ON ledger_rows TO costroid_app;
