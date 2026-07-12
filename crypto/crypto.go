package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"

	"golang.org/x/crypto/argon2"
)

const (
	ArgonTime = 1
	ArgonMemory = 64 * 1024
	ArgonThreads = 4
	ArgonKeyLength = 32
	SaltLength = 16
	NonceLength = 12
)

func GenerateKey(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, ArgonTime, ArgonMemory, ArgonThreads, ArgonKeyLength)
}

func Encrypt(plaintext []byte, password string) ([]byte, error) {
	salt := make([]byte, SaltLength)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}

	key := GenerateKey(password, salt)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, NonceLength)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	ciphertext := aesGCM.Seal(nil, nonce, plaintext, nil)

	return append(salt, append(nonce, ciphertext...)...), nil
}

func Decrypt(encryptedData []byte, password string) ([]byte, error) {
	minPrefixLength := SaltLength + NonceLength
	if len(encryptedData) < minPrefixLength {
		return nil, errors.New("encrypted data is too short or corrupted")
	}

	salt := encryptedData[:SaltLength]
	nonce := encryptedData[SaltLength:minPrefixLength]
	ciphertext := encryptedData[minPrefixLength:]

	key := GenerateKey(password, salt)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	plaintext, err := aesGCM.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, errors.New("incorrect password or violated integrity")
	}

	return plaintext, nil
}