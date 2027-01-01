//go:build !windows && (!darwin || ios)

package translate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"douyin/internal/securestore"
)

type sealedFileKeyStore struct{}

// DefaultKeyStore returns a sealed-file credential store on Linux and mobile.
func DefaultKeyStore() KeyStore { return sealedFileKeyStore{} }

func (sealedFileKeyStore) BackendName() string { return "System Secure Store" }

func (sealedFileKeyStore) path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Douyin", "openai-secrets.json"), nil
}

func (s sealedFileKeyStore) Load() (string, error) {
	p, err := s.path()
	if err != nil {
		return "", err
	}
	b, err := securestore.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func (s sealedFileKeyStore) Save(secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return s.Delete()
	}
	p, err := s.path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return securestore.WriteFile(p, []byte(secret))
}

func (s sealedFileKeyStore) Delete() error {
	p, err := s.path()
	if err != nil {
		return err
	}
	err = os.Remove(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
