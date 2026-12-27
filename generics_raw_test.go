package gorm_test

import (
	"context"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestGenericsRawQueriesAreIndependent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db failed: %v", err)
	}

	type user struct {
		Name string
	}
	users := gorm.G[user](db)
	first := users.Raw("SELECT ? AS name", "Alice")
	second := users.Raw("SELECT ? AS name", "Bob")

	for want, query := range map[string]gorm.ExecInterface[user]{"Alice": first, "Bob": second} {
		got, err := query.Find(context.Background())
		if err != nil {
			t.Fatalf("query failed: %v", err)
		}
		if len(got) != 1 || got[0].Name != want {
			t.Fatalf("expected %q, got %v", want, got)
		}
	}
}
