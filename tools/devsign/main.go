// devsign creates the local self-signed code signing certificate used by
// scripts/build.ps1 and scripts/build.sh when no real certificate is
// configured. The resulting PKCS#12 file is handed to NSGo's -certificate
// flag, so dev and release builds share the same pure-Go Authenticode
// signing path (important on Windows: sign_command goes through cmd /c and
// mangles non-ASCII paths).
//
// The private key is cached in the user's cache dir, never in the repo, and
// the PFX is ignored by git. A self-signed signature is genuine Authenticode
// but is NOT trusted by Windows SmartScreen: it is for local builds only.
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/cmd/nsgo/authenticode"
	"software.sslmate.com/src/go-pkcs12"
)

const (
	devSubject   = "SimpleRemind Development"
	devPassword  = "simpleremind-dev"
	pfxMode      = 0o600
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: devsign -init <pfx-path> | devsign -verify <file>")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "-init":
		err = initPFX(os.Args[2])
	case "-verify":
		err = verify(os.Args[2])
	default:
		fmt.Fprintln(os.Stderr, "usage: devsign -init <pfx-path> | devsign -verify <file>")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "devsign:", err)
		os.Exit(1)
	}
}

func initPFX(path string) error {
	existing, err := os.ReadFile(path)
	if err == nil {
		// Reuse the same certificate across builds so SmartScreen/signature
		// history sees a consistent signer on this machine.
		if _, _, err := pkcs12.Decode(existing, devPassword); err == nil {
			return nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	key, cert, err := loadOrCreate()
	if err != nil {
		return err
	}
	pfx, err := pkcs12.Modern.Encode(key, cert, nil, devPassword)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, pfx, pfxMode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func verify(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !authenticode.Signed(data) {
		return fmt.Errorf("%s: no Authenticode signature", path)
	}
	fmt.Printf("%s: Authenticode signature present\n", path)
	return nil
}

func loadOrCreate() (*rsa.PrivateKey, *x509.Certificate, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, nil, err
	}
	dir := filepath.Join(cache, "SimpleRemind")
	keyPath := filepath.Join(dir, "dev-sign-key.pem")
	certPath := filepath.Join(dir, "dev-sign-cert.pem")

	if key, cert, err := load(keyPath, certPath); err == nil {
		return key, cert, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("reading cached dev certificate: %w", err)
	}

	private, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: devSubject},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(5, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &private.PublicKey, private)
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, err
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(private),
	})
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := writeAtomic(keyPath, keyPEM, 0o600); err != nil {
		return nil, nil, err
	}
	if err := writeAtomic(certPath, certPEM, 0o644); err != nil {
		return nil, nil, err
	}
	fmt.Printf("devsign: created self-signed dev certificate %q\n", devSubject)
	return private, cert, nil
}

func load(keyPath, certPath string) (*rsa.PrivateKey, *x509.Certificate, error) {
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, err
	}
	block, _ := pem.Decode(keyPEM)
	if block == nil || !strings.Contains(block.Type, "PRIVATE KEY") {
		return nil, nil, fmt.Errorf("%s: not a PEM private key", keyPath)
	}
	private, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		parsed, err2 := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err2 != nil {
			return nil, nil, err
		}
		var ok bool
		private, ok = parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, nil, errors.New("dev certificate key is not RSA")
		}
	}
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, err
	}
	certBlock, _ := pem.Decode(certPEM)
	if certBlock == nil || certBlock.Type != "CERTIFICATE" {
		return nil, nil, fmt.Errorf("%s: not a PEM certificate", certPath)
	}
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, nil, err
	}
	if time.Now().After(cert.NotAfter) {
		return nil, nil, fmt.Errorf("dev certificate expired at %s", cert.NotAfter.Format(time.RFC3339))
	}
	return private, cert, nil
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
