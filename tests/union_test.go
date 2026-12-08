package tests_test

import (
	"database/sql"
	"errors"
	"regexp"
	"sort"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/utils"
	. "gorm.io/gorm/utils/tests"
)

func TestUnion(t *testing.T) {
	if !utils.Contains(DB.Callback().Query().Clauses, "UNION") {
		t.Skipf("skip %v as its dialector doesn't build UNION clause", DB.Dialector.Name())
	}

	users := []User{
		*GetUser("union_1", Config{Pets: 1}),
		*GetUser("union_2", Config{Pets: 1}),
		*GetUser("union_3", Config{Pets: 1}),
	}
	users[0].Age, users[1].Age, users[2].Age = 10, 20, 30
	if err := DB.Create(&users).Error; err != nil {
		t.Fatalf("failed to create users, got error: %v", err)
	}

	t.Run("Union", func(t *testing.T) {
		var names []string
		if err := DB.Model(&User{}).Select("name").Where("name = ?", "union_1").
			Union(DB.Model(&User{}).Select("name").Where("name IN ?", []string{"union_1", "union_3"})).
			Order("name").Pluck("name", &names).Error; err != nil {
			t.Fatalf("failed to query with union, got error: %v", err)
		}
		AssertEqual(t, names, []string{"union_1", "union_3"})
	})

	t.Run("UnionAll", func(t *testing.T) {
		var names []string
		if err := DB.Model(&User{}).Select("name").Where("name = ?", "union_1").
			UnionAll(DB.Model(&User{}).Select("name").Where("name IN ?", []string{"union_1", "union_3"})).
			Pluck("name", &names).Error; err != nil {
			t.Fatalf("failed to query with union all, got error: %v", err)
		}
		sort.Strings(names)
		AssertEqual(t, names, []string{"union_1", "union_1", "union_3"})
	})

	t.Run("MixedWithRawSQL", func(t *testing.T) {
		var results []User
		if err := DB.Where("name = ?", "union_1").
			Union(DB.Model(&User{}).Where("name = ?", "union_2")).
			UnionAll("SELECT * FROM users WHERE name = @name AND deleted_at IS NULL", sql.Named("name", "union_3")).
			Order("age desc").Limit(2).Find(&results).Error; err != nil {
			t.Fatalf("failed to query with mixed unions, got error: %v", err)
		}
		if len(results) != 2 || results[0].Name != "union_3" || results[1].Name != "union_2" {
			t.Errorf("expects union_3, union_2 ordered by age desc, got %+v", results)
		}
	})

	t.Run("Count", func(t *testing.T) {
		var count int64
		if err := DB.Model(&User{}).Where("name = ?", "union_1").
			UnionAll(DB.Model(&User{}).Where("name LIKE ?", "union_%")).Count(&count).Error; err != nil {
			t.Fatalf("failed to count with union, got error: %v", err)
		}
		AssertEqual(t, count, int64(4))
	})

	t.Run("FirstAndLast", func(t *testing.T) {
		var first, last User
		if err := DB.Where("name = ?", "union_2").Union(DB.Model(&User{}).Where("name = ?", "union_3")).First(&first).Error; err != nil {
			t.Fatalf("failed to query first with union, got error: %v", err)
		}
		AssertEqual(t, first.ID, users[1].ID)

		if err := DB.Where("name = ?", "union_1").Union(DB.Model(&User{}).Where("name = ?", "union_2")).Last(&last).Error; err != nil {
			t.Fatalf("failed to query last with union, got error: %v", err)
		}
		AssertEqual(t, last.ID, users[1].ID)

		// user specified order goes before primary key
		first = User{}
		if err := DB.Where("name = ?", "union_2").Union(DB.Model(&User{}).Where("name = ?", "union_3")).
			Order("age desc").First(&first).Error; err != nil {
			t.Fatalf("failed to query first with union and order, got error: %v", err)
		}
		AssertEqual(t, first.ID, users[2].ID)
	})

	t.Run("PrimaryKeyOfDest", func(t *testing.T) {
		// the primary key condition applies to the combined result, not only the first query
		user := User{}
		user.ID = users[2].ID
		if err := DB.Where("name = ?", "union_1").Union(DB.Model(&User{}).Where("name = ?", "union_3")).
			Find(&user).Error; err != nil {
			t.Fatalf("failed to query with union, got error: %v", err)
		}
		AssertEqual(t, user.Name, "union_3")

		user = User{}
		user.ID = users[1].ID
		if err := DB.Where("name = ?", "union_1").Union(DB.Model(&User{}).Where("name = ?", "union_3")).
			Take(&user).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Errorf("expects ErrRecordNotFound as union_2 is not in the combined result, got %v", err)
		}
	})

	t.Run("FindInBatches", func(t *testing.T) {
		var (
			results []User
			names   []string
			batches int
		)
		if err := DB.Where("name = ?", "union_1").
			UnionAll(DB.Model(&User{}).Where("name IN ?", []string{"union_2", "union_3"})).
			FindInBatches(&results, 2, func(tx *gorm.DB, batch int) error {
				if batches++; batches > 2 {
					return errors.New("too many batches")
				}
				for _, u := range results {
					names = append(names, u.Name)
				}
				return nil
			}).Error; err != nil {
			t.Fatalf("failed to find in batches with union, got error: %v", err)
		}
		AssertEqual(t, batches, 2)
		AssertEqual(t, names, []string{"union_1", "union_2", "union_3"})
	})

	t.Run("Preload", func(t *testing.T) {
		var results []User
		if err := DB.Preload("Pets").Where("name = ?", "union_1").
			Union(DB.Model(&User{}).Where("name = ?", "union_2")).Order("id").Find(&results).Error; err != nil {
			t.Fatalf("failed to preload with union, got error: %v", err)
		}
		if len(results) != 2 {
			t.Fatalf("expects 2 users, got %v", len(results))
		}
		for idx, u := range results {
			if len(u.Pets) != 1 || u.Pets[0].Name != users[idx].Pets[0].Name {
				t.Errorf("expects pets of %v preloaded, got %+v", u.Name, u.Pets)
			}
		}
	})
}

func TestUnionToSQL(t *testing.T) {
	if DB.Dialector.Name() == "sqlserver" {
		t.Skip("skip sqlserver as it builds LIMIT with OFFSET FETCH")
	}

	sql := DB.ToSQL(func(tx *gorm.DB) *gorm.DB {
		return tx.Model(&User{}).Select("name").Where("age > ?", 10).
			Union(DB.Model(&User{}).Select("name").Where("age < ?", 5)).
			UnionAll(DB.Table("pets").Select("name")).
			Order("name").Limit(10).Find(&[]User{})
	})

	expected := `^SELECT \* FROM \(SELECT .name. FROM .users. WHERE age > 10 AND .users.\..deleted_at. IS NULL ` +
		`UNION SELECT .name. FROM .users. WHERE age < 5 AND .users.\..deleted_at. IS NULL ` +
		`UNION ALL SELECT .?name.? FROM .pets.\) AS .users. ORDER BY .?name.? LIMIT 10$`
	if !regexp.MustCompile(expected).MatchString(sql) {
		t.Errorf("unexpected union sql, got %v", sql)
	}

	sql = DB.ToSQL(func(tx *gorm.DB) *gorm.DB {
		user := User{}
		user.ID = 1
		return tx.Where("age > ?", 10).Union(DB.Model(&User{}).Where("age < ?", 5)).First(&user)
	})

	expected = `^SELECT \* FROM \(SELECT \* FROM .users. WHERE age > 10 AND .users.\..deleted_at. IS NULL ` +
		`UNION SELECT \* FROM .users. WHERE age < 5 AND .users.\..deleted_at. IS NULL\) AS .users. ` +
		`WHERE .users.\..id. = 1 ORDER BY .users.\..id. LIMIT 1$`
	if !regexp.MustCompile(expected).MatchString(sql) {
		t.Errorf("unexpected union sql, got %v", sql)
	}
}

func TestUnionNotSupported(t *testing.T) {
	db, _ := gorm.Open(DummyDialector{}, &gorm.Config{DryRun: true})
	db.Callback().Query().Clauses = []string{"SELECT", "FROM", "WHERE", "GROUP BY", "ORDER BY", "LIMIT", "FOR"}

	for name, query := range map[string]func(*gorm.DB) error{
		"Find":  func(tx *gorm.DB) error { return tx.Find(&[]User{}).Error },
		"First": func(tx *gorm.DB) error { return tx.First(&User{}).Error },
		"Count": func(tx *gorm.DB) error { var count int64; return tx.Count(&count).Error },
	} {
		if err := query(db.Model(&User{}).Union(db.Model(&User{}))); !errors.Is(err, gorm.ErrNotImplemented) {
			t.Errorf("%v expects ErrNotImplemented when the dialector doesn't build UNION clause, got %v", name, err)
		}
	}
}
