package certificate

import (
	"beanstack/internal/shared/logging"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"os"
	"time"

	"github.com/The127/go-clock"
	"github.com/The127/go-random"
	"github.com/urfave/cli/v3"
)

var GenerateCommandOptions struct {
	OutputPath      string
	KeyOutputPath   string
	Force           bool
	Organization    string
	CommonName      string
	ValidUntil      time.Time
	ValidFor        time.Duration
	ValidForDays    int32
	RootCertPath    string
	RootCertKeyPath string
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
				TakesFile:   true,
			},
			&cli.StringFlag{
				Name:        "key-output",
				Aliases:     []string{"k"},
				Usage:       "path to write the generated private key to",
				Destination: &GenerateCommandOptions.KeyOutputPath,
				OnlyOnce:    true,
				Required:    false,
				TakesFile:   true,
				DefaultText: "<output>.key",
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
				Aliases:     []string{"O"},
				Usage:       "organization name of the generated certificate",
				Destination: &GenerateCommandOptions.Organization,
				OnlyOnce:    true,
				Required:    true,
			},
			&cli.StringFlag{
				Name:        "common-name",
				Aliases:     []string{"c"},
				Usage:       "common name of the generated certificate",
				Destination: &GenerateCommandOptions.CommonName,
				OnlyOnce:    true,
				Required:    true,
			},

			&cli.StringFlag{
				Name:        "root-cert",
				Aliases:     []string{"r"},
				Usage:       "path to the root certificate (optional)",
				Destination: &GenerateCommandOptions.RootCertPath,
				OnlyOnce:    true,
				TakesFile:   true,
			},
			&cli.StringFlag{
				Name:        "root-cert-key",
				Aliases:     []string{"K"},
				Usage:       "path to the root certificate key (optional)",
				Destination: &GenerateCommandOptions.RootCertPath,
				OnlyOnce:    true,
				TakesFile:   true,
				DefaultText: "<root-cert-path>.key",
			},
		},
		MutuallyExclusiveFlags: []cli.MutuallyExclusiveFlags{
			{
				Flags: [][]cli.Flag{
					{
						&cli.TimestampFlag{
							Name:        "valid-until",
							Aliases:     []string{"u"},
							Usage:       "expiration date of the generated certificate, format: YYYY-MM-DD or YYYY-MM-DDTHH:MM:SSZ",
							Destination: &GenerateCommandOptions.ValidUntil,
							Config: cli.TimestampConfig{
								Layouts: []string{"2006-01-02T15:04:05Z", "2006-01-02"},
							},
							OnlyOnce: true,
							Required: false,
						},
					},
					{
						&cli.DurationFlag{
							Name:        "valid-duration",
							Aliases:     []string{"d"},
							Usage:       "validity duration of the generated certificate, example 1h2m3s",
							Destination: &GenerateCommandOptions.ValidFor,
							OnlyOnce:    true,
							Required:    false,
						},
					},
					{
						&cli.Int32Flag{
							Name:        "valid-days",
							Aliases:     []string{"D"},
							Usage:       "validity duration in calendar days",
							Destination: &GenerateCommandOptions.ValidForDays,
							OnlyOnce:    true,
							Required:    false,
						},
					},
				},
				Required: true,
			},
		},
		Action: generateCmd,
	}
}

func generateCmd(ctx context.Context, _ *cli.Command) error {
	clk := clock.NewSystemClock()
	rnd := random.NewCryptoRandom()

	if GenerateCommandOptions.KeyOutputPath == "" {
		GenerateCommandOptions.KeyOutputPath = GenerateCommandOptions.OutputPath + ".key"
	}

	if GenerateCommandOptions.RootCertPath != "" && GenerateCommandOptions.RootCertKeyPath == "" {
		GenerateCommandOptions.RootCertKeyPath = GenerateCommandOptions.RootCertPath + ".key"
	}

	// Generate Ed25519 key pair
	publicKey, privateKey, err := ed25519.GenerateKey(rnd.Reader())
	if err != nil {
		return fmt.Errorf("generating key pair: %w", err)
	}

	var validUntil time.Time
	if GenerateCommandOptions.ValidFor != 0 {
		validUntil = clk.Now().Add(GenerateCommandOptions.ValidFor)
	} else if GenerateCommandOptions.ValidForDays != 0 {
		validUntil = clk.Now().AddDate(0, 0, int(GenerateCommandOptions.ValidForDays))
	} else {
		validUntil = GenerateCommandOptions.ValidUntil
	}

	// Certificate template
	template := &x509.Certificate{
		Subject: pkix.Name{
			Organization: []string{GenerateCommandOptions.Organization},
			CommonName:   GenerateCommandOptions.CommonName,
		},
		NotBefore:             clk.Now(),
		NotAfter:              validUntil,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}

	// Determine parent (self-signed or signed by existing root)
	var (
		parentCert *x509.Certificate
		parentKey  any
	)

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

		// Load parent key
		rootKeyPEM, err := os.ReadFile(GenerateCommandOptions.RootCertKeyPath)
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
	certDER, err := x509.CreateCertificate(rnd.Reader(), template, parentCert, publicKey, parentKey)
	if err != nil {
		return fmt.Errorf("creating certificate: %w", err)
	}

	// Write certificate
	certFile, err := createFile(GenerateCommandOptions.OutputPath, GenerateCommandOptions.Force)
	if err != nil {
		return fmt.Errorf("creating cert file: %w", err)
	}
	defer logging.CloseAndLog(ctx, certFile, "certificate file")

	err = pem.Encode(certFile, &pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	if err != nil {
		return fmt.Errorf("writing certificate: %w", err)
	}

	if parentCert != template {
		err = pem.Encode(certFile, &pem.Block{Type: "CERTIFICATE", Bytes: parentCert.Raw})
		if err != nil {
			return fmt.Errorf("writing certificate: %w", err)
		}
	}

	err = certFile.Close()
	if err != nil {
		return fmt.Errorf("closing certificate file: %w", err)
	}

	// Write private key
	keyFile, err := createFile(GenerateCommandOptions.KeyOutputPath, GenerateCommandOptions.Force)
	if err != nil {
		return fmt.Errorf("creating key file: %w", err)
	}
	defer logging.CloseAndLog(ctx, keyFile, "private key file")

	b, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return fmt.Errorf("marshaling private key: %w", err)
	}

	err = pem.Encode(keyFile, &pem.Block{Type: "PRIVATE KEY", Bytes: b})
	if err != nil {
		return fmt.Errorf("writing private key: %w", err)
	}

	err = keyFile.Close()
	if err != nil {
		return fmt.Errorf("closing private key file: %w", err)
	}

	fmt.Printf("Certificate written to %s\nPrivate key written to %s\n",
		GenerateCommandOptions.OutputPath, GenerateCommandOptions.KeyOutputPath)

	return nil
}

func createFile(path string, force bool) (*os.File, error) {
	flags := os.O_RDWR | os.O_CREATE | os.O_TRUNC
	if !force {
		flags |= os.O_EXCL
	}

	return os.OpenFile(path, flags, 0o666) //nolint:gosec // The path is the output file the operator names.
}
