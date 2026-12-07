package store

import (
	"context"
	"slices"
	"sync"

	"github.com/ownlabs-dev/ablage"
)

// catalogStore is the ablage store OwnCMS's data lives in, remembering
// every table declared on it: OwnCMS's own, sesam's and those of the
// sesam plugins internal/control sets up. Dump and Load need them all.
// It passes the optional interfaces of ablage on.
type catalogStore struct {
	ablage.Store
	mu     sync.Mutex
	tables []ablage.Table
}

var (
	_ ablage.Aggregator     = (*catalogStore)(nil)
	_ ablage.UniqueUpserter = (*catalogStore)(nil)
)

func (c *catalogStore) Declare(tables ...ablage.Table) error {
	if err := c.Store.Declare(tables...); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range tables {
		if !slices.ContainsFunc(c.tables, func(x ablage.Table) bool { return x.Name == t.Name }) {
			c.tables = append(c.tables, t)
		}
	}
	return nil
}

// Tables returns the declared tables, each after those it references.
func (c *catalogStore) Tables() ([]ablage.Table, error) {
	c.mu.Lock()
	list := slices.Clone(c.tables)
	c.mu.Unlock()
	var cat ablage.Catalog
	if err := cat.Declare(list...); err != nil {
		return nil, err
	}
	return cat.Tables()
}

func (c *catalogStore) Aggregate(ctx context.Context, table string, a ablage.Aggregation) ([]ablage.Row, error) {
	return ablage.Aggregate(ctx, c.Store, table, a)
}

func (c *catalogStore) UpsertOn(ctx context.Context, table string, on []string, row, update ablage.Row, where ablage.Cond) (bool, error) {
	return ablage.UpsertOn(ctx, c.Store, table, on, row, update, where)
}
