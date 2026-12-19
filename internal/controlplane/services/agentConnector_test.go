package services

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/shared/tlsConfig"
	gotls "crypto/tls"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingTLSProvider struct {
	tlsConfig.Provider

	requestedServerNames []string
}

func (p *recordingTLSProvider) ClientConfig(serverName string) *gotls.Config {
	p.requestedServerNames = append(p.requestedServerNames, serverName)

	return &gotls.Config{ServerName: serverName, MinVersion: gotls.VersionTLS13}
}

func TestConnectDialsTheManagementAddressOfTheNode(t *testing.T) {
	t.Parallel()

	// arrange
	provider := &recordingTLSProvider{}
	connector := NewAgentConnector(provider)
	node := models.NewNode("machine-1", []byte("fingerprint"), "10.255.0.1", 4547, 4548, "default", "x86_64", 4, 1, 1)

	// act
	conn, err := connector.Connect(node)

	// assert
	require.NoError(t, err)
	assert.Equal(t, "https://10.255.0.1:4547", conn.BaseURL)
}

func TestConnectVerifiesTheNodeByItsMachineID(t *testing.T) {
	t.Parallel()

	// arrange
	provider := &recordingTLSProvider{}
	connector := NewAgentConnector(provider)
	node := models.NewNode("machine-1", []byte("fingerprint"), "10.255.0.1", 4547, 4548, "default", "x86_64", 4, 1, 1)

	// act
	_, err := connector.Connect(node)

	// assert
	require.NoError(t, err)
	assert.Equal(t, []string{"machine-1"}, provider.requestedServerNames)
}
