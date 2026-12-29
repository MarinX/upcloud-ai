package upc

import (
	"errors"
	"fmt"
	"strings"

	"github.com/UpCloudLtd/upcloud-go-api/credentials"
	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/client"
	"github.com/zalando/go-keyring"
)

// TokenSource says where a token was found. It is safe to log.
type TokenSource string

const (
	// SourceEnv is the UPCLOUD_TOKEN environment variable.
	SourceEnv = TokenSource("env:" + client.EnvToken)
	// SourceKeyring is upctl's shared entry in the system keyring.
	SourceKeyring = TokenSource("keyring:" + credentials.KeyringServiceName)
)

// ErrNoToken is returned when no API token is available.
var ErrNoToken = errors.New("upc: no UpCloud API token found")

// Keyring is the part of a system keyring that upc needs.
type Keyring interface {
	Get(service, user string) (string, error)
}

// SystemKeyring reads the OS keyring (macOS Keychain, Secret Service,
// Windows Credential Manager) through github.com/zalando/go-keyring.
type SystemKeyring struct{}

// Get implements [Keyring].
func (SystemKeyring) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}

// ResolveToken returns the UpCloud API token and where it came from.
//
// It reads UPCLOUD_TOKEN through getenv first (use os.Getenv). If that is
// empty, it reads upctl's shared keyring entry (service "UpCloud", user ""),
// as written by `upctl account login --with-token`. kr may be nil to skip the
// keyring. Username and password are never read. Errors wrap [ErrNoToken] and
// never contain a token value.
func ResolveToken(getenv func(string) string, kr Keyring) (string, TokenSource, error) {
	if t := strings.TrimSpace(getenv(client.EnvToken)); t != "" {
		return t, SourceEnv, nil
	}

	var krErr error
	if kr != nil {
		t, err := kr.Get(credentials.KeyringServiceName, credentials.KeyringTokenUser)
		switch {
		case err == nil:
			if t = strings.TrimSpace(t); t != "" {
				return t, SourceKeyring, nil
			}
		case errors.Is(err, keyring.ErrNotFound):
			// No entry: nothing to report.
		default:
			krErr = err
		}
	}

	const hint = "set " + client.EnvToken + " or run `upctl account login --with-token`"
	if krErr != nil {
		return "", "", fmt.Errorf("%w: %s (keyring %q unavailable: %w)", ErrNoToken, hint, credentials.KeyringServiceName, krErr)
	}
	return "", "", fmt.Errorf("%w: %s", ErrNoToken, hint)
}
