package certificate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"

	"github.com/urfave/cli/v3"
)

var FingerprintOptions struct {
	CertificatePath string
	NoNewline       bool
}

func FingerprintCommand() *cli.Command {
	return &cli.Command{
		Name:  "fingerprint",
		Usage: "Print the fingerprint of a certificate",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "certificate",
				Aliases:     []string{"c"},
				Usage:       "path to the certificate",
				Destination: &FingerprintOptions.CertificatePath,
				OnlyOnce:    true,
				Required:    true,
				TakesFile:   true,
			},
			&cli.BoolFlag{
				Name:        "no-newline",
				Aliases:     []string{"n"},
				Usage:       "do not print a newline after the fingerprint",
				Destination: &FingerprintOptions.NoNewline,
				OnlyOnce:    true,
			},
		},
		Action: fingerprintCmd,
	}
}

func fingerprintCmd(_ context.Context, _ *cli.Command) error {
	certPEM, err := os.ReadFile(FingerprintOptions.CertificatePath)
	if err != nil {
		return fmt.Errorf("reading certificate file: %w", err)
	}

	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return fmt.Errorf("failed to decode certificate")
	}

	fingerprint := sha256.Sum256(block.Bytes)
	fingerprintString := hex.EncodeToString(fingerprint[:])

	if FingerprintOptions.NoNewline {
		fmt.Print(fingerprintString)
	} else {
		fmt.Println(fingerprintString)
	}

	return nil
}
