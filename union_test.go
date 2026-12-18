package gorm_test

import (
	"database/sql"
	"errors"
	"reflect"
	"regexp"
	"sort"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/utils/tests"
)

type unionPet struct {
	ID     uint
	UserID uint
	Name   string
}

type unionUser struct {
	gorm.Model
	Name string
	Age  uint
	Pets []unionPet `gorm:"foreignKey:UserID"`
}

func setupUnionDB(t *testing.T) (*gorm.DB, []unionUser) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open db failed: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql.DB failed: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(&unionUser{}, &unionPet{}); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}

	users := []unionUser{
		{Name: "union_1", Age: 10, Pets: []unionPet{{Name: "pet_1"}}},
		{Name: "union_2", Age: 20, Pets: []unionPet{{Name: "pet_2"}}},
		{Name: "union_3", Age: 30, Pets: []unionPet{{Name: "pet_3"}}},
		{Name: "union_deleted", Age: 40},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if err := db.Delete(&users[3]).Error; err != nil {
		t.Fatalf("soft delete failed: %v", err)
	}
	return db, users
}

func TestUnionAndUnionAll(t *testing.T) {
	db, _ := setupUnionDB(t)

	var names []string
	if err := db.Model(&unionUser{}).Select("name").Where("name = ?", "union_1").
		Union(db.Model(&unionUser{}).Select("name").Where("name IN ?", []string{"union_1", "union_3", "union_deleted"})).
		Order("name").Pluck("name", &names).Error; err != nil {
		t.Fatalf("union pluck failed: %v", err)
	}
	if !reflect.DeepEqual(names, []string{"union_1", "union_3"}) {
		t.Fatalf("got %v, want [union_1 union_3]", names)
	}

	var allNames []string
	if err := db.Model(&unionUser{}).Select("name").Where("name = ?", "union_1").
		UnionAll(db.Model(&unionUser{}).Select("name").Where("name IN ?", []string{"union_1", "union_3"})).
		Pluck("name", &allNames).Error; err != nil {
		t.Fatalf("union all pluck failed: %v", err)
	}
	sort.Strings(allNames)
	if !reflect.DeepEqual(allNames, []string{"union_1", "union_1", "union_3"}) {
		t.Fatalf("got %v, want [union_1 union_1 union_3]", allNames)
	}
}

func TestUnionMixedWithRawSQLAndExpr(t *testing.T) {
	db, _ := setupUnionDB(t)

	var results []unionUser
	if err := db.Where("name = ?", "union_1").
		Union(db.Model(&unionUser{}).Where("name = ?", "union_2")).
		UnionAll("SELECT * FROM union_users WHERE name = @name AND deleted_at IS NULL", sql.Named("name", "union_3")).
		Order("age desc").Limit(2).Find(&results).Error; err != nil {
		t.Fatalf("mixed union failed: %v", err)
	}
	if len(results) != 2 || results[0].Name != "union_3" || results[1].Name != "union_2" {
		t.Fatalf("expected [union_3 union_2], got %+v", results)
	}

	var exprNames []string
	if err := db.Model(&unionUser{}).Select("name").Where("name = ?", "union_1").
		Union(clause.Expr{SQL: "SELECT name FROM union_users WHERE name = ?", Vars: []interface{}{"union_2"}}).
		Order("name").Pluck("name", &exprNames).Error; err != nil {
		t.Fatalf("clause.Expr union failed: %v", err)
	}
	if !reflect.DeepEqual(exprNames, []string{"union_1", "union_2"}) {
		t.Fatalf("got %v, want [union_1 union_2]", exprNames)
	}
}

func TestUnionCountWithOrderAndScopes(t *testing.T) {
	db, _ := setupUnionDB(t)

	var count int64
	if err := db.Model(&unionUser{}).Where("name = ?", "union_1").
		UnionAll(db.Model(&unionUser{}).Where("name LIKE ?", "union_%")).
		Order("name desc").Count(&count).Error; err != nil {
		t.Fatalf("count failed: %v", err)
	}
	if count != 4 {
		t.Fatalf("expected count 4, got %d", count)
	}

	orderScope := func(tx *gorm.DB) *gorm.DB {
		return tx.Order("age asc")
	}
	var scopedCount int64
	if err := db.Model(&unionUser{}).Select("name").Where("name = ?", "union_1").
		Union(db.Model(&unionUser{}).Select("name").Where("name = ?", "union_2")).
		Scopes(orderScope).Count(&scopedCount).Error; err != nil {
		t.Fatalf("scoped count failed: %v", err)
	}
	if scopedCount != 2 {
		t.Fatalf("expected scoped count 2, got %d", scopedCount)
	}
}

func TestUnionFirstAndLast(t *testing.T) {
	db, users := setupUnionDB(t)

	var first, last unionUser
	if err := db.Where("name = ?", "union_2").Union(db.Model(&unionUser{}).Where("name = ?", "union_3")).First(&first).Error; err != nil {
		t.Fatalf("first failed: %v", err)
	}
	if first.ID != users[1].ID {
		t.Fatalf("expected ID %d, got %d", users[1].ID, first.ID)
	}

	if err := db.Where("name = ?", "union_1").Union(db.Model(&unionUser{}).Where("name = ?", "union_2")).Last(&last).Error; err != nil {
		t.Fatalf("last failed: %v", err)
	}
	if last.ID != users[1].ID {
		t.Fatalf("expected ID %d, got %d", users[1].ID, last.ID)
	}

	first = unionUser{}
	if err := db.Where("name = ?", "union_2").Union(db.Model(&unionUser{}).Where("name = ?", "union_3")).
		Order("age desc").First(&first).Error; err != nil {
		t.Fatalf("ordered first failed: %v", err)
	}
	if first.ID != users[2].ID {
		t.Fatalf("expected ID %d, got %d", users[2].ID, first.ID)
	}
}

func TestUnionPrimaryKeyOfDest(t *testing.T) {
	db, users := setupUnionDB(t)

	user := unionUser{}
	user.ID = users[2].ID
	if err := db.Where("name = ?", "union_1").Union(db.Model(&unionUser{}).Where("name = ?", "union_3")).
		Find(&user).Error; err != nil {
		t.Fatalf("find with dest pk failed: %v", err)
	}
	if user.Name != "union_3" {
		t.Fatalf("expected union_3, got %q", user.Name)
	}

	user = unionUser{}
	user.ID = users[1].ID
	err := db.Where("name = ?", "union_1").Union(db.Model(&unionUser{}).Where("name = ?", "union_3")).Take(&user).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("expected ErrRecordNotFound, got %v", err)
	}
}

func TestUnionFindInBatches(t *testing.T) {
	db, _ := setupUnionDB(t)

	var (
		batchResults []unionUser
		names        []string
		batches      int
	)
	if err := db.Where("name = ?", "union_1").
		UnionAll(db.Model(&unionUser{}).Where("name IN ?", []string{"union_2", "union_3"})).
		FindInBatches(&batchResults, 2, func(tx *gorm.DB, batch int) error {
			batches++
			for _, u := range batchResults {
				names = append(names, u.Name)
			}
			return nil
		}).Error; err != nil {
		t.Fatalf("FindInBatches failed: %v", err)
	}
	if batches != 2 || !reflect.DeepEqual(names, []string{"union_1", "union_2", "union_3"}) {
		t.Fatalf("expected 2 batches [union_1 union_2 union_3], got %d batches %v", batches, names)
	}
}

func TestUnionPreload(t *testing.T) {
	db, users := setupUnionDB(t)

	var preloaded []unionUser
	if err := db.Preload("Pets").Where("name = ?", "union_1").
		Union(db.Model(&unionUser{}).Where("name = ?", "union_2")).Order("id").Find(&preloaded).Error; err != nil {
		t.Fatalf("preload failed: %v", err)
	}
	if len(preloaded) != 2 {
		t.Fatalf("expected 2 users, got %d", len(preloaded))
	}
	for idx, u := range preloaded {
		if len(u.Pets) != 1 || u.Pets[0].Name != users[idx].Pets[0].Name {
			t.Fatalf("expected preloaded pet %q for %q, got %+v", users[idx].Pets[0].Name, u.Name, u.Pets)
		}
	}
}

func TestUnionNilIgnored(t *testing.T) {
	db, _ := setupUnionDB(t)

	var results []unionUser
	if err := db.Where("name = ?", "union_1").Union(nil).Find(&results).Error; err != nil {
		t.Fatalf("union nil failed: %v", err)
	}
	if len(results) != 1 || results[0].Name != "union_1" {
		t.Fatalf("expected [union_1], got %+v", results)
	}
}

func TestUnionToSQL(t *testing.T) {
	db, _ := setupUnionDB(t)

	sqlStr := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		return tx.Model(&unionUser{}).Select("name").Where("age > ?", 10).
			Union(db.Model(&unionUser{}).Select("name").Where("age < ?", 5)).
			UnionAll(db.Table("union_pets").Select("name")).
			Order("name").Limit(10).Find(&[]unionUser{})
	})

	expected := `^SELECT \* FROM \(SELECT .name. FROM .union_users. WHERE age > 10 AND .union_users.\..deleted_at. IS NULL ` +
		`UNION SELECT .name. FROM .union_users. WHERE age < 5 AND .union_users.\..deleted_at. IS NULL ` +
		`UNION ALL SELECT .?name.? FROM .union_pets.\) AS .union_users. ORDER BY .?name.? LIMIT 10$`
	if !regexp.MustCompile(expected).MatchString(sqlStr) {
		t.Errorf("unexpected union sql, got %v", sqlStr)
	}

	sqlStr = db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		user := unionUser{}
		user.ID = 1
		return tx.Where("age > ?", 10).Union(db.Model(&unionUser{}).Where("age < ?", 5)).First(&user)
	})

	expected = `^SELECT \* FROM \(SELECT \* FROM .union_users. WHERE age > 10 AND .union_users.\..deleted_at. IS NULL ` +
		`UNION SELECT \* FROM .union_users. WHERE age < 5 AND .union_users.\..deleted_at. IS NULL\) AS .union_users. ` +
		`WHERE .union_users.\..id. = 1 ORDER BY .union_users.\..id. LIMIT 1$`
	if !regexp.MustCompile(expected).MatchString(sqlStr) {
		t.Errorf("unexpected union sql, got %v", sqlStr)
	}
}

func TestUnionNotSupported(t *testing.T) {
	db, _ := gorm.Open(tests.DummyDialector{}, &gorm.Config{DryRun: true})
	db.Callback().Query().Clauses = []string{"SELECT", "FROM", "WHERE", "GROUP BY", "ORDER BY", "LIMIT", "FOR"}

	for name, query := range map[string]func(*gorm.DB) error{
		"Find":  func(tx *gorm.DB) error { return tx.Find(&[]unionUser{}).Error },
		"First": func(tx *gorm.DB) error { return tx.First(&unionUser{}).Error },
		"Count": func(tx *gorm.DB) error { var count int64; return tx.Count(&count).Error },
	} {
		if err := query(db.Model(&unionUser{}).Union(db.Model(&unionUser{}))); !errors.Is(err, gorm.ErrNotImplemented) {
			t.Errorf("%v expects ErrNotImplemented when the dialector doesn't build UNION clause, got %v", name, err)
		}
	}
}
