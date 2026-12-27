package store_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestVerifyCAWithoutARootChecksTheHost holds sslmode=verify-ca, in a database
// URL that names no root certificate, to the host's own name. The certificate is
// then checked against the system's authorities, and anyone can have one of
// theirs for a host of their own. pgx took such a certificate for any host
// until 5.14.0, so whoever stood on the way could read the password.
func TestVerifyCAWithoutARootChecksTheHost(t *testing.T) {
	const leafFile = "COSTROID_TEST_LEAF"
	if path := os.Getenv(leafFile); path != "" {
		leaf, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for host, taken := range map[string]bool{"own.example": true, "db.example": false} {
			config, err := pgxpool.ParseConfig("postgres://costroid_app:secret@" + host + "/costroid?sslmode=verify-ca")
			if err != nil {
				t.Fatal(err)
			}
			err = config.ConnConfig.TLSConfig.VerifyPeerCertificate([][]byte{leaf}, nil)
			if (err == nil) != taken {
				t.Errorf("a certificate for own.example, met at %s: %v", host, err)
			}
		}
		return
	}

	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		t.Skip("Go reads this system's authorities from no file")
	}

	// The system's authorities are read once in a process, so the test runs
	// itself again with one of its own in their place.
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authority := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	host := &x509.Certificate{
		SerialNumber: big.NewInt(2), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"own.example"},
	}
	dir := t.TempDir()
	root, leaf := filepath.Join(dir, "root.pem"), filepath.Join(dir, "leaf.der")
	for path, certificate := range map[string]*x509.Certificate{root: authority, leaf: host} {
		der, err := x509.CreateCertificate(rand.Reader, certificate, authority, key.Public(), key)
		if err != nil {
			t.Fatal(err)
		}
		if path == root {
			der = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
		}
		if err := os.WriteFile(path, der, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "PG") {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, leafFile+"="+leaf, "SSL_CERT_FILE="+root, "SSL_CERT_DIR="+dir, "HOME="+dir)
	if output, err := command.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, output)
	}
}
