package store

import (
	"testing"

	"github.com/cruciblehq/spec/reference"
)

func mustVersion(t *testing.T, s string) *reference.Version {
	t.Helper()
	v, err := reference.ParseVersion(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestIsHigherOnLine(t *testing.T) {
	if !isHigherOnLine("1.2.3", mustVersion(t, "1.2.0")) {
		t.Error("isHigherOnLine(1.2.3, 1.2.0) = false, want true")
	}
}

func TestIsHigherOnLineOtherLine(t *testing.T) {
	if isHigherOnLine("1.3.0", mustVersion(t, "1.2.0")) {
		t.Error("isHigherOnLine(1.3.0, 1.2.0) = true, want false")
	}
}

func TestIsHigher(t *testing.T) {
	if !isHigher("2.0.0", "1.9.9") {
		t.Error("isHigher(2.0.0, 1.9.9) = false, want true")
	}
	if isHigher("1.0.0", "1.0.0") {
		t.Error("isHigher(1.0.0, 1.0.0) = true, want false")
	}
}

func TestIsHigherUnparsable(t *testing.T) {
	if isHigher("bad", "1.0.0") {
		t.Error("isHigher(bad, 1.0.0) = true, want false")
	}
	if !isHigher("1.0.0", "bad") {
		t.Error("isHigher(1.0.0, bad) = false, want true")
	}
}
