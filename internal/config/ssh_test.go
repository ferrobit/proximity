package config

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func sampleSSHKey(t *testing.T, passphrase string) (string, string) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	var block *pem.Block
	if passphrase != "" {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(private, "", []byte(passphrase))
	} else {
		block, err = ssh.MarshalPrivateKey(private, "")
	}
	require.NoError(t, err)
	key, err := ssh.NewPublicKey(public)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(block)),
		strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

func TestAddOutbound_SSH(t *testing.T) {
	config := makeConfig(t)
	key, host := sampleSSHKey(t, "")
	encrypted, _ := sampleSSHKey(t, "phrase")
	outbound, err := config.AddOutbound(Outbound{Type: TypeSSH, SSH: &SSHOptions{
		Server: " VPS.example.com ", Username: " root ", PrivateKey: "\r\n" + key + "\r\n",
		HostKey: "\n " + host + " \r\n\nvps.example.com " + host + "\n"}})
	require.NoError(t, err)
	require.Equal(t, "SSH 1", outbound.ID)
	require.Equal(t, SSHOptions{Server: "VPS.example.com", Port: 22, Username: "root",
		PrivateKey: key, HostKey: host + "\n" + host}, *outbound.SSH)
	require.Equal(t, []string{host, host}, outbound.SSH.HostKeys())
	require.Equal(t, CarrierTCP, outbound.Carrier())
	require.False(t, outbound.IsProxy())
	require.Nil(t, outbound.Monitoring)
	require.Equal(t, []string{"vps.example.com"}, outbound.Hosts())
	{
		clone := outbound.Clone()
		clone.SSH.PrivateKey = "x"
		require.Equal(t, key, outbound.SSH.PrivateKey)
	}
	{
		outbound, err := config.AddOutbound(Outbound{Type: TypeSSH, SSH: &SSHOptions{
			Server: "192.0.2.1", Port: 2222, Username: "u", Password: "p",
			PrivateKeyPassphrase: "dropped without a key"}})
		require.NoError(t, err)
		require.Equal(t, SSHOptions{Server: "192.0.2.1", Port: 2222, Username: "u",
			Password: "p"}, *outbound.SSH)
		require.Empty(t, outbound.SSH.HostKeys())
		_, err = config.AddOutbound(Outbound{Type: TypeSSH, SSH: &SSHOptions{Server: "a",
			Username: "u", PrivateKey: encrypted, PrivateKeyPassphrase: "phrase"}})
		require.NoError(t, err)
	}
	for _, item := range []struct {
		options SSHOptions
		message string
	}{
		{SSHOptions{Username: "u", Password: "p"}, "invalid server address ''"},
		{SSHOptions{Server: "a", Port: 70000, Username: "u", Password: "p"}, "invalid port (70000)"},
		{SSHOptions{Server: "a", Password: "p"}, "invalid SSH user name ''"},
		{SSHOptions{Server: "a", Username: "a b", Password: "p"}, "invalid SSH user name 'a b'"},
		{SSHOptions{Server: "a", Username: "u"}, "SSH password or private key does not exist"},
		{SSHOptions{Server: "a", Username: "u", PrivateKey: "/root/.ssh/id_ed25519"},
			"SSH private key is not a key text"},
		{SSHOptions{Server: "a", Username: "u", PrivateKey: "-----BEGIN OPENSSH PRIVATE KEY-----\nbroken\n"},
			"failed to read SSH private key"},
		{SSHOptions{Server: "a", Username: "u", PrivateKey: encrypted},
			"SSH private key is encrypted: its passphrase does not exist"},
		{SSHOptions{Server: "a", Username: "u", PrivateKey: encrypted, PrivateKeyPassphrase: "wrong"},
			"failed to read SSH private key"},
		{SSHOptions{Server: "a", Username: "u", Password: "p", HostKey: "ssh-ed25519 broken"},
			"cannot parse \"ssh-ed25519 broken\" as SSH host key"},
	} {
		_, err := config.AddOutbound(Outbound{Type: TypeSSH, SSH: &item.options})
		require.ErrorContains(t, err, item.message)
	}
}
