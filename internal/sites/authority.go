package sites

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"proximity/internal/config"
)

// NOTE: HTTPS of the static sites is answered with certificates of an own CA, made on the
// first HTTPS request and kept in the configuration folder: a client that trusts this CA once
// trusts every site, whatever names are added later. Leaf certificates live in memory.
type authority struct {
	mutex  sync.Mutex
	folder string
	cert   *x509.Certificate
	key    *ecdsa.PrivateKey
	leaves map[string]*tls.Certificate
}

const authorityCertificateName = "ca.pem"
const authorityKeyName = "ca-key.pem"
const authorityName = "Proximity static sites CA"
const authorityLifetime = 10 * 365 * 24 * time.Hour
const leafLifetime = 397 * 24 * time.Hour
const backdate = time.Hour

func newAuthority(folder string) *authority {
	return &authority{folder: folder, leaves: map[string]*tls.Certificate{}}
}

func (authority *authority) certificate() ([]byte, error) {
	authority.mutex.Lock()
	defer authority.mutex.Unlock()
	if err := authority.load(time.Now()); err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: authority.cert.Raw}), nil
}

func (authority *authority) issue(name string, now time.Time) (*tls.Certificate, error) {
	authority.mutex.Lock()
	defer authority.mutex.Unlock()
	if name == "" {
		return nil, errors.New("server name is empty")
	} else if leaf, found := authority.leaves[name]; found && now.Before(leaf.Leaf.NotAfter) {
		return leaf, nil
	} else if err := authority.load(now); err != nil {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate private key: %w", err)
	}
	template, err := makeTemplate(name, now, leafLifetime)
	if err != nil {
		return nil, err
	}
	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	if address, err := netip.ParseAddr(name); err == nil {
		template.IPAddresses = append(template.IPAddresses, address.AsSlice())
	} else {
		template.DNSNames = []string{name}
	}
	data, err := x509.CreateCertificate(rand.Reader, template, authority.cert, &key.PublicKey,
		authority.key)
	if err != nil {
		return nil, fmt.Errorf("failed to create certificate '%v': %w", name, err)
	}
	parsed, err := x509.ParseCertificate(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse certificate '%v': %w", name, err)
	}
	leaf := &tls.Certificate{Certificate: [][]byte{data, authority.cert.Raw}, PrivateKey: key,
		Leaf: parsed}
	authority.leaves[name] = leaf
	return leaf, nil
}

func (authority *authority) load(now time.Time) error {
	if authority.cert != nil {
		return nil
	}
	certificatePath := filepath.Join(authority.folder, authorityCertificateName)
	keyPath := filepath.Join(authority.folder, authorityKeyName)
	if pair, err := tls.LoadX509KeyPair(certificatePath, keyPath); err == nil {
		key, found := pair.PrivateKey.(*ecdsa.PrivateKey)
		if !found {
			return fmt.Errorf("unexpected private key type of '%v'", keyPath)
		}
		authority.cert, authority.key = pair.Leaf, key
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to load CA '%v': %w", certificatePath, err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("failed to generate private key: %w", err)
	}
	template, err := makeTemplate(authorityName, now, authorityLifetime)
	if err != nil {
		return err
	}
	template.IsCA, template.KeyUsage = true, x509.KeyUsageCertSign|x509.KeyUsageCRLSign
	template.MaxPathLenZero = true
	data, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return fmt.Errorf("failed to create CA certificate: %w", err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return fmt.Errorf("failed to encode private key: %w", err)
	} else if err = config.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY",
		Bytes: encoded})); err != nil {
		return err
	} else if err = config.WriteFile(certificatePath, pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: data})); err != nil {
		return err
	}
	parsed, err := x509.ParseCertificate(data)
	if err != nil {
		return fmt.Errorf("failed to parse CA certificate: %w", err)
	}
	authority.cert, authority.key = parsed, key
	return nil
}

func makeTemplate(name string, now time.Time, lifetime time.Duration) (*x509.Certificate,
	error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if err != nil {
		return nil, fmt.Errorf("failed to read random data: %w", err)
	}
	return &x509.Certificate{SerialNumber: serial.Add(serial, big.NewInt(1)),
		Subject:   pkix.Name{CommonName: name, Organization: []string{"Proximity"}},
		NotBefore: now.Add(-backdate), NotAfter: now.Add(lifetime),
		BasicConstraintsValid: true}, nil
}
