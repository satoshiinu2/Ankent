// Package config loads configuration from environment variables and .env files.
//
// No external dependencies are used; .env parsing is a small self-contained
// helper so secrets can be kept out of the source tree.
package config

import (
	"os"
	"strings"
)

// LoadEnvFile reads a .env file and sets environment variables that are not
// already defined. Missing files are silently ignored.
func LoadEnvFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, value)
		}
	}
	return nil
}
