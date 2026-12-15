package prices

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"

	"golang.org/x/crypto/nacl/secretbox"
	"golang.org/x/crypto/scrypt"
)

// A bundle is signed with a cosign key pair: an ECDSA P-256 key, its private
// half in the file cosign generate-key-pair writes, encrypted with a password,
// and its public half as a PEM public key. The signature is cosign's for a
// blob: the base64 of an ASN.1 DER ECDSA signature over the SHA-256 of the
// manifest's bytes. So cosign verify-blob --key with --insecure-ignore-tlog,
// as the signature is in no transparency log, and openssl dgst -sha256
// -verify, check a bundle without Costroid, and a key cosign made signs one.
const (
	// SignatureAlgorithm names the signature in the manifest.
	SignatureAlgorithm = "ecdsa-p256-sha256"

	encryptedKeyType = "ENCRYPTED SIGSTORE PRIVATE KEY"
	// olderKeyType is what cosign wrote before it named Sigstore.
	olderKeyType  = "ENCRYPTED COSIGN PRIVATE KEY"
	publicKeyType = "PUBLIC KEY"

	// The scrypt cost cosign writes a key with.
	scryptN, scryptR, scryptP = 65536, 8, 1
	keyBytes                  = 32
	nonceBytes                = 24
)

// encryptedKey is the JSON a cosign private key's PEM block holds.
type encryptedKey struct {
	KDF struct {
		Name   string `json:"name"`
		Params struct {
			N int `json:"N"`
			R int `json:"r"`
			P int `json:"p"`
		} `json:"params"`
		Salt []byte `json:"salt"`
	} `json:"kdf"`
	Cipher struct {
		Name  string `json:"name"`
		Nonce []byte `json:"nonce"`
	} `json:"cipher"`
	Ciphertext []byte `json:"ciphertext"`
}

// NewKeyPair draws a key pair and gives both halves as cosign writes them,
// the private half encrypted with password.
func NewKeyPair(password []byte) (private, public []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	plain, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	var sealed encryptedKey
	sealed.KDF.Name = "scrypt"
	sealed.KDF.Params.N, sealed.KDF.Params.R, sealed.KDF.Params.P = scryptN, scryptR, scryptP
	sealed.KDF.Salt = make([]byte, keyBytes)
	sealed.Cipher.Name = "nacl/secretbox"
	sealed.Cipher.Nonce = make([]byte, nonceBytes)
	if _, err := rand.Read(sealed.KDF.Salt); err != nil {
		return nil, nil, err
	}
	if _, err := rand.Read(sealed.Cipher.Nonce); err != nil {
		return nil, nil, err
	}
	secret, err := scrypt.Key(password, sealed.KDF.Salt, scryptN, scryptR, scryptP, keyBytes)
	if err != nil {
		return nil, nil, err
	}
	sealed.Ciphertext = secretbox.Seal(nil, plain, (*[nonceBytes]byte)(sealed.Cipher.Nonce), (*[keyBytes]byte)(secret))
	body, err := json.Marshal(sealed)
	if err != nil {
		return nil, nil, err
	}
	public, err = publicPEM(&key.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: encryptedKeyType, Bytes: body}), public, nil
}

func publicPEM(key *ecdsa.PublicKey) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: publicKeyType, Bytes: der}), nil
}

// SigningKey reads a cosign private key and opens it with password. An
// unencrypted PKCS #8 key, as openssl writes one, is read as it is.
func SigningKey(text, password []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(text)
	if block == nil {
		return nil, errors.New("not a PEM private key")
	}
	plain := block.Bytes
	switch block.Type {
	case encryptedKeyType, olderKeyType:
		opened, err := openKey(block.Bytes, password)
		if err != nil {
			return nil, err
		}
		plain = opened
	case "PRIVATE KEY":
	default:
		return nil, fmt.Errorf("a %s block is not a key Costroid signs with: give a cosign key or a PKCS #8 private key", block.Type)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(plain)
	if err != nil {
		return nil, fmt.Errorf("not a PKCS #8 private key: %w", err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("not an ECDSA P-256 key, the kind cosign makes")
	}
	return key, nil
}

func openKey(body, password []byte) ([]byte, error) {
	var sealed encryptedKey
	if err := json.Unmarshal(body, &sealed); err != nil {
		return nil, fmt.Errorf("not a cosign private key: %w", err)
	}
	if sealed.KDF.Name != "scrypt" || sealed.Cipher.Name != "nacl/secretbox" || len(sealed.Cipher.Nonce) != nonceBytes {
		return nil, errors.New("a cosign private key sealed in a way Costroid does not read")
	}
	params := sealed.KDF.Params
	secret, err := scrypt.Key(password, sealed.KDF.Salt, params.N, params.R, params.P, keyBytes)
	if err != nil {
		return nil, fmt.Errorf("open the private key: %w", err)
	}
	plain, ok := secretbox.Open(nil, sealed.Ciphertext, (*[nonceBytes]byte)(sealed.Cipher.Nonce), (*[keyBytes]byte)(secret))
	if !ok {
		return nil, errors.New("the password does not open the private key")
	}
	return plain, nil
}

// TrustKey reads the public half of a key pair.
func TrustKey(text []byte) (*ecdsa.PublicKey, error) {
	block, _ := pem.Decode(text)
	if block == nil || block.Type != publicKeyType {
		return nil, errors.New("not a PEM public key")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("not a public key: %w", err)
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("not an ECDSA P-256 public key, the kind cosign makes")
	}
	return key, nil
}

// KeyID names a public key in a manifest: the SHA-256 of its DER form.
func KeyID(key *ecdsa.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// Sign gives the signature of data as cosign sign-blob writes it.
func Sign(key *ecdsa.PrivateKey, data []byte) ([]byte, error) {
	digest := sha256.Sum256(data)
	signature, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		return nil, err
	}
	return []byte(base64.StdEncoding.EncodeToString(signature)), nil
}

// Verify checks a signature Sign or cosign sign-blob wrote.
func Verify(key *ecdsa.PublicKey, data, signature []byte) bool {
	raw, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(signature)))
	if err != nil {
		return false
	}
	digest := sha256.Sum256(data)
	return ecdsa.VerifyASN1(key, digest[:], raw)
}
