package sqlhooks

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// nvcDriver mimics drivers such as go-sql-driver/mysql, whose Conn implements
// driver.NamedValueChecker to accept values (e.g. uint64 with the high bit
// set) that database/sql's default converter rejects.
type nvcDriver struct {
	checker bool
	got     *[]interface{}
}

func (d *nvcDriver) Open(string) (driver.Conn, error) {
	c := &nvcConn{got: d.got}
	if d.checker {
		return &struct {
			*nvcConn
			*nvcChecker
		}{c, &nvcChecker{}}, nil
	}
	return c, nil
}

type nvcChecker struct{}

func (*nvcChecker) CheckNamedValue(nv *driver.NamedValue) error {
	if _, ok := nv.Value.(uint64); ok {
		return nil // accept uint64 as is
	}
	return driver.ErrSkip
}

type nvcConn struct{ got *[]interface{} }

func (c *nvcConn) Prepare(query string) (driver.Stmt, error) { return &nvcStmt{got: c.got}, nil }
func (c *nvcConn) Close() error                              { return nil }
func (c *nvcConn) Begin() (driver.Tx, error)                 { return nil, driver.ErrBadConn }
func (c *nvcConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return nil, driver.ErrBadConn
}
func (c *nvcConn) ExecContext(_ context.Context, _ string, args []driver.NamedValue) (driver.Result, error) {
	*c.got = append(*c.got, args[0].Value)
	return driver.RowsAffected(1), nil
}

type nvcStmt struct{ got *[]interface{} }

func (s *nvcStmt) Close() error  { return nil }
func (s *nvcStmt) NumInput() int { return -1 }
func (s *nvcStmt) Exec(args []driver.Value) (driver.Result, error) {
	*s.got = append(*s.got, args[0])
	return driver.RowsAffected(1), nil
}
func (s *nvcStmt) Query([]driver.Value) (driver.Rows, error) { return nil, driver.ErrSkip }

func openNVC(t *testing.T, checker bool) (*sql.DB, *[]interface{}) {
	got := &[]interface{}{}
	name := fmt.Sprintf("sqlhooks-nvc-%t-%s", checker, time.Now())
	sql.Register(name, Wrap(&nvcDriver{checker: checker, got: got}, newTestHooks()))
	db, err := sql.Open(name, "")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db, got
}

// Regression test for https://github.com/qustavo/sqlhooks/issues/59
func TestNamedValueCheckerPassthrough(t *testing.T) {
	const big = uint64(1) << 63

	t.Run("Exec", func(t *testing.T) {
		db, got := openNVC(t, true)
		_, err := db.Exec("INSERT", big)
		require.NoError(t, err)
		assert.Equal(t, []interface{}{big}, *got)
	})

	t.Run("PreparedExec", func(t *testing.T) {
		db, got := openNVC(t, true)
		stmt, err := db.Prepare("INSERT")
		require.NoError(t, err)
		defer stmt.Close()
		_, err = stmt.Exec(big)
		require.NoError(t, err)
		assert.Equal(t, []interface{}{big}, *got)
	})

	t.Run("NoCheckerKeepsDefaultConversion", func(t *testing.T) {
		db, _ := openNVC(t, false)
		_, err := db.Exec("INSERT", big)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "high bit set")
	})
}
