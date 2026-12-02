package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Repo is the repository a read is of: Name, its host and path, and ID, the
// number its host gives it, which a verified CI token states. The id stays
// with the repository through a rename of it or of its owner, and the name
// does not.
//
// A read of a Repo with an ID takes every name the id has carried in the
// tenant, and of what those names hold, every statement that keeps this id
// or keeps none. A statement that keeps another id is another repository's,
// one that took a name this repository gave up or gave up a name it took. A
// Repo without an ID, as an ingest key names one, reads its name alone,
// whatever ids its statements keep.
type Repo struct {
	Name string
	ID   string
}

const (
	// namesOfID reads the names a repository's id has carried in the tenant.
	namesOfID = `SELECT repo FROM repository_names WHERE host = $1 AND repo_id = $2`
	// recordName keeps a pair of a repository's id and a name it carries.
	recordName = `
INSERT INTO repository_names (tenant_id, host, repo_id, repo)
VALUES (costroid_tenant(), $1, $2, $3)
ON CONFLICT DO NOTHING`
)

// host is the host the repository's name starts with.
func (r Repo) host() string {
	host, _, _ := strings.Cut(r.Name, "/")
	return host
}

// names lists the names a read of the repository takes: its own, and every
// name its id has carried in the tenant the transaction names.
func (r Repo) names(ctx context.Context, tx pgx.Tx) ([]string, error) {
	names := []string{r.Name}
	if r.ID == "" {
		return names, nil
	}
	rows, err := tx.Query(ctx, namesOfID, r.host(), r.ID)
	if err != nil {
		return nil, fmt.Errorf("store: read the names of repository %s: %w", r.ID, err)
	}
	var name string
	_, err = pgx.ForEachRow(rows, []any{&name}, func() error {
		if name != r.Name {
			names = append(names, name)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store: read the names of repository %s: %w", r.ID, err)
	}
	return names, nil
}

// record keeps that the repository's id carries its name in the tenant the
// transaction names. A Repo without both keeps nothing.
func (r Repo) record(ctx context.Context, tx pgx.Tx, tenant TenantID) error {
	if r.Name == "" || r.ID == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, setTenant(tenant)); err != nil {
		return fmt.Errorf("store: set tenant: %w", err)
	}
	if _, err := tx.Exec(ctx, recordName, r.host(), r.ID, r.Name); err != nil {
		return fmt.Errorf("store: keep the name of repository %s: %w", r.ID, err)
	}
	return nil
}

// emptyAsNull is an id as a statement keeps it, and as a read leaves other
// ids' statements out by: NULL for none, which in a read leaves none out.
func emptyAsNull(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

// sameRepository reports whether two statements name one repository: by
// their ids when both keep one, which follow a rename, and by their names
// otherwise.
func sameRepository(name, id, otherName, otherID string) bool {
	if id != "" && otherID != "" {
		return id == otherID
	}
	return name == otherName
}
