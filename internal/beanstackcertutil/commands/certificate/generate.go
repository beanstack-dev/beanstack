package certificate

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"os"
	"time"

	"beanstack/internal/utils/files"

	"github.com/urfave/cli/v3"
)

var GenerateCommandOptions struct {
	OutputPath   string
	Force        bool
	Organization string
	CommonName   string
	ValidUntil   time.Time
	RootCertPath string
}

func GenerateCommand() *cli.Command {
	return &cli.Command{
		Name:  "generate",
		Usage: "generate a new root or signed certificate",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "output",
				Aliases:     []string{"o"},
				Usage:       "path to write the generated certificate to",
				Destination: &GenerateCommandOptions.OutputPath,
				OnlyOnce:    true,
				Required:    true,
			},
			&cli.BoolFlag{
				Name:        "force",
				Aliases:     []string{"f"},
				Usage:       "overwrite existing output file",
				Destination: &GenerateCommandOptions.Force,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "organization",
				Aliases:     []string{"org"},
				Usage:       "organization name of the generated certificate",
				Destination: &GenerateCommandOptions.Organization,
				OnlyOnce:    true,
				Required:    true,
			},
			&cli.StringFlag{
				Name:        "common-name",
				Aliases:     []string{"cn"},
				Usage:       "common name of the generated certificate",
				Destination: &GenerateCommandOptions.CommonName,
				OnlyOnce:    true,
				Required:    true,
			},
			&cli.TimestampFlag{
				Name:        "valid-until",
				Aliases:     []string{"v"},
				Usage:       "expiration date of the generated certificate, format: YYYY-MM-DD or YYYY-MM-DDTHH:MM:SSZ",
				Destination: &GenerateCommandOptions.ValidUntil,
				Config: cli.TimestampConfig{
					Layouts: []string{"2006-01-02T15:04:05Z", "2006-01-02"},
				},
				OnlyOnce: true,
			},
			&cli.StringFlag{
				Name:        "root-cert-path",
				Aliases:     []string{"r"},
				Usage:       "path to the root certificate (optional)",
				Destination: &GenerateCommandOptions.RootCertPath,
				OnlyOnce:    true,
			},
		},
		Action: generateCmd,
	}
}

func generateCmd(_ context.Context, _ *cli.Command) error {
	// Check output file
	if err := handleExistingOutputFile(); err != nil {
		return err
	}

	// Generate Ed25519 key pair
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generating key pair: %w", err)
	}

	// Certificate template
	template := &x509.Certificate{
		Subject: pkix.Name{
			Organization: []string{GenerateCommandOptions.Organization},
			CommonName:   GenerateCommandOptions.CommonName,
		},
		NotBefore:             time.Now(),
		NotAfter:              GenerateCommandOptions.ValidUntil,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}

	// Determine parent (self-signed or signed by existing root)
	var parentCert *x509.Certificate
	var parentKey any
	if GenerateCommandOptions.RootCertPath != "" {
		// Load parent cert
		rootCertPEM, err := os.ReadFile(GenerateCommandOptions.RootCertPath)
		if err != nil {
			return fmt.Errorf("reading root cert: %w", err)
		}

		block, _ := pem.Decode(rootCertPEM)
		if block == nil || block.Type != "CERTIFICATE" {
			return fmt.Errorf("failed to decode root certificate")
		}

		parentCert, err = x509.ParseCertificate(block.Bytes)
		if err != nil {
			return fmt.Errorf("parsing root certificate: %w", err)
		}

		// Load parent key (assumes same path + ".key")
		rootKeyPEM, err := os.ReadFile(GenerateCommandOptions.RootCertPath + ".key")
		if err != nil {
			return fmt.Errorf("reading root key: %w", err)
		}

		block, _ = pem.Decode(rootKeyPEM)
		if block == nil || block.Type != "PRIVATE KEY" {
			return fmt.Errorf("failed to decode root private key")
		}

		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return fmt.Errorf("parsing root key: %w", err)
		}

		parentKey = key
	} else {
		// Self-signed
		parentCert = template
		parentKey = privateKey
	}

	// Create certificate
	certDER, err := x509.CreateCertificate(rand.Reader, template, parentCert, publicKey, parentKey)
	if err != nil {
		return fmt.Errorf("creating certificate: %w", err)
	}

	// Write certificate
	certFile, err := os.Create(GenerateCommandOptions.OutputPath)
	if err != nil {
		return fmt.Errorf("creating cert file: %w", err)
	}
	defer certFile.Close()

	err = pem.Encode(certFile, &pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	if err != nil {
		return fmt.Errorf("writing certificate: %w", err)
	}

	// Write private key
	keyFile, err := os.Create(GenerateCommandOptions.OutputPath + ".key")
	if err != nil {
		return fmt.Errorf("creating key file: %w", err)
	}
	defer keyFile.Close()

	b, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return fmt.Errorf("marshaling private key: %w", err)
	}

	err = pem.Encode(keyFile, &pem.Block{Type: "PRIVATE KEY", Bytes: b})
	if err != nil {
		return fmt.Errorf("writing private key: %w", err)
	}

	fmt.Printf("Certificate written to %s\nPrivate key written to %s.key\n",
		GenerateCommandOptions.OutputPath, GenerateCommandOptions.OutputPath)

	return nil
}

func handleExistingOutputFile() error {
	exists, err := files.Exists(GenerateCommandOptions.OutputPath)
	if err != nil {
		return fmt.Errorf("checking if output file exists: %w", err)
	}

	if exists {
		if !GenerateCommandOptions.Force {
			return fmt.Errorf("output file already exists: %s", GenerateCommandOptions.OutputPath)
		}

		if err := os.Remove(GenerateCommandOptions.OutputPath); err != nil {
			return fmt.Errorf("removing existing output file: %w", err)
		}
		if err := os.Remove(GenerateCommandOptions.OutputPath + ".key"); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("removing existing key file: %w", err)
		}
	}

	return nil
}
