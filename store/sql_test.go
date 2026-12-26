package store

import (
	"strings"
	"testing"
)

func TestSchemaIsEmbedded(t *testing.T) {
	if !strings.Contains(sqlSchema, "CREATE TABLE") {
		t.Error("sqlSchema has no CREATE TABLE")
	}
}
