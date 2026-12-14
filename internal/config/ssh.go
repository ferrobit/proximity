package config

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

const privateKeyMark = "PRIVATE KEY"

func (options *SSHOptions) normalize() {
	options.Server = strings.TrimSpace(options.Server)
	options.Username = strings.TrimSpace(options.Username)
	if options.Port == 0 {
		options.Port = defaultSSHPort
	}
	if options.PrivateKey = strings.TrimSpace(strings.ReplaceAll(options.PrivateKey, "\r",
		"")); options.PrivateKey != "" {
		options.PrivateKey += "\n"
	} else {
		options.PrivateKeyPassphrase = ""
	}
	lines := []string{}
	for line := range strings.SplitSeq(strings.ReplaceAll(options.HostKey, "\r", ""), "\n") {
		if fields := strings.Fields(line); len(fields) >= 3 && !isKeyType(fields[0]) &&
			isKeyType(fields[1]) {
			lines = append(lines, strings.Join(fields[1:], " "))
		} else if len(fields) != 0 {
			lines = append(lines, strings.Join(fields, " "))
		}
	}
	options.HostKey = strings.Join(lines, "\n")
}

// NOTE: A line of ssh-keyscan or known_hosts starts with the host: it is dropped.
func isKeyType(field string) bool {
	return strings.HasPrefix(field, "ssh-") || strings.HasPrefix(field, "ecdsa-") ||
		strings.HasPrefix(field, "sk-")
}

// NOTE: mihomo reads a private key that has no "PRIVATE KEY" line as a path to a file: only
// the text of a key is taken. A key and its passphrase are checked here, so a wrong one is
// told when saving, not by a failing router.
func (options *SSHOptions) validate() error {
	if err := validateServer(options.Server, options.Port); err != nil {
		return err
	} else if options.Username == "" || strings.ContainsAny(options.Username, " \t\n") {
		return fmt.Errorf("invalid SSH user name '%v'", options.Username)
	} else if options.Password == "" && options.PrivateKey == "" {
		return errors.New("SSH password or private key does not exist")
	}
	if options.PrivateKey != "" {
		if err := checkPrivateKey(options.PrivateKey, options.PrivateKeyPassphrase); err != nil {
			return err
		}
	}
	for _, line := range options.HostKeys() {
		if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line)); err != nil {
			return fmt.Errorf("cannot parse %q as SSH host key: %w", line, err)
		}
	}
	return nil
}

func checkPrivateKey(key string, passphrase string) error {
	if !strings.Contains(key, privateKeyMark) {
		return errors.New("SSH private key is not a key text (-----BEGIN … PRIVATE KEY-----)")
	}
	var err error
	if passphrase != "" {
		_, err = ssh.ParsePrivateKeyWithPassphrase([]byte(key), []byte(passphrase))
	} else {
		_, err = ssh.ParsePrivateKey([]byte(key))
	}
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		return errors.New("SSH private key is encrypted: its passphrase does not exist")
	} else if err != nil {
		return fmt.Errorf("failed to read SSH private key: %w", err)
	}
	return nil
}

// HostKeys are the keys the server may show, one per line as in known_hosts without the host
// (ssh-ed25519 AAAA…); none: any key is accepted.
func (options *SSHOptions) HostKeys() []string {
	if options.HostKey == "" {
		return []string{}
	}
	return strings.Split(options.HostKey, "\n")
}
