package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/connector"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

func reviewRequestAccess(r worksession.Request, selected []string) (workapp.RequestAccessReview, error) {
	review := workapp.RequestAccessReview{Ready: true, Requirements: []workapp.RequestAccessRequirement{}}
	if r.Recovery == nil || len(r.Recovery.Needs) == 0 {
		return review, errors.New("this task has no retained access requirement")
	}
	if len(selected) != 0 && len(selected) != len(r.Recovery.Needs) {
		return review, errors.New("choose one account for each retained requirement")
	}
	var options workapp.RunOptions
	if json.Unmarshal(r.Options, &options) != nil {
		return review, errors.New("original task settings are unavailable")
	}
	settings, err := loadSettings()
	if err != nil {
		return review, err
	}
	credentials, err := noidsCredentials()
	if err != nil {
		return review, err
	}
	ids := append([]string{}, options.ConnectorIDs...)
	replaced := map[string]bool{}
	chosen := []string{}
	for index, need := range r.Recovery.Needs {
		id := need.ConnectorID
		if previous, ok := r.Plan.LatestAccessChange().SelectionFor(need); ok {
			id = previous
		}
		priorID := id
		if len(selected) > 0 {
			id = selected[index]
		}
		row := workapp.RequestAccessRequirement{Need: need, Selected: id, Choices: []workapp.RequestAccessChoice{}}
		available := false
		for _, d := range settings.Connectors {
			if need.Kind != "unconfigured" && d.Kind != need.Kind {
				continue
			}
			// Inventory all supported operations so an OAuth scope missing from the
			// configured grant can direct the user to canonical account setup.
			inventory := d
			inventory.Authentication = connector.AuthNone
			supported := false
			var capability action.Capability
			for _, op := range inventory.Operations() {
				if op.ID == need.Operation || need.Kind == "unconfigured" && need.Operation == "configure" {
					supported = true
					capability = op.Capability
				}
			}
			if !supported {
				continue
			}
			permission := connector.PermissionSet(settings.ConnectorPermissions).Resolve(d.ID, need.Operation, capability)
			choice := workapp.RequestAccessChoice{ID: d.ID, Label: d.Name, Kind: d.Kind, Destination: d.Resource, Operation: need.Operation, Permission: string(permission)}
			configured := false
			generic := need.Kind == "unconfigured" && need.Operation == "configure"
			usable := false
			for _, op := range d.Operations() {
				if op.ID == need.Operation || generic {
					configured = true
					actual := connector.PermissionSet(settings.ConnectorPermissions).Resolve(d.ID, op.ID, op.Capability)
					usable = usable || actual != connector.PermissionDeny && (options.Mode != "inspect" || !action.RequiresFreshApproval(op.Capability))
				}
			}
			if generic {
				// A removed descriptor no longer tells us which operation the task
				// needed. Readiness requires at least one actually usable operation;
				// the fresh plan and normal per-operation policies remain authoritative.
				choice.Permission = "per-operation"
			}
			credential, err := connectionCredential(credentials, d)
			if err != nil {
				return review, err
			}
			switch {
			case !configured:
				choice.Issue = "Allow this in Connections, then check again."
			case d.Authentication != connector.AuthNone && credential == nil:
				choice.Issue = "Sign in to this account in Connections."
			case credential != nil && credential.Expired(time.Now()) && credential.Refresh == "":
				choice.Issue = "This sign-in ran out. Connect it again in Connections."
			case generic && !usable:
				choice.Issue = "This account isn't allowed to do anything for this task. Check Connections and Permissions."
			case generic:
				// No synthetic configure permission grants execution authority.
			case permission == connector.PermissionDeny:
				choice.Issue = "You've set this to never be allowed. Change it in Permissions first."
			case options.Mode == "inspect" && action.RequiresFreshApproval(capability):
				choice.Issue = "This task can only read. Ask for the change in a new message."
			}
			row.Choices = append(row.Choices, choice)
			if d.ID == id {
				available = choice.Issue == ""
			}
		}
		if !available {
			review.Ready = false
		}
		if available && priorID != "" && priorID != id {
			replaced[priorID] = true
		}
		if available && !slices.Contains(chosen, id) {
			chosen = append(chosen, id)
		}
		review.Requirements = append(review.Requirements, row)
	}
	// Assemble the union after every requirement is known. A replacement must
	// not remove an account that another requirement explicitly keeps.
	ids = slices.DeleteFunc(ids, func(id string) bool { return replaced[id] && !slices.Contains(chosen, id) })
	for _, id := range chosen {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) > 16 {
		return review, errors.New("the original task and selected accounts exceed the connection limit")
	}
	options.ConnectorIDs = ids
	if !review.Ready {
		options.ConnectorIDs = slices.DeleteFunc(append([]string{}, ids...), func(id string) bool {
			for _, d := range settings.Connectors {
				if d.ID == id {
					return false
				}
			}
			return true
		})
	}
	captured, err := captureConversationInput(workapp.ConversationInput{Version: 1, RunOptions: options})
	if err != nil {
		return review, err
	}
	if r.Recovery.ProcessingDigest == "" || captured.ProcessingDigest != r.Recovery.ProcessingDigest {
		return review, errors.New("the original processing or execution settings changed; inspect this task before reviewing account access")
	}
	review.Connections = ids
	review.Summary = "This only affects this task. It still asks you before it sends or changes anything. The accounts are tried for the first time when it runs."
	// Report the actual permitted operation surface, not just the requested one.
	for _, d := range settings.Connectors {
		if !slices.Contains(ids, d.ID) {
			continue
		}
		operations := []string{}
		for _, op := range d.Operations() {
			operations = append(operations, op.ID+":"+string(connector.PermissionSet(settings.ConnectorPermissions).Resolve(d.ID, op.ID, op.Capability)))
		}
		review.Summary += "\n" + d.Name + " (" + d.ID + "): " + strings.Join(operations, ", ")
	}
	identity, _ := json.Marshal([]any{r, review, captured.ScopeDigest, captured.OAuthRefreshPins, captured.CredentialPins})
	review.Token = fmt.Sprintf("%x", sha256.Sum256(identity))
	review.Change = &worksession.PlanAccessChange{ConnectorIDs: ids, BeforeScope: r.Recovery.ScopeDigest, AfterScope: captured.ScopeDigest, ProcessingDigest: captured.ProcessingDigest, ReviewID: review.Token, OAuthPins: captured.OAuthRefreshPins, CredentialPins: captured.CredentialPins}
	for _, row := range review.Requirements {
		if row.Selected != "" {
			review.Change.Requirements = append(review.Change.Requirements, worksession.TaskAccessSelection{Need: row.Need, ConnectorID: row.Selected})
		}
	}
	return review, nil
}
