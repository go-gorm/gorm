package tests_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type TestUser struct {
	Name  string `gorm:"type:varchar(100)"`
	Email string `gorm:"type:varchar(100)"`
	ID    uint   `gorm:"primaryKey"`
}

func prepareTimeoutTest(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()

	// We're using SQLMock here in order to control the query delay inside the synctest bubble.
	mockDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)

	dialector := postgres.Dialector{
		Config: &postgres.Config{
			Conn: mockDB,
		},
	}
	db, err := gorm.Open(dialector, &gorm.Config{})
	require.NoError(t, err)

	t.Cleanup(func() {
		mock.ExpectClose()
		require.NoError(t, mockDB.Close())
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	return db, mock
}

func TestGORMDefaultTimeout(t *testing.T) {
	t.Run("re-use_statement", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// The statement is re-used for consecutive queries.
			// Each individual query in the transaction is supposed to have its own timeout
			// so if the two queries together exceed the configured timeout, there should be no error.
			db, mock := prepareTimeoutTest(t)
			db.DefaultContextTimeout = time.Millisecond * 5

			for range 2 {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT "id" FROM "test_users" WHERE "email" = $1`)).
					WithArgs("johndoe@example.org").
					WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1)).
					WillDelayFor(time.Millisecond * 4)
			}

			users := []*TestUser{}
			db = db.Select("id").Where("email", "johndoe@example.org").Find(&users)
			require.NoError(t, db.Error)
			db = db.Find(&users)
			require.NoError(t, db.Error)
		})
	})

	t.Run("transaction_many_queries", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			db, mock := prepareTimeoutTest(t)
			db.DefaultContextTimeout = time.Millisecond * 5

			mock.ExpectBegin()
			for i := range 3 {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT "id" FROM "test_users" WHERE "email" = $1`)).
					WithArgs(fmt.Sprintf("johndoe%d@example.org", i)).
					WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(i + 1)).
					WillDelayFor(time.Millisecond * 4)
			}
			mock.ExpectCommit()

			// Each individual query in the transaction is supposed to have its own timeout.
			// If we execute a lot of queries that take a cumulated time
			// superior to the configured timeout, we should have no error.
			err := db.Transaction(func(tx *gorm.DB) error {
				for i := range 3 {
					users := []*TestUser{}
					res := tx.Select("id").Where("email", fmt.Sprintf("johndoe%d@example.org", i)).Find(&users)
					if res.Error != nil {
						return res.Error
					}
				}
				return nil
			})
			require.NoError(t, err)
		})
	})

	t.Run("transaction_one_timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			db, mock := prepareTimeoutTest(t)
			db.DefaultContextTimeout = time.Millisecond * 5

			mock.ExpectBegin()
			mock.ExpectQuery(regexp.QuoteMeta(`SELECT "id" FROM "test_users" WHERE "email" = $1`)).
				WithArgs("johndoe0@example.org").
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1)).
				WillDelayFor(time.Millisecond * 3)
			mock.ExpectQuery(regexp.QuoteMeta(`SELECT "id" FROM "test_users" WHERE "email" = $1`)).
				WithArgs("johndoe1@example.org").
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2)).
				WillDelayFor(time.Millisecond * 6)
			// Don't expect a third query since second will timeout.
			mock.ExpectRollback()

			err := db.Transaction(func(tx *gorm.DB) error {
				for i := range 3 {
					users := []*TestUser{}
					res := tx.Select("id").Where("email", fmt.Sprintf("johndoe%d@example.org", i)).Find(&users)
					if res.Error != nil {
						return res.Error
					}
				}
				return nil
			})
			require.ErrorIs(t, err, sqlmock.ErrCancelled) // not context.DeadlineExceeded because sqlMock checks `<-ctx.Done()`
		})
	})

	t.Run("no_timeout_Scan_DefaultContextTimeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			db, mock := prepareTimeoutTest(t)
			db.DefaultContextTimeout = time.Millisecond * 5

			mock.ExpectQuery(regexp.QuoteMeta(`SELECT "id" FROM "test_users" WHERE "email" = $1`)).
				WithArgs("johndoe@example.org").
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1).AddRow(2)).
				WillDelayFor(time.Millisecond * 4)

			users := []*TestUser{}
			res := db.Raw(`SELECT "id" FROM "test_users" WHERE "email" = $1`, "johndoe@example.org").Scan(&users)
			require.NoError(t, res.Error)
			want := []*TestUser{{ID: 1}, {ID: 2}}
			assert.Equal(t, want, users)
		})
	})

	t.Run("timeout_Scan_DefaultContextTimeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			db, mock := prepareTimeoutTest(t)
			db.DefaultContextTimeout = time.Millisecond * 5

			mock.ExpectQuery(regexp.QuoteMeta(`SELECT "id" FROM "test_users" WHERE "email" = $1`)).
				WithArgs("johndoe@example.org").
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1).AddRow(2)).
				WillDelayFor(time.Millisecond * 6)

			users := []*TestUser{}
			res := db.Raw(`SELECT "id" FROM "test_users" WHERE "email" = $1`, "johndoe@example.org").Scan(&users)
			require.Error(t, res.Error)
			assert.ErrorIs(t, res.Error, sqlmock.ErrCancelled) // not context.DeadlineExceeded because sqlMock checks `<-ctx.Done()`
		})
	})

	t.Run("row_DefaultContextTimeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			db, mock := prepareTimeoutTest(t)
			db.DefaultContextTimeout = time.Millisecond * 5

			mock.ExpectQuery(regexp.QuoteMeta(`SELECT "id" FROM "test_users" WHERE "email" = $1`)).
				WithArgs("johndoe@example.org").
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1)).
				WillDelayFor(time.Millisecond * 6)

			row := db.Model(&TestUser{}).Select("id").Where("email", "johndoe@example.org").Row()
			var id int64
			require.NoError(t, row.Scan(&id))
			assert.Equal(t, int64(1), id)
		})
	})

	t.Run("row_custom_timeout_DefaultContextTimeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			db, mock := prepareTimeoutTest(t)
			db.DefaultContextTimeout = time.Millisecond * 5

			mock.ExpectQuery(regexp.QuoteMeta(`SELECT "id" FROM "test_users" WHERE "email" = $1`)).
				WithArgs("johndoe@example.org").
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1)).
				WillDelayFor(time.Millisecond * 11)

			ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond*10)
			defer cancel()
			row := db.WithContext(ctx).Model(&TestUser{}).Select("id").Where("email", "johndoe@example.org").Row()
			var id int64
			require.ErrorIs(t, row.Scan(&id), sqlmock.ErrCancelled) // not context.DeadlineExceeded because sqlMock checks `<-ctx.Done()`
		})
	})

	t.Run("rows_DefaultContextTimeout", func(t *testing.T) {
		cases := []struct {
			desc            string
			delay           time.Duration
			delayScan       time.Duration
			contextTimeout  time.Duration
			wantTimeout     bool
			wantScanTimeout bool
		}{
			{
				desc:            "ok",
				delay:           time.Millisecond * 4,
				delayScan:       0,
				wantTimeout:     false,
				wantScanTimeout: false,
			},
			{
				desc:            "no_timeout_applied",
				delay:           time.Millisecond * 6,
				delayScan:       0,
				wantTimeout:     false,
				wantScanTimeout: false,
			},
			{
				desc:            "scan_no_timeout",
				delay:           time.Millisecond * 3,
				delayScan:       time.Millisecond,
				wantTimeout:     false,
				wantScanTimeout: false,
			},
			{
				desc:            "scan_no_timeout_applied",
				delay:           time.Millisecond * 4,
				delayScan:       time.Millisecond * 2,
				wantTimeout:     false,
				wantScanTimeout: false,
			},
			{
				desc:            "sql_timeout",
				delay:           time.Millisecond * 6,
				delayScan:       0,
				contextTimeout:  time.Millisecond * 5,
				wantTimeout:     true,
				wantScanTimeout: false,
			},
			{
				desc:            "scan_timeout",
				delay:           time.Millisecond * 4,
				delayScan:       time.Millisecond * 2,
				contextTimeout:  time.Millisecond * 5,
				wantTimeout:     false,
				wantScanTimeout: true,
			},
		}

		for _, c := range cases {
			t.Run(c.desc, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					db, mock := prepareTimeoutTest(t)
					db.DefaultContextTimeout = time.Millisecond * 5

					mock.ExpectQuery(regexp.QuoteMeta(`SELECT "id" FROM "test_users" WHERE "email" = $1`)).
						WithArgs("johndoe@example.org").
						WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1)).
						WillDelayFor(c.delay)

					if c.contextTimeout != 0 {
						ctx, cancel := context.WithTimeout(t.Context(), c.contextTimeout)
						defer cancel()
						db = db.WithContext(ctx)
					}

					rows, err := db.Model(&TestUser{}).Select("id").Where("email", "johndoe@example.org").Rows()
					if c.wantTimeout {
						require.ErrorIs(t, err, sqlmock.ErrCancelled) // not context.DeadlineExceeded because sqlMock checks `<-ctx.Done()`
						return
					} else {
						require.NoError(t, err)
					}
					defer func() { require.NoError(t, rows.Close()) }()
					var ids []int64
					for rows.Next() {
						if c.delayScan != 0 {
							time.Sleep(c.delayScan)
						}
						var id int64
						err := rows.Scan(&id)
						if c.wantScanTimeout {
							require.ErrorIs(t, err, context.DeadlineExceeded)
						} else {
							require.NoError(t, err)
						}
						ids = append(ids, id)
					}
					if c.wantScanTimeout {
						require.ErrorIs(t, rows.Err(), context.DeadlineExceeded)
					} else {
						require.NoError(t, rows.Err())
						assert.Equal(t, []int64{1}, ids)
					}
				})
			})
		}
	})
}
