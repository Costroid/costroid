package prices

import (
	"crypto/ecdsa"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testdata/cosign holds a key pair that cosign v3.0.6 wrote with
// generate-key-pair, under the password below, and its signature of blob
// from sign-blob --key. The key signs nothing else.
const cosignPassword = "a test key, made by cosign v3.0.6"

type testKey struct {
	private *ecdsa.PrivateKey
	public  *ecdsa.PublicKey
}

func newTestKey(t *testing.T) *testKey {
	t.Helper()
	private, public, err := NewKeyPair([]byte("test"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := SigningKey(private, []byte("test"))
	if err != nil {
		t.Fatal(err)
	}
	trust, err := TrustKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return &testKey{private: key, public: trust}
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "cosign", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAKeyAndSignatureCosignWroteAreReadAndOursVerifyWithItsPublicKey(t *testing.T) {
	public, err := TrustKey(readTestdata(t, "cosign.pub"))
	if err != nil {
		t.Fatal(err)
	}
	blob := readTestdata(t, "blob")
	if !Verify(public, blob, readTestdata(t, "blob.sig")) {
		t.Fatal("cosign's signature of blob does not verify")
	}
	private, err := SigningKey(readTestdata(t, "cosign.key"), []byte(cosignPassword))
	if err != nil {
		t.Fatal(err)
	}
	if KeyID(&private.PublicKey) != KeyID(public) {
		t.Fatal("cosign's private key opens to another key than its public key")
	}
	signature, err := Sign(private, blob)
	if err != nil {
		t.Fatal(err)
	}
	if !Verify(public, blob, signature) {
		t.Error("a signature made with cosign's key does not verify with cosign's public key")
	}
	if _, err := SigningKey(readTestdata(t, "cosign.key"), []byte("another password")); err == nil || !strings.Contains(err.Error(), "password") {
		t.Errorf("a wrong password gave %v", err)
	}
}

func TestAKeyPairWeWriteHasCosignsShape(t *testing.T) {
	private, public, err := NewKeyPair([]byte("test"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(private), "-----BEGIN ENCRYPTED SIGSTORE PRIVATE KEY-----\n") || !strings.HasPrefix(string(public), "-----BEGIN PUBLIC KEY-----\n") {
		t.Errorf("the key pair reads\n%s%s", private, public)
	}
	if _, err := SigningKey(private, []byte("test")); err != nil {
		t.Error(err)
	}
}

func TestASignedBundleVerifiesOnlyWithItsKey(t *testing.T) {
	key, other := newTestKey(t), newTestKey(t)
	out := t.TempDir()
	m := writeBundle(t, out, invented, key)
	bundle, err := Open(out, key.public)
	if err != nil {
		t.Fatal(err)
	}
	if !bundle.Checked || m.Signer == nil || m.Signer.KeySHA256 != KeyID(key.public) {
		t.Fatalf("a signed bundle opened as checked %v with signer %+v", bundle.Checked, m.Signer)
	}
	answer, err := bundle.Lookup(Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Attributes: map[string]string{"Operating System": "Windows"}, At: december})
	if err != nil || answer.Unsigned != "" {
		t.Errorf("a price from a checked bundle gave %v, note %q", err, answer.Unsigned)
	}
	var mismatch *SignatureMismatch
	if _, err := Open(out, other.public); !errors.As(err, &mismatch) {
		t.Errorf("another trust key gave %v", err)
	}
	manifest := filepath.Join(out, m.BundleID, ManifestFile)
	text, _ := os.ReadFile(manifest)
	os.WriteFile(manifest, []byte(strings.Replace(string(text), `"version": "test"`, `"version": "tset"`, 1)), 0o644)
	if _, err := Open(out, key.public); !errors.As(err, &mismatch) {
		t.Errorf("a changed manifest gave %v", err)
	}
	// A byte that leaves the manifest no JSON at all is the signature's
	// failure too, never a manifest that could not be read.
	os.WriteFile(manifest, []byte("["+string(text[1:])), 0o644)
	if _, err := Open(out, key.public); !errors.As(err, &mismatch) {
		t.Errorf("a manifest that is no longer JSON gave %v", err)
	}
	os.WriteFile(manifest, text, 0o644)
	if _, err := Open(out, key.public); err != nil {
		t.Fatalf("the manifest put back gave %v", err)
	}
	os.Remove(filepath.Join(out, m.BundleID, SignatureFile))
	if _, err := Open(out, key.public); !errors.As(err, &mismatch) || !strings.Contains(err.Error(), "has no manifest.sig") {
		t.Errorf("a signed bundle with its signature removed gave %v", err)
	}
	unsigned := t.TempDir()
	writeBundle(t, unsigned, invented, nil)
	if _, err := Open(unsigned, key.public); !errors.As(err, &mismatch) || !strings.Contains(err.Error(), "unsigned") {
		t.Errorf("an unsigned bundle under a trust key gave %v", err)
	}
}
