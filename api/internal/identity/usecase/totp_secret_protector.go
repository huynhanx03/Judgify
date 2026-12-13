package usecase

import (
	"crypto/cipher"
	"errors"
	"io"

	"github.com/google/uuid"
)

const totpSecretKeyDomain = "judgify/identity/totp-secret-aead/v1/"

var ErrInvalidTOTPSecretProtector = errors.New("identity: invalid TOTP secret protector")

type TOTPSecretProtectorConfig struct {
	ActiveKeyID string
	Keys        map[string][]byte
	Random      io.Reader
}

type TOTPSecretProtector struct {
	activeKeyID string
	keys        map[string]cipher.AEAD
	random      io.Reader
}

func NewTOTPSecretProtector(config TOTPSecretProtectorConfig) (*TOTPSecretProtector, error) {
	if config.Random == nil {
		config.Random = defaultCryptoRandom()
	}
	if !validSecurityEmailKeyID(config.ActiveKeyID) || len(config.Keys) == 0 ||
		len(config.Keys) > maximumRecoveryContactKeyCount || config.Random == nil {
		return nil, ErrInvalidTOTPSecretProtector
	}
	keys := make(map[string]cipher.AEAD, len(config.Keys))
	for keyID, secret := range config.Keys {
		if !validSecurityEmailKeyID(keyID) || len(secret) < minimumSecretBytes || len(secret) > 4096 {
			return nil, ErrInvalidTOTPSecretProtector
		}
		key, err := deriveIdentityKey(secret, totpSecretKeyDomain+keyID)
		if err != nil {
			return nil, errors.Join(ErrInvalidTOTPSecretProtector, err)
		}
		aead, err := newIdentityAEAD(key)
		if err != nil {
			return nil, errors.Join(ErrInvalidTOTPSecretProtector, err)
		}
		keys[keyID] = aead
	}
	if _, exists := keys[config.ActiveKeyID]; !exists {
		return nil, ErrInvalidTOTPSecretProtector
	}
	return &TOTPSecretProtector{activeKeyID: config.ActiveKeyID, keys: keys, random: config.Random}, nil
}

func (protector *TOTPSecretProtector) Seal(userID, credentialID uuid.UUID, secret string) ([]byte, string, error) {
	if protector == nil || userID == uuid.Nil || credentialID == uuid.Nil || secret == "" {
		return nil, "", ErrInvalidTOTPSecretProtector
	}
	aead := protector.keys[protector.activeKeyID]
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(protector.random, nonce); err != nil {
		return nil, "", errors.Join(ErrInvalidTOTPSecretProtector, err)
	}
	sealed := make([]byte, 0, len(nonce)+len(secret)+aead.Overhead())
	sealed = append(sealed, nonce...)
	sealed = aead.Seal(sealed, nonce, []byte(secret), totpSecretAAD(userID, credentialID))
	return sealed, protector.activeKeyID, nil
}

func (protector *TOTPSecretProtector) Open(
	userID, credentialID uuid.UUID,
	keyID string,
	ciphertext []byte,
) (string, error) {
	if protector == nil || userID == uuid.Nil || credentialID == uuid.Nil || len(ciphertext) == 0 {
		return "", ErrInvalidTOTPSecretProtector
	}
	aead := protector.keys[keyID]
	if aead == nil || len(ciphertext) <= aead.NonceSize()+aead.Overhead() {
		return "", ErrInvalidTOTPSecretProtector
	}
	nonce, payload := ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():]
	secret, err := aead.Open(nil, nonce, payload, totpSecretAAD(userID, credentialID))
	if err != nil {
		return "", ErrInvalidTOTPSecretProtector
	}
	return string(secret), nil
}

func totpSecretAAD(userID, credentialID uuid.UUID) []byte {
	result := make([]byte, 0, 16+16+len(totpSecretKeyDomain))
	result = append(result, []byte(totpSecretKeyDomain)...)
	result = append(result, userID[:]...)
	result = append(result, credentialID[:]...)
	return result
}
