package main

import (
	"context"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/connector"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

func TestConnectionCatalogRoutesEveryWorkspaceServiceFromChat(t *testing.T) {
	actions := serviceConnectionActions()
	for _, service := range connector.WorkspaceServices() {
		t.Run(service.Kind, func(t *testing.T) {
			preset, ok := requestedConnectionSetup("Help me connect my "+service.Name+" account and use it in this chat.", workapp.RunOptions{})
			if !ok || preset.kind != service.Kind {
				t.Fatal("service did not route from chat")
			}
			for _, action := range actions {
				if action.Action != preset.action {
					continue
				}
				args := []string{service.Kind, service.Name}
				if service.Resource == "" {
					args = append(args, "https://example.zendesk.com/api/v2")
				}
				descriptor, err := serviceConnectionDescriptor(action.Action, args)
				if err != nil || descriptor.Kind != service.Kind || !action.Review {
					t.Fatalf("native setup did not use the shared review: %v", err)
				}
				return
			}
			t.Fatal("service is missing from Connections")
		})
	}
}

func TestConnectionCatalogOffersServicesWithoutAnAdvancedCategory(t *testing.T) {
	root, _, _ := nativeConnectionFixture(t, "https://example.com")
	c := &connectionControls{stateDir: root}
	screen, err := c.screen("")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"Microsoft 365": connector.KindMicrosoft365, "Linear": connector.KindLinear, "Todoist": connector.KindTodoist, "Dropbox": connector.KindDropbox, "Custom MCP server": connector.KindRemoteMCP, "GitHub": connector.KindGitHub, "GitLab": connector.KindGitLab, "Slack": connector.KindSlack, "Notion": connector.KindNotion, "Atlassian": connector.KindAtlassian, "JSON API": connector.KindHTTPJSON}
	for _, a := range screen.Actions {
		if strings.Contains(strings.ToLower(a.Label), "advanced") || a.Action == "add-token" {
			t.Fatal("service discovery still requires a generic advanced flow")
		}
		if kind, found := want[a.Label]; found {
			if a.Icon != kind {
				t.Fatalf("%s has no service logo identity", a.Label)
			}
			delete(want, a.Label)
		}
	}
	if len(want) != 0 {
		t.Fatal("services missing from Connections", want)
	}
}

func TestServiceConnectionSetupPinsTheCorrectAPIWithoutSavingCredentials(t *testing.T) {
	root, _, credentials := nativeConnectionFixture(t, "https://example.com")
	c := &connectionControls{stateDir: root}
	for _, test := range []struct {
		action, id, name, kind, resource string
		args                             []string
	}{
		{"add-linear", "linear", "Linear", connector.KindLinear, "https://api.linear.app/graphql", []string{"linear", "Linear"}},
		{"add-todoist", "todoist", "Todoist", connector.KindTodoist, "https://api.todoist.com/api/v1", []string{"todoist", "Todoist"}},
		{"add-dropbox", "dropbox", "Dropbox", connector.KindDropbox, "https://api.dropboxapi.com/2", []string{"dropbox", "Dropbox"}},
		{"add-microsoft365", "microsoft365", "Microsoft 365", connector.KindMicrosoft365, connector.MicrosoftResource, []string{"microsoft365", "Microsoft 365", "public-client", connector.MicrosoftReadScopes}},
		{"add-mcp", "custom-mcp", "Custom MCP", connector.KindRemoteMCP, "https://mcp.example.com/mcp", []string{"custom-mcp", "Custom MCP", "https://mcp.example.com/mcp", "", "lookup", "", "none", "", "", "", "", ""}},
		{"add-github", "github", "Repository", connector.KindGitHub, "https://api.github.com/repos/owner/repo", []string{"github", "Repository", "https://api.github.com/repos/owner/repo"}},
		{"add-gitlab", "gitlab", "Project", connector.KindGitLab, "https://gitlab.com/api/v4/projects/123", []string{"gitlab", "Project", "https://gitlab.com/api/v4/projects/123"}},
		{"add-slack", "slack", "Team Slack", connector.KindSlack, "https://slack.com/api", []string{"slack", "Team Slack"}},
		{"add-notion", "notion", "Team Notion", connector.KindNotion, "https://api.notion.com/v1", []string{"notion", "Team Notion"}},
		{"add-atlassian", "atlassian", "Team Atlassian", connector.KindAtlassian, "https://api.atlassian.com/ex/jira/cloud-id", []string{"atlassian", "Team Atlassian", "https://api.atlassian.com/ex/jira/cloud-id"}},
		{"add-json", "metrics", "Metrics", connector.KindHTTPJSON, "https://example.com/metrics", []string{"metrics", "Metrics", "https://example.com/metrics"}},
	} {
		t.Run(test.id, func(t *testing.T) {
			if _, err := c.call(context.Background(), test.action, append(append([]string{}, test.args...), "unexpected-resource")); err == nil {
				t.Fatal("extra setup fields changed the preset API identity")
			}
			if _, err := c.call(context.Background(), test.action, test.args); err != nil {
				t.Fatal(err)
			}
			d, _, err := configuredConnector(test.id)
			if err != nil || d.Kind != test.kind || d.Resource != test.resource || d.Name != test.name {
				t.Fatalf("incorrect native service setup: %+v, %v", d, err)
			}
			if _, found, err := credentials.Read(d.CredentialRef()); err != nil || found {
				t.Fatal("saving a service claimed authorization before token setup", err)
			}
		})
	}
}
