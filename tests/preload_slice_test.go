package tests_test

import (
	"testing"

	. "gorm.io/gorm/utils/tests"
)

func TestPreloadEmptyCollections(t *testing.T) {
	users := []User{
		*GetUser("preload_populated", Config{Team: 2, Pets: 1, Languages: 2}),
		{Name: "preload_empty_a"},
		*GetUser("preload_populated_b", Config{Team: 1}),
	}
	if err := DB.Create(&users).Error; err != nil {
		t.Fatal(err)
	}

	var got []User
	ids := []uint{users[0].ID, users[1].ID, users[2].ID}
	if err := DB.Preload("Team").Preload("Pets").Preload("Languages").Order("id").Find(&got, ids).Error; err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || len(got[0].Team) != 2 || len(got[0].Pets) != 1 || len(got[0].Languages) != 2 {
		t.Fatal("missing preloaded associations")
	}
	checkEmpty := func(user *User) {
		t.Helper()
		if user.Team == nil || user.Pets == nil || user.Languages == nil {
			t.Fatal("preloaded collections should be non-nil")
		}
		if cap(user.Team) != 0 || cap(user.Pets) != 0 || cap(user.Languages) != 0 {
			t.Fatalf("empty collections have spare capacity: Team=%d Pets=%d Languages=%d", cap(user.Team), cap(user.Pets), cap(user.Languages))
		}
	}
	checkEmpty(&got[1])
	if len(got[2].Team) != 1 || got[0].Team[0].Name == got[2].Team[0].Name {
		t.Fatal("populated teams must not share storage")
	}

	// A filtered reload must also clear the associations on a single destination.
	user := &got[0]
	if err := DB.Preload("Team", "1 = 0").Preload("Pets", "1 = 0").Preload("Languages", "1 = 0").First(user).Error; err != nil {
		t.Fatal(err)
	}
	checkEmpty(user)
}

func BenchmarkPreloadTeam(b *testing.B) {
	for _, tc := range []struct {
		name            string
		every, children int
	}{
		{"empty", 1, 0},
		{"sparse", 16, 2},
		{"dense", 1, 4},
	} {
		b.Run(tc.name, func(b *testing.B) {
			users := make([]User, 256)
			for i := range users {
				var config Config
				if i%tc.every == 0 {
					config.Team = tc.children
				}
				users[i] = *GetUser("bench_preload", config)
			}
			if err := DB.CreateInBatches(&users, 64).Error; err != nil {
				b.Fatal(err)
			}
			ids := make([]uint, len(users))
			for i := range users {
				ids[i] = users[i].ID
			}
			b.ReportAllocs()
			for b.Loop() {
				var got []User
				if err := DB.Preload("Team").Find(&got, ids).Error; err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
