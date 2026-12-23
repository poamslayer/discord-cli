package store

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// TokenSource says where a token came from.
type TokenSource string

const (
	TokenFromOAuth       TokenSource = "oauth"
	TokenFromFile        TokenSource = "file"
	TokenFromEnvironment TokenSource = "environment"
)

// ErrNoToken means neither DISCORD_TOKEN nor the token file is set.
var ErrNoToken = errors.New("no user token found")

// LoadToken returns the token and its source: DISCORD_TOKEN first, then the
// token file. The environment wins so a fresh token can override a saved one
// without deleting it.
func LoadToken(p Paths, getenv func(string) string) (string, TokenSource, error) {
	if t := strings.TrimSpace(getenv("DISCORD_TOKEN")); t != "" {
		return t, TokenFromEnvironment, nil
	}
	b, err := os.ReadFile(p.TokenFile())
	if err == nil {
		if t := strings.TrimSpace(string(b)); t != "" {
			return t, TokenFromFile, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", fmt.Errorf("reading %s: %w", p.TokenFile(), err)
	}
	return "", "", ErrNoToken
}

// HasTokenFile reports whether a non-empty token file is saved.
func HasTokenFile(p Paths) bool {
	b, err := os.ReadFile(p.TokenFile())
	return err == nil && strings.TrimSpace(string(b)) != ""
}

// SaveToken writes the token file with mode 0600, creating the directory.
func SaveToken(p Paths, token string) error {
	if err := os.MkdirAll(p.ConfigDir, 0o700); err != nil {
		return err
	}
	return WriteFileAtomic(p.TokenFile(), []byte(token+"\n"), 0o600)
}
