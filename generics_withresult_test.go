package gorm_test

import (
	"context"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type withResultUser struct {
	ID   uint
	Name string
}

func TestWithResultIncludesError(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db failed: %v", err)
	}
	if err := db.AutoMigrate(&withResultUser{}); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}

	ctx := context.Background()

	u := withResultUser{Name: "with-result-ok"}
	r := gorm.WithResult()
	if err := gorm.G[withResultUser](db, r).Create(ctx, &u); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if u.ID == 0 {
		t.Fatalf("expected ID to be set")
	}
	if r.Error != nil {
		t.Fatalf("unexpected result error: %v", r.Error)
	}
	if r.RowsAffected <= 0 {
		t.Fatalf("expected RowsAffected > 0, got %d", r.RowsAffected)
	}

	u2 := withResultUser{Name: "with-result-fail"}
	r2 := gorm.WithResult()
	if err := gorm.G[withResultUser](db, r2).Table("does_not_exist").Create(ctx, &u2); err == nil {
		t.Fatalf("expected error for missing table, got nil")
	}
	if r2.Error == nil {
		t.Fatalf("expected result error to be set for missing table")
	}
}

type m2mOwner struct {
	ID        uint
	Name      string
	Languages []m2mLanguage `gorm:"many2many:m2m_owner_languages;"`
}

type m2mLanguage struct {
	ID   uint
	Name string
}

func mustNoErr(t *testing.T, err error, msg string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", msg, err)
	}
}

func setupM2MOwnerDB(t *testing.T, dsn string) (*gorm.DB, [3]m2mOwner, [3]m2mLanguage) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	mustNoErr(t, err, "open db failed")
	mustNoErr(t, db.AutoMigrate(&m2mOwner{}, &m2mLanguage{}), "migrate failed")

	langs := [3]m2mLanguage{{Name: "Go"}, {Name: "Rust"}, {Name: "Zig"}}
	for i := range langs {
		mustNoErr(t, db.Create(&langs[i]).Error, "create language failed")
	}

	owners := [3]m2mOwner{
		{Name: "alice", Languages: []m2mLanguage{langs[0]}},
		{Name: "bob", Languages: []m2mLanguage{langs[1]}},
		{Name: "carol", Languages: []m2mLanguage{langs[2]}},
	}
	for i := range owners {
		mustNoErr(t, db.Create(&owners[i]).Error, "create owner failed")
	}
	return db, owners, langs
}

func assertLangNames(t *testing.T, db *gorm.DB, langs [3]m2mLanguage, want [3]string) {
	t.Helper()
	for i, l := range langs {
		var got m2mLanguage
		mustNoErr(t, db.First(&got, l.ID).Error, "query language failed")
		if got.Name != want[i] {
			t.Fatalf("language[%d]: expected %q, got %q", i, want[i], got.Name)
		}
	}
}

func assertM2MCounts(t *testing.T, db *gorm.DB, owners [3]m2mOwner, want [3]int64) {
	t.Helper()
	for i := range owners {
		if got := db.Model(&owners[i]).Association("Languages").Count(); got != want[i] {
			t.Fatalf("owner[%d]: expected %d languages, got %d", i, want[i], got)
		}
	}
}

func TestGenericsMany2ManyPreservesOwnerWhere(t *testing.T) {
	ctx := context.Background()
	db, owners, langs := setupM2MOwnerDB(t, "file:m2m_owner_where?mode=memory&cache=shared")

	// 1. OpUpdate scoped to owners[0] must only update owners[0]'s related languages.
	_, err := gorm.G[m2mOwner](db).Where("id = ?", owners[0].ID).
		Set(clause.Association{
			Association: "Languages",
			Type:        clause.OpUpdate,
			Set:         clause.Assignments(map[string]any{"name": "Golang"}),
		}).Update(ctx)
	mustNoErr(t, err, "m2m OpUpdate failed")
	assertLangNames(t, db, langs, [3]string{"Golang", "Rust", "Zig"})

	// 2. OpUnlink scoped to owners[0] must leave owners[1] and owners[2] intact.
	_, err = gorm.G[m2mOwner](db).Where("id = ?", owners[0].ID).
		Set(clause.Association{
			Association: "Languages",
			Type:        clause.OpUnlink,
		}).Update(ctx)
	mustNoErr(t, err, "m2m OpUnlink failed")
	assertM2MCounts(t, db, owners, [3]int64{0, 1, 1})

	// 3. Where(...).Or(...) must preserve boolean precedence with join correlation.
	_, err = gorm.G[m2mOwner](db).Where("id = ?", owners[0].ID).Or("id = ?", owners[1].ID).
		Set(clause.Association{
			Association: "Languages",
			Type:        clause.OpUnlink,
		}).Update(ctx)
	mustNoErr(t, err, "m2m OpUnlink with Or failed")
	assertM2MCounts(t, db, owners, [3]int64{0, 0, 1})
}
