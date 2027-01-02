package callbacks_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/utils/tests"
)

type recordingConnector struct {
	mu      sync.Mutex
	queries []string
}

func (c *recordingConnector) Connect(context.Context) (driver.Conn, error) {
	return &recordingConn{connector: c}, nil
}

func (c *recordingConnector) Driver() driver.Driver {
	return nil
}

func (c *recordingConnector) record(query string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.queries = append(c.queries, query)
}

func (c *recordingConnector) Queries() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.queries))
	copy(out, c.queries)
	return out
}

type recordingConn struct {
	connector *recordingConnector
}

func (c *recordingConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}

func (c *recordingConn) Close() error {
	return nil
}

func (c *recordingConn) Begin() (driver.Tx, error) {
	return nil, errors.New("not implemented")
}

func (c *recordingConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.connector.record(query)
	return &emptyRows{}, nil
}

type emptyRows struct{}

func (r *emptyRows) Columns() []string {
	return []string{"count"}
}

func (r *emptyRows) Close() error {
	return nil
}

func (r *emptyRows) Next([]driver.Value) error {
	return io.EOF
}

func openRecordingDB(t *testing.T) (*gorm.DB, *recordingConnector) {
	t.Helper()

	connector := &recordingConnector{}
	sqlDB := sql.OpenDB(connector)
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	db, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{
		ConnPool:             sqlDB,
		DisableAutomaticPing: true,
		Logger:               logger.Discard,
	})
	if err != nil {
		t.Fatalf("failed to open gorm db: %v", err)
	}

	return db, connector
}

func makeExplicitAccountJoin() clause.Join {
	return clause.Join{
		Type:  clause.LeftJoin,
		Table: clause.Table{Name: "accounts"},
		ON: clause.Where{
			Exprs: []clause.Expression{
				clause.Eq{
					Column: clause.Column{Table: "accounts", Name: "user_id"},
					Value:  clause.Column{Table: clause.CurrentTable, Name: "id"},
				},
			},
		},
	}
}

func assertFromJoinTables(t *testing.T, tx *gorm.DB, wantTables []string) {
	t.Helper()

	var gotTables []string
	if from, ok := tx.Statement.Clauses["FROM"].Expression.(clause.From); ok {
		gotTables = make([]string, 0, len(from.Joins))
		for _, j := range from.Joins {
			gotTables = append(gotTables, j.Table.Name)
		}
	}

	if len(gotTables) != len(wantTables) {
		t.Fatalf("expected FROM join tables %v, got %v", wantTables, gotTables)
	}
	for i := range wantTables {
		if gotTables[i] != wantTables[i] {
			t.Fatalf("expected FROM join tables %v, got %v", wantTables, gotTables)
		}
	}
}

func assertQueriesContainOnce(t *testing.T, queries, tokens []string) {
	t.Helper()

	if len(queries) != 2 {
		t.Fatalf("expected 2 executed queries, got %d", len(queries))
	}
	for qIdx, q := range queries {
		for _, token := range tokens {
			if got := strings.Count(q, token); got != 1 {
				t.Errorf("query #%d: expected %q to appear once, got %d in SQL: %s", qIdx+1, token, got, q)
			}
		}
	}
}

func TestAfterQueryTrimsNestedJoinsOnReuse(t *testing.T) {
	testCases := []struct {
		name           string
		joinPath       string
		preloadPath    string
		expectedTokens []string
	}{
		{
			name:     "two-level nested join",
			joinPath: "Manager.Company",
			expectedTokens: []string{
				"LEFT JOIN `users` `Manager`",
				"LEFT JOIN `companies` `Manager__Company`",
			},
		},
		{
			name:     "three-level nested join",
			joinPath: "Manager.NamedPet.Toy",
			expectedTokens: []string{
				"LEFT JOIN `users` `Manager`",
				"LEFT JOIN `pets` `Manager__NamedPet`",
				"LEFT JOIN `toys` `Manager__NamedPet__Toy`",
			},
		},
		{
			name:        "nested join with preload",
			joinPath:    "Manager.Company",
			preloadPath: "Manager.Team",
			expectedTokens: []string{
				"LEFT JOIN `users` `Manager`",
				"LEFT JOIN `companies` `Manager__Company`",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db, connector := openRecordingDB(t)

			tx := db.Model(&tests.User{}).Joins(tc.joinPath)
			if tc.preloadPath != "" {
				tx = tx.Preload(tc.preloadPath)
			}

			var count int64
			if err := tx.Count(&count).Error; err != nil {
				t.Fatalf("Count failed: %v", err)
			}
			assertFromJoinTables(t, tx, nil)

			var users []tests.User
			if err := tx.Find(&users).Error; err != nil {
				t.Fatalf("Find failed: %v", err)
			}
			assertFromJoinTables(t, tx, nil)

			assertQueriesContainOnce(t, connector.Queries(), tc.expectedTokens)
		})
	}
}

func TestAfterQueryPreservesExplicitFromJoinsWithDuplicateRelations(t *testing.T) {
	db, connector := openRecordingDB(t)

	tx := db.Model(&tests.User{}).
		Clauses(clause.From{Joins: []clause.Join{makeExplicitAccountJoin()}}).
		Joins("Manager").
		Joins("Manager")

	var count int64
	if err := tx.Count(&count).Error; err != nil {
		t.Fatalf("Count failed: %v", err)
	}
	assertFromJoinTables(t, tx, []string{"accounts"})

	var users []tests.User
	if err := tx.Find(&users).Error; err != nil {
		t.Fatalf("Find failed: %v", err)
	}
	assertFromJoinTables(t, tx, []string{"accounts"})

	assertQueriesContainOnce(t, connector.Queries(), []string{
		"LEFT JOIN `accounts`",
		"LEFT JOIN `users` `Manager`",
	})
}

func TestAfterQueryPreservesExplicitFromJoinsOnPreExistingError(t *testing.T) {
	db, _ := openRecordingDB(t)

	tx := db.Model(&tests.User{}).
		Clauses(clause.From{Joins: []clause.Join{makeExplicitAccountJoin()}}).
		Joins("Manager")
	tx.Error = errors.New("pre-existing error")

	var users []tests.User
	_ = tx.Find(&users)

	assertFromJoinTables(t, tx, []string{"accounts"})
}

func TestAfterQueryConcurrentSessionsWithExplicitFromJoins(t *testing.T) {
	db, _ := openRecordingDB(t)

	baseJoins := make([]clause.Join, 1, 4)
	baseJoins[0] = makeExplicitAccountJoin()
	base := db.Model(&tests.User{}).
		Clauses(clause.From{Joins: baseJoins}).
		Joins("Manager.Company").
		Session(&gorm.Session{})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var users []tests.User
			if err := base.Session(&gorm.Session{}).Find(&users).Error; err != nil {
				t.Errorf("concurrent Find failed: %v", err)
			}
		}()
	}
	wg.Wait()
}
