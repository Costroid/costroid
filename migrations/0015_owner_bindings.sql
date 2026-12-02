-- An owner is bound by the number its CI token states: GitHub's
-- repository_owner_id, GitLab's namespace_id. The number stays with the
-- account, and a login can be given up and taken by someone else. A key is the
-- host, '#' and the number, such as github.com#7204411. '#' is in no host name
-- and no login, so a key is never a login.
CREATE TABLE owner_bindings (
    binding_key      text PRIMARY KEY CHECK (binding_key ~ '^[a-z0-9.-]+#[1-9][0-9]{0,19}$'),
    tenant_id        uuid NOT NULL REFERENCES tenants (id),
    -- carried_from is the login binding, host:login, whose first token stated
    -- this number. It is empty for a number the operator stated.
    carried_from     text REFERENCES tenant_bindings (owner_key),
    -- login_when_bound is the name that token stated, a login on GitHub and a
    -- namespace's path on GitLab, for a person to read. Nothing matches it.
    login_when_bound text,
    bound_at         timestamptz NOT NULL DEFAULT now(),
    CHECK (carried_from IS NULL OR login_when_bound IS NOT NULL)
);

-- A login binding carries one number for each name under it: the login on
-- GitHub, and on GitLab the login's namespace and each namespace below it.
CREATE UNIQUE INDEX owner_bindings_carried ON owner_bindings (carried_from, login_when_bound)
    WHERE carried_from IS NOT NULL;

ALTER TABLE owner_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE owner_bindings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON owner_bindings
    USING (tenant_id = costroid_tenant())
    WITH CHECK (tenant_id = costroid_tenant());
CREATE POLICY point_lookup ON owner_bindings FOR SELECT
    USING (binding_key = costroid_lookup());

-- A binding stated at start joins the one tenant the ledger holds, so the
-- migration role reads every tenant's id. It owns the table and could lift its
-- policies anyway. The application role reads no tenant this way.
CREATE POLICY migration_role_reads_tenants ON tenants FOR SELECT TO CURRENT_USER
    USING (true);

-- costroid_pin_owner carries a login binding over to the number of the first
-- verified token that states it. It answers no row when no login binding holds
-- login_key, or when the name or the key is not under it. Otherwise it answers
-- the binding's tenant and the key the name is pinned to: new_key, with pinned
-- true, when this call pinned it; the key held, when the name was pinned
-- before; and an empty key when new_key is another tenant's. The login row is
-- locked, so two tokens racing to pin one name pin one number. The caller's
-- lookup and tenant settings are put back before it returns.
CREATE FUNCTION costroid_pin_owner(login_key text, carried_name text, new_key text)
    RETURNS TABLE (tenant uuid, held_key text, pinned boolean)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
DECLARE
    login        text := substr(login_key, strpos(login_key, ':') + 1);
    prior_lookup text := coalesce(current_setting('costroid.lookup', true), '');
    prior_tenant text := coalesce(current_setting('costroid.tenant_id', true), '');
BEGIN
    IF strpos(login_key, ':') = 0
       OR split_part(login_key, ':', 1) <> split_part(new_key, '#', 1)
       OR NOT (carried_name = login OR starts_with(carried_name, login || '/')) THEN
        RETURN;
    END IF;
    PERFORM set_config('costroid.lookup', login_key, true);
    SELECT b.tenant_id INTO tenant FROM tenant_bindings b WHERE b.owner_key = login_key;
    IF FOUND THEN
        PERFORM set_config('costroid.lookup', '', true);
        PERFORM set_config('costroid.tenant_id', tenant::text, true);
        PERFORM 1 FROM tenant_bindings b WHERE b.owner_key = login_key FOR UPDATE;
        pinned := false;
        SELECT o.binding_key INTO held_key FROM owner_bindings o
            WHERE o.carried_from = login_key AND o.login_when_bound = carried_name;
        IF NOT FOUND THEN
            INSERT INTO owner_bindings (binding_key, tenant_id, carried_from, login_when_bound)
                VALUES (new_key, tenant, login_key, carried_name)
                ON CONFLICT (binding_key) DO NOTHING;
            IF FOUND THEN
                held_key := new_key;
                pinned := true;
            ELSE
                SELECT o.binding_key INTO held_key FROM owner_bindings o WHERE o.binding_key = new_key;
            END IF;
        END IF;
    END IF;
    PERFORM set_config('costroid.lookup', prior_lookup, true);
    PERFORM set_config('costroid.tenant_id', prior_tenant, true);
    IF tenant IS NOT NULL THEN
        RETURN NEXT;
    END IF;
END
$$;

REVOKE ALL ON FUNCTION costroid_pin_owner(text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION costroid_pin_owner(text, text, text) TO costroid_app;
GRANT SELECT ON owner_bindings TO costroid_app;
