package extension

import (
	"fmt"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/keychain"
)

// Secrets holds the keys extensions declare (Permissions.Secrets). The app
// sets the Keychain at start; tests set a folder. Unset, a tool that needs a
// key fails with how to add it.
var Secrets keychain.Backend

// SecretName is the Keychain entry for one extension's key.
func SecretName(extensionID, name string) string { return "extension." + extensionID + "." + name }

// SecretSaved reports whether a declared key has a value.
func SecretSaved(extensionID, name string) bool {
	if Secrets == nil {
		return false
	}
	_, ok, err := Secrets.Get(SecretName(extensionID, name))
	return ok && err == nil
}

// secretEnvironment returns NAME=value entries for a call and the values to
// remove from what the tool prints.
func secretEnvironment(extensionID string, names []string) ([]string, []string, error) {
	var env, values []string
	for _, name := range names {
		var value string
		var ok bool
		var err error
		if Secrets != nil {
			value, ok, err = Secrets.Get(SecretName(extensionID, name))
		}
		if err != nil {
			return nil, nil, fmt.Errorf("extension %q could not read its key %s from the Keychain", extensionID, name)
		}
		if !ok || value == "" {
			return nil, nil, fmt.Errorf("extension %q needs its key %s: paste it in Settings → Extensions → %s, then try again", extensionID, name, extensionID)
		}
		env = append(env, name+"="+value)
		values = append(values, value)
	}
	return env, values, nil
}

// redactSecrets removes each key from text a tool printed, so a tool that
// echoes its key cannot pass it to the model or the chat history.
func redactSecrets(text string, values []string) string {
	for _, value := range values {
		if len(value) >= 4 {
			text = strings.ReplaceAll(text, value, "[key removed]")
		}
	}
	return text
}
