// Package modelcatalog defines the application boundary for Hot Cross Buns's
// model catalog. Its contracts contain display-safe metadata; credential
// ownership remains in the command layer.
package modelcatalog

import "github.com/gongahkia/hot-cross-buns/internal/config"

// ManagementBackend is the secret-safe command-layer boundary for cloud
// credentials and custom OpenAI-compatible providers.
type ManagementBackend interface {
	CredentialStatuses() ([]StoredCredentialStatus, error)
	RemoveCredential(provider string) (CredentialRemovalResult, error)
	SaveCustomProvider(CustomProviderSetup) ([]config.CustomProvider, error)
	RemoveCustomProvider(id string) ([]config.CustomProvider, error)
	DiscoverCustomProvider(id string) (CustomProviderDiscovery, error)
	ApplyCustomProviderDiscovery(id string, models []string) ([]config.CustomProvider, error)
}

// StoredCredentialStatus contains no credential material.
type StoredCredentialStatus struct {
	Provider string
	StoreKey string
	Present  bool
	Kind     string
	Expired  bool
}

// CredentialRemovalResult reports deletion and remaining ambient sources.
type CredentialRemovalResult struct {
	Provider         string
	StoreKey         string
	Removed          bool
	Kind             string
	RemainingSources []string
}

// CustomProviderSetup is non-secret custom-provider metadata. APIKeyEnv is an
// environment variable name, never a key value.
type CustomProviderSetup struct {
	ID           string
	BaseURL      string
	APIKeyEnv    string
	Models       []string
	DefaultModel string
}

// CustomProviderDiscovery is an untrusted /models preview.
type CustomProviderDiscovery struct {
	ID           string
	Models       []string
	DefaultModel string
}

// CloudModelSetup crosses the UI/command boundary only while a save is in
// progress. APIKey must never be rendered, drafted, or included in completion.
type CloudModelSetup struct {
	Provider string
	Model    string
	BaseURL  string
	Options  map[string]string
	APIKey   string
}
