package gorm_test

import (
	"reflect"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/utils/tests"
)

type openConfigPlugin struct{ calls int }

func (p *openConfigPlugin) Name() string { return "open-config" }

func (p *openConfigPlugin) Initialize(*gorm.DB) error {
	p.calls++
	return nil
}

func openMemoryWithConfig(t *testing.T, cfg *gorm.Config) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func TestOpenReuseConfig(t *testing.T) {
	cfg := &gorm.Config{}
	first := openMemoryWithConfig(t, cfg)
	plugin := new(openConfigPlugin)
	if err := first.Use(plugin); err != nil {
		t.Fatal(err)
	}
	second := openMemoryWithConfig(t, cfg)
	if first.Config == second.Config || first.ConnPool == second.ConnPool {
		t.Error("opening a second database changed the first connection")
	}
	if first.Callback().Query() == second.Callback().Query() {
		t.Error("independent databases share query callbacks")
	}
	if err := second.Use(new(openConfigPlugin)); err != nil {
		t.Errorf("register on second database: %v", err)
	}
	if plugin.calls != 1 {
		t.Errorf("first plugin initialized %d times", plugin.calls)
	}
	if !reflect.DeepEqual(cfg, &gorm.Config{}) {
		t.Error("opening a database modified its input config")
	}
}

func TestOpenSharedConfigInParallel(t *testing.T) {
	cfg := &gorm.Config{Plugins: map[string]gorm.Plugin{}}
	for i := 0; i < 8; i++ {
		t.Run("open", func(t *testing.T) {
			t.Parallel()
			db, err := gorm.Open(tests.DummyDialector{}, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Use(new(openConfigPlugin)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type registerOnApply struct{ plugin *openConfigPlugin }

func (o registerOnApply) Apply(c *gorm.Config) error {
	c.Plugins[o.plugin.Name()] = o.plugin
	return nil
}

func (registerOnApply) AfterInitialize(*gorm.DB) error { return nil }

func TestOpenIsolatesConfiguredMaps(t *testing.T) {
	cfg := &gorm.Config{Plugins: map[string]gorm.Plugin{}, ClauseBuilders: map[string]clause.ClauseBuilder{}}
	plugin := new(openConfigPlugin)
	opts := []gorm.Option{registerOnApply{plugin}, cfg}
	for i := 0; i < 2; i++ {
		db, err := gorm.Open(tests.DummyDialector{}, opts...)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := db.ClauseBuilders["local"]; ok {
			t.Error("clause builder shared with another database")
		}
		db.ClauseBuilders["local"] = func(clause.Clause, clause.Builder) {}
		if db.Plugins[plugin.Name()] != plugin || plugin.calls != i+1 {
			t.Error("plugin added by another option must be initialized once per database")
		}
	}
	if len(cfg.ClauseBuilders) != 0 || len(cfg.Plugins) != 0 || opts[1] != cfg {
		t.Error("Open modified caller-provided registries or option order")
	}
}
