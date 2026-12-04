package sqlhooks

import (
	"database/sql"
	"os"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setUpMySQL(t *testing.T, dsn string) {
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	require.NoError(t, db.Ping())
	defer db.Close()

	_, err = db.Exec("CREATE table IF NOT EXISTS users(id int, name text)")
	require.NoError(t, err)
}

func TestMySQL(t *testing.T) {
	dsn := os.Getenv("SQLHOOKS_MYSQL_DSN")
	if dsn == "" {
		t.Skipf("SQLHOOKS_MYSQL_DSN not set")
	}

	setUpMySQL(t, dsn)

	s := newSuite(t, &mysql.MySQLDriver{}, dsn)

	s.TestHooksExecution(t, "SELECT * FROM users WHERE id = ?", 1)
	s.TestHooksArguments(t, "SELECT * FROM users WHERE id = ? AND name = ?", int64(1), "Gus")
	s.TestHooksErrors(t, "SELECT 1+1")
	s.TestErrHookHook(t, "SELECT * FROM users WHERE id = $2", "INVALID_ARGS")

	t.Run("DBWorks", func(t *testing.T) {
		s.hooks.reset()
		if _, err := s.db.Exec("DELETE FROM users"); err != nil {
			t.Fatal(err)
		}

		stmt, err := s.db.Prepare("INSERT INTO users (id, name) VALUES(?, ?)")
		require.NoError(t, err)
		for i := range [5]struct{}{} {
			_, err := stmt.Exec(i, "gus")
			require.NoError(t, err)
		}

		var count int
		require.NoError(t,
			s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count),
		)
		assert.Equal(t, 5, count)
	})
}

// Regression test for https://github.com/qustavo/sqlhooks/issues/59
func TestMySQLUint64(t *testing.T) {
	dsn := os.Getenv("SQLHOOKS_MYSQL_DSN")
	if dsn == "" {
		t.Skipf("SQLHOOKS_MYSQL_DSN not set")
	}

	setUpMySQL(t, dsn)

	withHooks := newSuite(t, &mysql.MySQLDriver{}, dsn).db
	withoutHooks, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	require.NoError(t, withoutHooks.Ping())
	defer withoutHooks.Close()

	dbs := []struct {
		db   *sql.DB
		name string
	}{{db: withoutHooks, name: "withoutHooks"}, {db: withHooks, name: "withHooks"}}

	_, err = withoutHooks.Exec("DROP TABLE IF EXISTS large")
	require.NoError(t, err)
	_, err = withoutHooks.Exec("CREATE TABLE large(id INT AUTO_INCREMENT PRIMARY KEY, v BIGINT UNSIGNED)")
	require.NoError(t, err)

	maxInt64 := uint64(1)<<63 - 1
	for _, i := range dbs {
		_, err = i.db.Exec("INSERT INTO large(v) VALUES(?)", maxInt64)
		assert.NoError(t, err, "db = %s", i.name)
		_, err = i.db.Exec("INSERT INTO large(v) VALUES(?)", maxInt64+1)
		assert.NoError(t, err, "db = %s", i.name)
	}
}
