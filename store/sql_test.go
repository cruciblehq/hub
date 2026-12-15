package store

import (
	"strings"
	"testing"
)

func TestMustReadSQL(t *testing.T) {
	if got := mustReadSQL("sql/schema.sql"); !strings.Contains(got, "CREATE TABLE") {
		t.Errorf("mustReadSQL(schema) has no CREATE TABLE")
	}
}

func TestMustReadSQLMissing(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("mustReadSQL(missing) did not panic")
		}
	}()
	mustReadSQL("sql/missing.sql")
}
