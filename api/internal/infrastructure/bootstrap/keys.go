package bootstrap

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
)

// LoadKeys reads and parses JWT key files once for API processes.
func (process *Process) LoadKeys() error {
	if process == nil {
		return ErrInvalidProcess
	}
	process.mu.Lock()
	defer process.mu.Unlock()
	if process.closed {
		return ErrInvalidProcess
	}
	if process.keysLoaded {
		return nil
	}

	privateBytes, err := os.ReadFile(process.Config.JWT.PrivateKeyPath)
	if err != nil {
		return fmt.Errorf("read JWT private key: %w", err)
	}
	privateKey, err := parseRSAPrivateKey(privateBytes)
	if err != nil {
		return fmt.Errorf("parse JWT private key: %w", err)
	}
	publicBytes, err := os.ReadFile(process.Config.JWT.PublicKeyPath)
	if err != nil {
		return fmt.Errorf("read JWT public key: %w", err)
	}
	publicKey, err := parseRSAPublicKey(publicBytes)
	if err != nil {
		return fmt.Errorf("parse JWT public key: %w", err)
	}
	process.Config.JWT.PrivateKey = privateKey
	process.Config.JWT.PublicKey = publicKey
	process.keysLoaded = true
	return nil
}

func parseRSAPrivateKey(key []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(key)
	if block == nil {
		return nil, errors.New("failed to parse PEM block for private key")
	}
	private, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return x509.ParsePKCS1PrivateKey(block.Bytes)
	}
	rsaKey, ok := private.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private key is not RSA")
	}
	return rsaKey, nil
}

func parseRSAPublicKey(key []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(key)
	if block == nil {
		return nil, errors.New("failed to parse PEM block for public key")
	}
	public, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		if rsaPublic, parseErr := x509.ParsePKCS1PublicKey(block.Bytes); parseErr == nil {
			return rsaPublic, nil
		}
		return nil, err
	}
	rsaKey, ok := public.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("public key is not RSA")
	}
	return rsaKey, nil
}
