package tlsConfig

import (
	"beanstack/internal/shared/logging"
	"bytes"
	"crypto/sha256"
	gotls "crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"sync"

	"github.com/The127/go-clock"
)

type Provider interface {
	ServerConfig() *gotls.Config
	ClientConfig(serverName string) *gotls.Config
	ClientConfigWithFingerprint(serverName string, fingerprint []byte) *gotls.Config
	ClientConfigWithoutVerify(serverName string) *gotls.Config
	ReloadCertificateAndKey() error
	GetRootCertificateFingerprint() []byte
}

type Options struct {
	Clock                   clock.Service
	CertificateChainPath    string
	PrivateKeyPath          string
	ValidatePeerFingerprint func(peerName string, fingerprint []byte) error
	InsecureSkipVerify      bool
}

func NewProvider(opts Options) (Provider, error) {
	t := &provider{
		opts: opts,
	}

	err := t.loadCert()
	if err != nil {
		return nil, err
	}

	return t, nil
}

type provider struct {
	opts Options

	cert *gotls.Certificate
	mu   sync.RWMutex
}

func rawCertificates(state gotls.ConnectionState) [][]byte {
	raw := make([][]byte, 0, len(state.PeerCertificates))
	for _, certificate := range state.PeerCertificates {
		raw = append(raw, certificate.Raw)
	}

	return raw
}

func (t *provider) ServerConfig() *gotls.Config {
	cfg := &gotls.Config{
		GetCertificate: func(_ *gotls.ClientHelloInfo) (*gotls.Certificate, error) {
			return t.getCertificate(), nil
		},
	}

	if !t.opts.InsecureSkipVerify {
		cfg.VerifyConnection = func(state gotls.ConnectionState) error {
			err := t.verifyCertificateChain(rawCertificates(state), nil, nil)
			if err != nil {
				logging.Logger.Debugf("certificate verification failed: %v", err)
			}

			return err
		}
		cfg.ClientAuth = gotls.RequireAnyClientCert
	}

	return cfg
}

func (t *provider) clientConfig(serverName string, fingerprint []byte, verify bool) *gotls.Config {
	cfg := &gotls.Config{
		GetClientCertificate: func(_ *gotls.CertificateRequestInfo) (*gotls.Certificate, error) {
			return t.getCertificate(), nil
		},
		RootCAs:            &x509.CertPool{},
		InsecureSkipVerify: true, //nolint:gosec // VerifyConnection pins the peer's fingerprint instead of trusting a CA.
	}

	if !t.opts.InsecureSkipVerify && verify {
		cfg.VerifyConnection = func(state gotls.ConnectionState) error {
			var expectedName *string
			if serverName != "" {
				expectedName = &serverName
			}

			err := t.verifyCertificateChain(rawCertificates(state), expectedName, fingerprint)
			if err != nil {
				logging.Logger.Debugf("certificate verification failed: %v", err)
			}

			return err
		}
	}

	return cfg
}

func (t *provider) ClientConfigWithoutVerify(serverName string) *gotls.Config {
	return t.clientConfig(serverName, nil, false)
}

func (t *provider) ClientConfigWithFingerprint(serverName string, fingerprint []byte) *gotls.Config {
	return t.clientConfig(serverName, fingerprint, true)
}

func (t *provider) ClientConfig(serverName string) *gotls.Config {
	return t.clientConfig(serverName, nil, true)
}

func (t *provider) ReloadCertificateAndKey() error {
	return t.loadCert()
}

func (t *provider) getCertificate() *gotls.Certificate {
	t.mu.RLock()
	defer t.mu.RUnlock()

	return t.cert
}

func (t *provider) verifyCertificateChain(rawCerts [][]byte, expectedPeerName *string, fingerprintOverride []byte) error {
	var certs []*x509.Certificate

	for _, certBytes := range rawCerts {
		cert, err := x509.ParseCertificate(certBytes)
		if err != nil {
			return err
		}

		certs = append(certs, cert)
	}

	if len(certs) == 0 {
		return fmt.Errorf("no certificates")
	}

	leaf := certs[0]

	if expectedPeerName != nil && *expectedPeerName != leaf.Subject.CommonName {
		return fmt.Errorf("wrong peer, expected %q but got %q", *expectedPeerName, leaf.Subject.CommonName)
	}

	root := certs[len(certs)-1]
	rootFingerprint := sha256.Sum256(root.Raw)

	if fingerprintOverride != nil {
		if !bytes.Equal(rootFingerprint[:], fingerprintOverride) {
			return fmt.Errorf("invalid fingerprint, expected %s but got %s", hex.EncodeToString(rootFingerprint[:]), hex.EncodeToString(fingerprintOverride[:]))
		}
	} else {
		err := t.opts.ValidatePeerFingerprint(leaf.Subject.CommonName, rootFingerprint[:])
		if err != nil {
			return err
		}
	}

	now := t.opts.Clock.Now()

	current := leaf
	for _, next := range certs[1:] {
		// TODO: the comment for this function advises to use Verify instead, but that is not suitable for our purpose
		// 	     figure out if this is really secure
		err := current.CheckSignatureFrom(next)
		if err != nil {
			return err
		}

		if now.Before(current.NotBefore) || now.After(current.NotAfter) {
			return fmt.Errorf("certificate is not valid yet or has expired")
		}

		current = next
	}

	return nil
}

func (t *provider) loadCert() error {
	certBytes, err := os.ReadFile(t.opts.CertificateChainPath)
	if err != nil {
		return fmt.Errorf("reading certificate file: %w", err)
	}

	var (
		rawCerts [][]byte
		leaf     *x509.Certificate
	)

	for {
		var block *pem.Block

		block, certBytes = pem.Decode(certBytes)
		if block == nil {
			if len(certBytes) > 0 {
				return fmt.Errorf("failed to parse certificate chain PEM")
			}

			break
		}

		if block.Type != "CERTIFICATE" {
			return fmt.Errorf("certificate chain contains PEM block of type %s, expected CERTIFICATE", block.Type)
		}

		if leaf == nil {
			leaf, err = x509.ParseCertificate(block.Bytes)
			if err != nil {
				return fmt.Errorf("failed to parse x509 certificate: %w", err)
			}
		}

		rawCerts = append(rawCerts, block.Bytes)
	}

	keyBytes, err := os.ReadFile(t.opts.PrivateKeyPath)
	if err != nil {
		return fmt.Errorf("reading key file: %w", err)
	}

	block, rest := pem.Decode(keyBytes)
	if block == nil {
		return fmt.Errorf("failed to parse key PEM")
	}

	if len(rest) > 0 {
		return fmt.Errorf("unexpected data at end of key PEM")
	}

	if block.Type != "PRIVATE KEY" {
		return fmt.Errorf("key container PEM block of type %s, expected PRIVATE KEY", block.Type)
	}

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return err
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.cert = &gotls.Certificate{
		Certificate: rawCerts,
		PrivateKey:  key,
		Leaf:        leaf,
	}

	return nil
}

func (t *provider) GetRootCertificateFingerprint() []byte {
	t.mu.RLock()
	defer t.mu.RUnlock()

	fingerprint := sha256.Sum256(t.cert.Certificate[len(t.cert.Certificate)-1])

	return fingerprint[:]
}
