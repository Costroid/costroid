package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const bindingLookup = `SELECT tenant_id::text FROM owner_bindings WHERE binding_key = $1`

// Owner is the owner of a verified CI token's repository, as the token states
// it.
type Owner struct {
	// Host is the SCM host.
	Host string
	// ID is the number the token gives the owner, and Name the path it
	// numbers: the login on GitHub, the project's namespace on GitLab.
	ID, Name string
	// Login is the first segment of the repository's path, which a ledger
	// that bound owners by login holds. Empty, the owner is found by its id
	// alone.
	Login string
	// Carry says the command line states the binding of Login, so a token of
	// it may carry that binding over to its id. Without it a binding of the
	// login is never pinned, and its token answers ErrLoginNotStated.
	Carry bool
	// Repository is the token's repository, by its name and its id. A token
	// that finds its tenant keeps that the id carries the name there, so the
	// repository's reads follow its renames. An owner that anything but a
	// verified CI token states, such as a webhook's delivery, names none.
	Repository Repo
}

// ErrLoginNotStated refuses a token whose id no binding holds, under a login
// the ledger holds a binding of that the command line does not state. Such a
// binding is carried over only while it is stated.
var ErrLoginNotStated = errors.New("store: the ledger holds a binding of the login, and the command line does not state it")

// Admission is how a token's owner found its tenant.
type Admission struct {
	Tenant TenantID
	// Pinned names the login binding, host:login, that this token carried
	// over to its owner's id. It is empty when the id was bound already.
	Pinned string
}

// LoginHeldError refuses a token whose login a binding has carried over to
// another owner's id. Either the login has changed hands, or another owner's
// token pinned it first.
type LoginHeldError struct {
	// Binding is the login binding, host:login.
	Binding string
	// HeldID is the id the binding holds for the token's name. It is empty
	// when the token's own id is bound to another tenant.
	HeldID string
}

func (e *LoginHeldError) Error() string {
	return fmt.Sprintf("store: %s is carried over to owner id %q", e.Binding, e.HeldID)
}

// TenantForOwnerID resolves a token's owner to its tenant by the owner's id.
// When no binding holds the id and the owner names a login the command line
// states, a binding of that login, which a ledger that bound owners by login
// holds, admits the token once: the token pins the binding's name to its id,
// and from then on only that id matches. A login binding pinned to another id
// answers *LoginHeldError, one the command line does not state
// ErrLoginNotStated, and an owner no binding holds ErrNotFound. A token
// admitted keeps, in the same transaction, that its repository's id carries
// its repository's name in the tenant. A token refused keeps nothing.
func (s *Store) TenantForOwnerID(ctx context.Context, owner Owner) (Admission, error) {
	var admission Admission
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if admission, err = admit(ctx, tx, owner); err != nil {
			return err
		}
		return owner.Repository.record(ctx, tx, admission.Tenant)
	})
	if err != nil {
		return Admission{}, err
	}
	return admission, nil
}

func admit(ctx context.Context, tx pgx.Tx, owner Owner) (Admission, error) {
	key := BindingKey(owner.Host, owner.ID)
	tenant, err := resolveTenant(ctx, tx, key, bindingLookup)
	if !errors.Is(err, ErrNotFound) || owner.Login == "" {
		return Admission{Tenant: tenant}, err
	}
	if !owner.Carry {
		_, err = resolveTenant(ctx, tx, LoginKey(owner.Host, owner.Login), ownerLookup)
		if err == nil {
			err = ErrLoginNotStated
		}
		return Admission{}, err
	}
	return pin(ctx, tx, owner, key)
}

func pin(ctx context.Context, tx pgx.Tx, owner Owner, key string) (Admission, error) {
	login := LoginKey(owner.Host, owner.Login)
	var tenant, held *string
	var pinned bool
	err := tx.QueryRow(ctx, `SELECT tenant::text, held_key, pinned FROM costroid_pin_owner($1, $2, $3)`,
		login, strings.ToLower(owner.Name), key).Scan(&tenant, &held, &pinned)
	if errors.Is(err, pgx.ErrNoRows) {
		return Admission{}, ErrNotFound
	}
	if err != nil {
		return Admission{}, fmt.Errorf("store: pin %s: %w", login, err)
	}
	if held == nil || *held != key {
		refused := &LoginHeldError{Binding: login}
		if held != nil {
			_, refused.HeldID, _ = strings.Cut(*held, "#")
		}
		return Admission{}, refused
	}
	id, err := ParseTenantID(*tenant)
	if err != nil {
		return Admission{}, err
	}
	admission := Admission{Tenant: id}
	if pinned {
		admission.Pinned = login
	}
	return admission, nil
}

// BindingKey is the key a binding of an owner's id is stored under: the host,
// '#' and the id.
func BindingKey(host, id string) string {
	return strings.ToLower(host) + "#" + id
}

// LoginBinding is a binding of an owner's login, which a ledger that bound
// owners by login holds, with each name its tokens pinned to an id.
type LoginBinding struct {
	// Key is host:login.
	Key  string
	Pins []Pin
}

// Pin is a name a login binding carried over to the id of its first token.
type Pin struct {
	Name, ID string
	At       time.Time
}

// LoginBindings reads the tenant's login bindings and their pins, in order.
func (s *Store) LoginBindings(ctx context.Context, tenant TenantID) ([]LoginBinding, error) {
	var bindings []LoginBinding
	err := s.inTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT b.owner_key, o.login_when_bound, o.binding_key, o.bound_at
			FROM tenant_bindings b
			LEFT JOIN owner_bindings o ON o.carried_from = b.owner_key
			ORDER BY b.owner_key, o.login_when_bound`)
		if err != nil {
			return err
		}
		var key string
		var name, binding *string
		var at *time.Time
		_, err = pgx.ForEachRow(rows, []any{&key, &name, &binding, &at}, func() error {
			if len(bindings) == 0 || bindings[len(bindings)-1].Key != key {
				bindings = append(bindings, LoginBinding{Key: key})
			}
			if binding != nil {
				_, id, _ := strings.Cut(*binding, "#")
				last := &bindings[len(bindings)-1]
				last.Pins = append(last.Pins, Pin{Name: *name, ID: id, At: *at})
			}
			return nil
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("store: read login bindings: %w", err)
	}
	return bindings, nil
}

// Tenants lists every tenant's id, through the owner role's connection, which
// alone may read them all.
func Tenants(ctx context.Context, ownerURL string) ([]TenantID, error) {
	var tenants []TenantID
	err := asOwner(ctx, ownerURL, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text FROM tenants ORDER BY created_at, id`)
		if err != nil {
			return err
		}
		var text string
		_, err = pgx.ForEachRow(rows, []any{&text}, func() error {
			tenant, err := ParseTenantID(text)
			tenants = append(tenants, tenant)
			return err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("store: list tenants: %w", err)
	}
	return tenants, nil
}

// Bind gives owners to a tenant that exists, through the owner role's
// connection. Each binding names an owner's id, and an id another binding
// holds fails it.
func Bind(ctx context.Context, ownerURL string, tenant TenantID, bindings []Binding) error {
	err := asOwner(ctx, ownerURL, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, setTenant(tenant)); err != nil {
			return err
		}
		return insertBindings(ctx, tx, tenant, bindings)
	})
	if err != nil {
		return fmt.Errorf("store: bind to tenant %s: %w", tenant, err)
	}
	return nil
}

// insertBindings writes each binding for the tenant the transaction names: an
// owner's id, or a login, as a ledger that bound owners by login holds one.
func insertBindings(ctx context.Context, tx pgx.Tx, tenant TenantID, bindings []Binding) error {
	for _, binding := range bindings {
		statement, key := `INSERT INTO owner_bindings (binding_key, tenant_id) VALUES ($1, $2)`, BindingKey(binding.Host, binding.ID)
		if binding.ID == "" {
			statement, key = `INSERT INTO tenant_bindings (owner_key, tenant_id) VALUES ($1, $2)`, LoginKey(binding.Host, binding.Owner)
		}
		if _, err := tx.Exec(ctx, statement, key, tenant.text); err != nil {
			return err
		}
	}
	return nil
}
