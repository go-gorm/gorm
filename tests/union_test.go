package tests_test

import (
	"regexp"
	"sort"
	"testing"

	"gorm.io/gorm"
	. "gorm.io/gorm/utils/tests"
)

func TestUnion(t *testing.T) {
	if DB.Dialector.Name() == "sqlserver" {
		t.Skip("skip sqlserver as its dialector doesn't build UNION clause")
	}

	users := []User{
		*GetUser("union_1", Config{}),
		*GetUser("union_2", Config{}),
		*GetUser("union_3", Config{}),
	}
	users[0].Age, users[1].Age, users[2].Age = 10, 20, 30
	if err := DB.Create(&users).Error; err != nil {
		t.Fatalf("failed to create users, got error: %v", err)
	}

	var names []string
	if err := DB.Model(&User{}).Select("name").Where("name = ?", "union_1").
		Union(DB.Model(&User{}).Select("name").Where("name IN ?", []string{"union_1", "union_3"})).
		Order("name").Pluck("name", &names).Error; err != nil {
		t.Fatalf("failed to query with union, got error: %v", err)
	}
	AssertEqual(t, names, []string{"union_1", "union_3"})

	names = nil
	if err := DB.Model(&User{}).Select("name").Where("name = ?", "union_1").
		UnionAll(DB.Model(&User{}).Select("name").Where("name IN ?", []string{"union_1", "union_3"})).
		Pluck("name", &names).Error; err != nil {
		t.Fatalf("failed to query with union all, got error: %v", err)
	}
	sort.Strings(names)
	AssertEqual(t, names, []string{"union_1", "union_1", "union_3"})

	var results []User
	if err := DB.Where("name = ?", "union_1").
		Union(DB.Model(&User{}).Where("name = ?", "union_2")).
		UnionAll("SELECT * FROM users WHERE name = ? AND deleted_at IS NULL", "union_3").
		Order("age desc").Limit(2).Find(&results).Error; err != nil {
		t.Fatalf("failed to query with mixed unions, got error: %v", err)
	}
	if len(results) != 2 || results[0].Name != "union_3" || results[1].Name != "union_2" {
		t.Errorf("expects union_3, union_2 ordered by age desc, got %+v", results)
	}

	var count int64
	if err := DB.Model(&User{}).Where("name = ?", "union_1").
		UnionAll(DB.Model(&User{}).Where("name LIKE ?", "union_%")).Count(&count).Error; err != nil {
		t.Fatalf("failed to count with union, got error: %v", err)
	}
	AssertEqual(t, count, int64(4))
}

func TestUnionToSQL(t *testing.T) {
	if DB.Dialector.Name() == "sqlserver" {
		t.Skip("skip sqlserver as its dialector doesn't build UNION clause")
	}

	sql := DB.ToSQL(func(tx *gorm.DB) *gorm.DB {
		return tx.Model(&User{}).Select("name").Where("age > ?", 10).
			Union(DB.Model(&User{}).Select("name").Where("age < ?", 5)).
			UnionAll(DB.Table("pets").Select("name")).
			Order("name").Limit(10).Find(&[]User{})
	})

	expected := `SELECT .name. FROM .users. WHERE age > 10 AND .users.\..deleted_at. IS NULL ` +
		`UNION SELECT .name. FROM .users. WHERE age < 5 AND .users.\..deleted_at. IS NULL ` +
		`UNION ALL SELECT .?name.? FROM .pets. ORDER BY .?name.? LIMIT 10`
	if !regexp.MustCompile(expected).MatchString(sql) {
		t.Errorf("unexpected union sql, got %v", sql)
	}
}
