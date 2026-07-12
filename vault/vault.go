package vault

import (
	"encoding/json"
	// "errors"
	"os"
	// "strings"
	"github.com/google/uuid"
	"github.com/AykoSousa/gopherpass/crypto"
)

const VaultFile = "vault.enc"

type Credential struct {
	ID string `json:"id"`
	Title string `json:"title"`
	Username string `json:"username"`
	Password string `json:"password"`
	Notes string `json:"notes"`
}

type Vault struct {
	Credentials []Credential `json:"credentials"`
}

func NewVault() *Vault {
	return &Vault{Credentials: []Credential{}}
}

func VaultExists() bool {
	_, err := os.Stat(VaultFile)
	return err == nil
}

func LoadVault(password string) (*Vault, error) {
	if _, err := os.Stat(VaultFile); os.IsNotExist(err) {
		return NewVault(), nil
	}

	encryptedData, err := os.ReadFile(VaultFile)
	if err != nil {
		return nil, err
	}

	decryptedData, err := crypto.Decrypt(encryptedData, password)
	if err != nil {
		return nil, err
	}

	var vault Vault
	if err := json.Unmarshal(decryptedData, &vault); err != nil {
		return nil, err
	}

	return &vault, nil
}

func (v *Vault) Save(password string) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}

	encryptedData, err := crypto.Encrypt(data, password)
	if err != nil {
		return err
	}

	return os.WriteFile(VaultFile, encryptedData, 0600)
}

func (v *Vault) AddCredential(title, username, password, notes string) {
	id := uuid.New().String()
	v.Credentials = append(v.Credentials, Credential{
		ID: id,
		Title: title,
		Username: username,
		Password: password,
		Notes: notes,
	})
}

func (v *Vault) DeleteCredential(id string) bool {
	for i, c := range v.Credentials {
		if c.ID == id {
			v.Credentials = append(v.Credentials[:i], v.Credentials[i+1:]...)
			return true
		}
	}
	return false
}

func (v *Vault) EditCredential(id, title, username, password, notes string) bool {
	for i, c := range v.Credentials {
		if c.ID == id {
			v.Credentials[i].Title = title
			v.Credentials[i].Username = username
			v.Credentials[i].Password = password
			v.Credentials[i].Notes = notes
			return true
		}
	}
	return false
}