// Package config provides configuration loading utilities.
//
// Configuration is read from environment variables, with optional .env file
// support so secrets can be kept out of source control.
package config

import (
	"os"
	"testing"
)

func TestLoadEnvFile(t *testing.T) {
	// Missing file is silently ignored.
	if err := LoadEnvFile("/nonexistent/.env"); err != nil {
		t.Fatalf("missing file should be ignored: %v", err)
	}

	// Existing file sets variables not already in the environment.
	dir := t.TempDir()
	path := dir + "/.env"
	if err := os.WriteFile(path, []byte("# comment\nTEST_FOO=bar\nTEST_BAZ=qux\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Clear env vars so the file can set them.
	os.Unsetenv("TEST_FOO")
	os.Unsetenv("TEST_BAZ")
	if err := LoadEnvFile(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("TEST_FOO"); got != "bar" {
		t.Errorf("TEST_FOO = %q, want %q", got, "bar")
	}
	if got := os.Getenv("TEST_BAZ"); got != "qux" {
		t.Errorf("TEST_BAZ = %q, want %q", got, "qux")
	}
	// Already-set variables are not overwritten.
	os.Setenv("TEST_FOO", "existing")
	if err := LoadEnvFile(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("TEST_FOO"); got != "existing" {
		t.Errorf("TEST_FOO = %q, want %q (existing value should win)", got, "existing")
	}
}
