package postgres

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMigrationsInNameOrder(t *testing.T) {
	ms, err := Migrations(fstest.MapFS{
		"002_index.sql":  {Data: []byte("-- An index.\n" + NoTransactionMarker + " (concurrently refuses one)\ncreate index concurrently i on t (x);\n")},
		"000_schema.sql": {Data: []byte("create table t (x int);")},
		"001_column.sql": {Data: []byte("alter table t add y int;")},
		"README.md":      {Data: []byte("not a migration")},
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range ms {
		names = append(names, m.Name)
	}
	if len(ms) != 3 || names[0] != "000_schema" || names[1] != "001_column" || names[2] != "002_index" {
		t.Fatalf("names = %v", names)
	}
	if ms[0].NoTransaction || ms[1].NoTransaction || !ms[2].NoTransaction {
		t.Errorf("no-transaction marks = %v %v %v", ms[0].NoTransaction, ms[1].NoTransaction, ms[2].NoTransaction)
	}
	if p := Pending(ms, map[string]bool{"000_schema": true}); len(p) != 2 || p[0].Name != "001_column" {
		t.Errorf("pending = %+v", p)
	}
}

func TestTheStarterMigrationsRead(t *testing.T) {
	ms, err := Migrations(os.DirFS("../../../migrations"))
	if err != nil || len(ms) == 0 || ms[0].Name != "000_schema" {
		t.Fatalf("migrations/ = %+v, %v", ms, err)
	}
}

// TestMigrateAgainstPostgres needs a database it may change: set
// TEST_DATABASE_URL (e.g. a throwaway container) to run it.
func TestMigrateAgainstPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	for _, q := range []string{"drop table if exists schema_migrations, t", "drop function if exists double_x"} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	files := fstest.MapFS{
		"000_schema.sql": {Data: []byte("create table t (x int);\ninsert into t values (1), (2);")},
		// Several statements, one with a body that holds semicolons.
		"001_function.sql": {Data: []byte("alter table t add y int;\n" +
			"create function double_x() returns void language plpgsql as $$ begin update t set y = 2 * x; end; $$;\n" +
			"select double_x();")},
		"002_index.sql": {Data: []byte(NoTransactionMarker + "\ncreate index concurrently if not exists t_y on t (y);")},
	}
	// Replicas starting together: each migration is applied once.
	var wg sync.WaitGroup
	errs := make([]error, 3)
	for i := range errs {
		wg.Add(1)
		go func() { defer wg.Done(); errs[i] = Migrate(ctx, db, files, quiet) }()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var applied, doubled int
	if err := db.QueryRow(ctx, "select count(*) from schema_migrations").Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, "select sum(y) from t").Scan(&doubled); err != nil {
		t.Fatal(err)
	}
	if applied != 3 || doubled != 6 {
		t.Fatalf("applied %d migrations, sum(y) = %d", applied, doubled)
	}
	// A migration that fails changes nothing, isn't recorded, and stops
	// the start; fixed, it's applied on the next one.
	files["003_broken.sql"] = &fstest.MapFile{Data: []byte("alter table t add z int;\nselect no_such_column from t;")}
	if err := Migrate(ctx, db, files, quiet); err == nil {
		t.Fatal("a broken migration was applied")
	}
	var hasZ bool
	if err := db.QueryRow(ctx, "select exists (select 1 from information_schema.columns where table_name = 't' and column_name = 'z')").Scan(&hasZ); err != nil {
		t.Fatal(err)
	}
	if hasZ {
		t.Error("the broken migration's first statement stayed")
	}
	files["003_broken.sql"] = &fstest.MapFile{Data: []byte("alter table t add z int;")}
	if err := Migrate(ctx, db, files, quiet); err != nil {
		t.Fatal(err)
	}
}
