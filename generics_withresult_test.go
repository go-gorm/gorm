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

func TestGenericsMany2ManyPreservesOwnerWhere(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:m2m_owner_where?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db failed: %v", err)
	}
	if err := db.AutoMigrate(&m2mOwner{}, &m2mLanguage{}); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}

	ctx := context.Background()
	goLang := m2mLanguage{Name: "Go"}
	rustLang := m2mLanguage{Name: "Rust"}
	zigLang := m2mLanguage{Name: "Zig"}
	for _, l := range []*m2mLanguage{&goLang, &rustLang, &zigLang} {
		if err := db.Create(l).Error; err != nil {
			t.Fatalf("create language failed: %v", err)
		}
	}

	u1 := m2mOwner{Name: "alice", Languages: []m2mLanguage{goLang}}
	u2 := m2mOwner{Name: "bob", Languages: []m2mLanguage{rustLang}}
	u3 := m2mOwner{Name: "carol", Languages: []m2mLanguage{zigLang}}
	for _, u := range []*m2mOwner{&u1, &u2, &u3} {
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("create owner failed: %v", err)
		}
	}

	// 1. OpUpdate scoped to u1 must only update u1's related languages, not u2 or u3.
	if _, err := gorm.G[m2mOwner](db).Where("id = ?", u1.ID).
		Set(clause.Association{
			Association: "Languages",
			Type:        clause.OpUpdate,
			Set:         clause.Assignments(map[string]any{"name": "Golang"}),
		}).Update(ctx); err != nil {
		t.Fatalf("m2m OpUpdate failed: %v", err)
	}

	var gotGo, gotRust, gotZig m2mLanguage
	db.First(&gotGo, goLang.ID)
	db.First(&gotRust, rustLang.ID)
	db.First(&gotZig, zigLang.ID)
	if gotGo.Name != "Golang" {
		t.Fatalf("expected u1 language to be updated to Golang, got %q", gotGo.Name)
	}
	if gotRust.Name != "Rust" {
		t.Fatalf("expected u2 language to remain Rust, got %q", gotRust.Name)
	}
	if gotZig.Name != "Zig" {
		t.Fatalf("expected u3 language to remain Zig, got %q", gotZig.Name)
	}

	// 2. OpUnlink scoped to u1 must only unlink u1, leaving u2 and u3 intact.
	if _, err := gorm.G[m2mOwner](db).Where("id = ?", u1.ID).
		Set(clause.Association{
			Association: "Languages",
			Type:        clause.OpUnlink,
		}).Update(ctx); err != nil {
		t.Fatalf("m2m OpUnlink failed: %v", err)
	}

	if got := db.Model(&u1).Association("Languages").Count(); got != 0 {
		t.Fatalf("expected u1 to have 0 languages after unlink, got %d", got)
	}
	if got := db.Model(&u2).Association("Languages").Count(); got != 1 {
		t.Fatalf("expected u2 to keep 1 language after u1 unlink, got %d", got)
	}
	if got := db.Model(&u3).Association("Languages").Count(); got != 1 {
		t.Fatalf("expected u3 to keep 1 language after u1 unlink, got %d", got)
	}

	// 3. Where(...).Or(...) on owners must preserve boolean precedence with the join correlation.
	if _, err := gorm.G[m2mOwner](db).Where("id = ?", u1.ID).Or("id = ?", u2.ID).
		Set(clause.Association{
			Association: "Languages",
			Type:        clause.OpUnlink,
		}).Update(ctx); err != nil {
		t.Fatalf("m2m OpUnlink with Or failed: %v", err)
	}
	if got := db.Model(&u2).Association("Languages").Count(); got != 0 {
		t.Fatalf("expected u2 to have 0 languages after Where/Or unlink, got %d", got)
	}
	if got := db.Model(&u3).Association("Languages").Count(); got != 1 {
		t.Fatalf("expected u3 to keep 1 language after Where/Or unlink of u1/u2, got %d", got)
	}
}
