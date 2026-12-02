package server

import (
	"crypto/tls"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"proximity/internal/config"
)

const tlsFolder = "tls"
const tlsCertificateName = "certificate.pem"
const tlsKeyName = "key.pem"

// NOTE: Without own files the web UI uses a self-signed certificate made on the first start
// and kept in the configuration folder, so the browser warning is accepted only once.
func loadCertificate(options Options) (*tls.Certificate, string, error) {
	if !options.TLS {
		return nil, "", nil
	}
	certificatePath, keyPath, message := options.TLSCertificate, options.TLSKey, ""
	if certificatePath == "" && keyPath == "" {
		folder := filepath.Join(options.ConfigPath, tlsFolder)
		certificatePath = filepath.Join(folder, tlsCertificateName)
		keyPath = filepath.Join(folder, tlsKeyName)
		if created, err := makeCertificate(folder, certificatePath, keyPath); err != nil {
			return nil, "", fmt.Errorf("failed to make TLS certificate: %w", err)
		} else if created {
			message = fmt.Sprintf("created self-signed TLS certificate '%v'", certificatePath)
		}
	} else if certificatePath == "" || keyPath == "" {
		return nil, "", errors.New("TLS certificate and key must be given together")
	}
	if pair, err := tls.LoadX509KeyPair(certificatePath, keyPath); err != nil {
		return nil, "", fmt.Errorf("failed to load TLS certificate '%v': %w", certificatePath, err)
	} else {
		return &pair, message, nil
	}
}

func makeCertificate(folder string, certificatePath string, keyPath string) (bool, error) {
	if _, err := os.Stat(certificatePath); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("failed to check file '%v': %w", certificatePath, err)
	} else if err = os.MkdirAll(folder, 0o700); err != nil {
		return false, fmt.Errorf("failed to create directory '%v': %w", folder, err)
	}
	material, err := config.GenerateMaterial(config.MaterialTLS, config.Material{}, time.Now())
	if err != nil {
		return false, err
	} else if err = config.WriteFile(keyPath, []byte(material.Key)); err != nil {
		return false, err
	} else if err = config.WriteFile(certificatePath, []byte(material.Certificate)); err != nil {
		return false, err
	}
	return true, nil
}
