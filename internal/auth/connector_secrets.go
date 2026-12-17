package auth

import (
	"encoding/json"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/keychain"
)

// ConnectorSecrets, when set (the app sets the Keychain at start), holds the
// secret parts of connector credentials ("connector-…"): the credential file
// keeps only a placeholder. Provider API keys are unaffected. Unset, as in
// tests, everything stays in the private file as before.
var ConnectorSecrets keychain.Backend

const inKeychain = "@keychain"

type connectorSecret struct {
	Key, Access, Refresh, OAuthClientSecret string `json:",omitempty"`
}

func connectorCredential(provider string) bool { return strings.HasPrefix(provider, "connector-") }

// sealConnectorSecrets moves secret fields to the backend before the file
// is written; secrets of connectors no longer present are deleted.
func sealConnectorSecrets(credentials map[string]Credential, previous map[string]bool) (map[string]Credential, error) {
	if ConnectorSecrets == nil {
		return credentials, nil
	}
	out := make(map[string]Credential, len(credentials))
	for provider, credential := range credentials {
		if !connectorCredential(provider) || sealedCredential(credential) {
			out[provider] = credential
			continue
		}
		secret := connectorSecret{Key: credential.Key, Access: credential.Access, Refresh: credential.Refresh, OAuthClientSecret: credential.OAuthClientSecret}
		data, err := json.Marshal(secret)
		if err != nil {
			return nil, err
		}
		if err := ConnectorSecrets.Set(provider, string(data)); err != nil {
			return nil, err
		}
		sealed := cloneCredential(credential)
		for _, field := range []*string{&sealed.Key, &sealed.Access, &sealed.Refresh, &sealed.OAuthClientSecret} {
			if *field != "" {
				*field = inKeychain
			}
		}
		out[provider] = sealed
	}
	for provider := range previous {
		if _, kept := credentials[provider]; !kept {
			_ = ConnectorSecrets.Delete(provider)
		}
	}
	return out, nil
}

func sealedCredential(credential Credential) bool {
	return credential.Access == inKeychain || credential.Key == inKeychain
}

// sealedOnDisk lists connector credentials whose secret is in the backend.
func sealedOnDisk(contents []byte) map[string]bool {
	stored := map[string]Credential{}
	_ = json.Unmarshal(contents, &stored)
	sealed := map[string]bool{}
	for provider, credential := range stored {
		if connectorCredential(provider) && sealedCredential(credential) {
			sealed[provider] = true
		}
	}
	return sealed
}

// openConnectorSecrets fills placeholders from the backend. A secret that
// cannot be read leaves the connection signed out rather than failing every
// credential.
func openConnectorSecrets(credentials map[string]Credential) (map[string]Credential, map[string]bool) {
	sealed := map[string]bool{}
	for provider, credential := range credentials {
		if !connectorCredential(provider) || !sealedCredential(credential) {
			continue
		}
		sealed[provider] = true
		var secret connectorSecret
		value, found, err := "", false, error(nil)
		if ConnectorSecrets != nil {
			value, found, err = ConnectorSecrets.Get(provider)
		}
		if err != nil || !found || json.Unmarshal([]byte(value), &secret) != nil {
			continue // stays sealed: read as signed out, never written over
		}
		credential.Key, credential.Access, credential.Refresh, credential.OAuthClientSecret = secret.Key, secret.Access, secret.Refresh, secret.OAuthClientSecret
		credentials[provider] = credential
	}
	return credentials, sealed
}
