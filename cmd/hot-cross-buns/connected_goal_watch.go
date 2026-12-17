package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/connector"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
)

// connectedGoalWatchHash polls only the user-selected read operations. The
// digest is retained in a job attempt, so a restart can skip an unchanged
// remote result without retaining private message bodies in scheduler state.
// The Work run reads live evidence again after the gate; the next poll catches
// any change between these reads.
func connectedGoalWatchHash(ctx context.Context, definition jobs.Definition, stateDir string, now time.Time) (string, error) {
	hash, _, err := connectedGoalWatchSnapshot(ctx, definition, stateDir, now)
	return hash, err
}

func connectedGoalWatchSnapshot(ctx context.Context, definition jobs.Definition, stateDir string, now time.Time) (string, []jobs.WatchItem, error) {
	hash, items, _, err := connectedGoalWatchSnapshotWithPrevious(ctx, definition, stateDir, now, nil)
	return hash, items, err
}

func connectedGoalWatchSnapshotWithPrevious(ctx context.Context, definition jobs.Definition, stateDir string, now time.Time, previous *jobs.Attempt) (string, []jobs.WatchItem, []jobs.WatchCursor, error) {
	// Diagnose retired sources before credential refresh or any network access.
	for _, source := range definition.WatchSources {
		if source.Operation == "calendar_events" && source.CalendarID == "" {
			return "", nil, nil, errors.New("Calendar change-only watches are unavailable; remove the legacy source and use Calendar tools in a regular selected-account task")
		}
		if source.Operation == "gmail_list" {
			return "", nil, nil, errors.New("Gmail change-only watches used the retired Google connection. " + connector.GoogleRouteRemovedNotice + " Use a new-mail trigger instead")
		}
	}
	local, err := localJobInputHashAt(definition, stateDir, now)
	if err != nil {
		return "", nil, nil, err
	}
	settings, err := loadSettings()
	if err != nil {
		return "", nil, nil, err
	}
	registry, err := connector.NewRegistry(settings.Connectors)
	if err != nil {
		return "", nil, nil, err
	}
	credentials, err := hotCrossBunsCredentials()
	if err != nil {
		return "", nil, nil, err
	}
	if err := verifyGoalOAuthPins(ctx, definition, registry, credentials); err != nil {
		return "", nil, nil, err
	}
	runtime := connector.Runtime{Subscription: subscriptionBridge, Registry: registry, Credentials: credentials, OAuthRefreshPins: definition.OAuthRefreshPins, OAuthAccountPins: definition.OAuthAccountPins}
	permissions := connector.PermissionSet(settings.ConnectorPermissions)
	digest := sha256.New()
	_, _ = digest.Write([]byte(local))
	items := []jobs.WatchItem{{Source: "local", ID: "source-and-goal", SHA256: local}}
	var cursors []jobs.WatchCursor
	for _, source := range definition.WatchSources {
		if err := writeWatchHash(digest, source); err != nil {
			return "", nil, nil, err
		}
		if err := checkWatchRead(registry, permissions, source.ConnectorID, source.Operation); err != nil {
			return "", nil, nil, err
		}
		descriptor, _ := registry.Get(source.ConnectorID)
		if err := writeWatchHash(digest, descriptor.Resource); err != nil {
			return "", nil, nil, err
		}
		key := source.ConnectorID + "/" + source.Operation
		switch source.Operation {
		case "fetch":
			result, err := runtime.Invoke(ctx, action.Inspect, source.ConnectorID, "fetch", json.RawMessage(`{}`))
			if err != nil {
				return "", nil, nil, fmt.Errorf("poll connector %s: %w", source.ConnectorID, err)
			}
			var value any
			if err := json.Unmarshal(result.Data, &value); err != nil {
				return "", nil, nil, fmt.Errorf("decode connector %s result: %w", source.ConnectorID, err)
			}
			if err := writeWatchHash(digest, value); err != nil {
				return "", nil, nil, err
			}
			fingerprint, err := watchItemHash(value)
			if err != nil {
				return "", nil, nil, err
			}
			items = append(items, jobs.WatchItem{Source: key, ID: "resource", SHA256: fingerprint})
		case "calendar_events":
			found, err := hashCalendarWatch(ctx, runtime, source, now, definition.Timezone)
			if err != nil {
				return "", nil, nil, err
			}
			if err := writeWatchHash(digest, found); err != nil {
				return "", nil, nil, err
			}
			items = append(items, found...)
		default:
			return "", nil, nil, errors.New("unsupported goal watch operation")
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Source == items[j].Source {
			return items[i].ID < items[j].ID
		}
		return items[i].Source < items[j].Source
	})
	return hex.EncodeToString(digest.Sum(nil)), items, cursors, nil
}

func checkWatchRead(registry connector.Registry, permissions connector.PermissionSet, connectorID, operationID string) error {
	_, operation, err := registry.Operation(connectorID, operationID)
	if err != nil {
		return err
	}
	if operation.Capability != action.ConnectedRead || permissions.Resolve(connectorID, operationID, operation.Capability) != connector.PermissionAllow {
		return fmt.Errorf("connector %q operation %q cannot be read unattended", connectorID, operationID)
	}
	return nil
}

func watchItemHash(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}

func validWatchItemID(value string) bool {
	return value != "" && len(value) <= 256 && utf8.ValidString(value) && !strings.ContainsFunc(value, unicode.IsControl)
}

func writeWatchHash(digest hash.Hash, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = digest.Write(append(data, '\n'))
	return err
}
