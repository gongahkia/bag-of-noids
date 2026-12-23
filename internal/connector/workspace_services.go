package connector

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
)

// WorkspaceService is the public setup catalog for the declarative REST connectors.
type WorkspaceService struct {
	Kind, Name, Resource, Detail, Setup, ResourceHelp, Docs string
}

type restRead struct {
	id, description, path string
	limit, cursor, query  string
	params                url.Values
}
type restWrite struct {
	id, description, path, method       string
	fields, required, strings, booleans string
	capability                          action.Capability
}
type workspaceService struct {
	WorkspaceService
	reads  []restRead
	writes []restWrite
}

var workspaceResourceID = regexp.MustCompile(`^[A-Za-z0-9:_=-][A-Za-z0-9:_.=-]*$`)
var zoomMeetingID = regexp.MustCompile(`^[A-Za-z0-9+/=]+$`)

var workspaceServices = []workspaceService{
	{
		WorkspaceService: WorkspaceService{"asana", "Asana", "https://app.asana.com/api/1.0", "Find projects and triage tasks.", "Create an Asana personal access token or use your own OAuth grant. Enter the access token privately after adding the connection.", "", "https://developers.asana.com/reference/tasks"},
		reads: []restRead{
			{id: "whoami", description: "Verify the Asana user.", path: "/users/me"},
			{id: "workspaces_list", description: "List accessible workspaces.", path: "/workspaces", limit: "limit", cursor: "offset"},
			{id: "projects_list", description: "List projects in a workspace by GID.", path: "/workspaces/{id}/projects", limit: "limit", cursor: "offset"},
			{id: "tasks_list", description: "List project tasks by project GID.", path: "/projects/{id}/tasks", limit: "limit", cursor: "offset", params: url.Values{"opt_fields": {"name,completed,assignee.name,due_on,permalink_url,modified_at"}}},
			{id: "task_get", description: "Read an exact task by GID.", path: "/tasks/{id}", params: url.Values{"opt_fields": {"name,notes,completed,assignee.name,due_on,permalink_url,modified_at"}}},
		},
		writes: []restWrite{
			{id: "task_update", description: "Review a task update by GID.", path: "/tasks/{id}", method: http.MethodPut, fields: "name notes assignee due_on completed", strings: "name notes assignee due_on", booleans: "completed"},
		},
	},
	{
		WorkspaceService: WorkspaceService{"clickup", "ClickUp", "https://api.clickup.com/api/v2", "Find workspaces and review task updates.", "Use a ClickUp personal API token. Enter it privately after adding the connection.", "", "https://developer.clickup.com/docs/tasks"},
		reads: []restRead{
			{id: "whoami", description: "Verify the ClickUp user.", path: "/user"},
			{id: "workspaces_list", description: "List authorized workspaces.", path: "/team"},
			{id: "spaces_list", description: "List workspace spaces by workspace ID.", path: "/team/{id}/space"},
			{id: "folders_list", description: "List folders in a space.", path: "/space/{id}/folder"},
			{id: "space_lists", description: "List folderless lists by space ID.", path: "/space/{id}/list"},
			{id: "folder_lists", description: "List lists in a folder by folder ID.", path: "/folder/{id}/list"},
			{id: "space_lists", description: "List folderless lists in a space.", path: "/space/{id}/list"},
			{id: "folder_lists", description: "List task lists in a folder.", path: "/folder/{id}/list"},
			{id: "tasks_list", description: "List tasks by list ID; cursor is a zero-based page number.", path: "/list/{id}/task", cursor: "page"},
			{id: "task_get", description: "Read a task by its internal ID.", path: "/task/{id}"},
		},
		writes: []restWrite{
			{id: "task_update", description: "Review a task name, description or status update.", path: "/task/{id}", method: http.MethodPut, fields: "name description status", strings: "name description status"},
		},
	},
	{
		WorkspaceService: WorkspaceService{"trello", "Trello", "https://api.trello.com/1", "Read boards, lists and cards and review card moves.", "Create a Trello API key and authorize a user token. In the private token field enter API_KEY:API_TOKEN. Use read scope for summaries and write scope for reviewed changes.", "", "https://developer.atlassian.com/cloud/trello/guides/rest-api/authorization/"},
		reads: []restRead{
			{id: "whoami", description: "Verify the Trello member.", path: "/members/me"},
			{id: "boards_list", description: "List open boards for the authenticated member.", path: "/members/me/boards", params: url.Values{"filter": {"open"}, "fields": {"name,url,desc"}}},
			{id: "lists_list", description: "List lists on a board.", path: "/boards/{id}/lists", params: url.Values{"filter": {"open"}}},
			{id: "cards_list", description: "List open cards on a board.", path: "/boards/{id}/cards", limit: "limit", cursor: "before", params: url.Values{"filter": {"open"}, "fields": {"name,desc,idList,due,dueComplete,url"}}},
			{id: "card_get", description: "Read a card by ID.", path: "/cards/{id}"},
		},
		writes: []restWrite{
			{id: "card_update", description: "Review card title, description, due date, completion or destination list changes.", path: "/cards/{id}", method: http.MethodPut, fields: "name desc idList due dueComplete", strings: "name desc idList due", booleans: "dueComplete"},
		},
	},
	{
		WorkspaceService: WorkspaceService{"zoom", "Zoom", "https://api.zoom.us/v2", "Find recordings and read available meeting transcripts.", "Use a Zoom OAuth access token with user and recording transcript read scopes. It may expire and need replacing. Use the meeting ID or UUID from the recording list.", "", "https://developers.zoom.us/docs/api/meetings/"},
		reads: []restRead{
			{id: "whoami", description: "Verify the Zoom user.", path: "/users/me"},
			{id: "recordings_list", description: "List the current user's cloud recordings.", path: "/users/me/recordings", limit: "page_size", cursor: "next_page_token"},
			{id: "meeting_transcript", description: "Read and return the available transcript text for a recorded meeting ID or UUID.", path: "/meetings/{id}/transcript"},
		},
	},
	{
		WorkspaceService: WorkspaceService{"calendly", "Calendly", "https://api.calendly.com", "Review booked meetings and prepare from invitee responses.", "Create a Calendly personal access token and enter it privately. Booking and invitee access follows your user or organization permissions.", "", "https://developer.calendly.com/api-docs/calendly-api/scheduled-events/list-scheduled-events"},
		reads: []restRead{
			{id: "whoami", description: "Get identity and the user URI.", path: "/users/me"},
			{id: "events_list", description: "List scheduled events. Use the user UUID from the URI returned by whoami as resource_id. Optional time_min/time_max use RFC3339.", path: "/scheduled_events", limit: "count", cursor: "page_token"},
			{id: "event_get", description: "Read a scheduled event by UUID.", path: "/scheduled_events/{id}"},
			{id: "invitees_list", description: "List invitees and their answers for the event UUID.", path: "/scheduled_events/{id}/invitees", limit: "count", cursor: "page_token"},
		},
	},
	{
		WorkspaceService: WorkspaceService{"zendesk", "Zendesk", "", "Search tickets, read threads and review triage changes.", "Use an OAuth access token for this Zendesk Support account. Enter the token privately. Include write access only for reviewed ticket changes.", "https://YOUR_SUBDOMAIN.zendesk.com/api/v2", "https://developer.zendesk.com/api-reference/ticketing/ticket-management/search/"},
		reads: []restRead{
			{id: "whoami", description: "Verify the Zendesk user.", path: "/users/me.json"},
			{id: "tickets_search", description: "Search tickets by Zendesk query. Cursor is a page number.", path: "/search.json", cursor: "page", query: "query"},
			{id: "ticket_get", description: "Read a ticket by numeric ID.", path: "/tickets/{id}.json"},
			{id: "comments_list", description: "Read the ticket conversation. Use the cursor returned in meta.after_cursor.", path: "/tickets/{id}/comments.json", limit: "page[size]", cursor: "page[after]"},
		},
		writes: []restWrite{
			{id: "ticket_update", description: "Review changes to ticket status, priority and subject.", path: "/tickets/{id}.json", method: http.MethodPut, fields: "status priority subject", strings: "status priority subject"},
		},
	},
	{
		WorkspaceService: WorkspaceService{"hubspot", "HubSpot", "https://api.hubapi.com", "Search deals and contacts and review deal updates.", "Use a HubSpot private app access token. Grant CRM deal and contact read scopes, and deal write scope only if needed.", "", "https://developers.hubspot.com/docs/api-reference/latest/crm/search-the-crm"},
		reads: []restRead{
			{id: "whoami", description: "Check access with a one-record deal read.", path: "/crm/v3/objects/deals", params: url.Values{"limit": {"1"}}},
			{id: "deals_search", description: "Search CRM deals by keyword; cursor is paging.next.after.", path: "/crm/v3/objects/deals/search", limit: "limit", cursor: "after", query: "query"},
			{id: "contacts_search", description: "Search CRM contacts by keyword; cursor is paging.next.after.", path: "/crm/v3/objects/contacts/search", limit: "limit", cursor: "after", query: "query"},
			{id: "deal_get", description: "Read a deal by ID.", path: "/crm/v3/objects/deals/{id}", params: url.Values{"properties": {"dealname,dealstage,pipeline,amount,closedate,description"}}},
			{id: "contact_get", description: "Read a contact by ID.", path: "/crm/v3/objects/contacts/{id}"},
		},
		writes: []restWrite{
			{id: "deal_update", description: "Review changes to deal name, stage, amount, close date or description.", path: "/crm/v3/objects/deals/{id}", method: http.MethodPatch, fields: "dealname dealstage amount closedate description", strings: "dealname dealstage amount closedate description"},
		},
	},
	{
		WorkspaceService: WorkspaceService{"airtable", "Airtable", "https://api.airtable.com/v0", "Read accessible bases and tables and review record changes.", "Create an Airtable personal access token with schema.bases:read and data.records:read for the selected bases. Add data.records:write for reviewed record changes.", "", "https://airtable.com/developers/web/api/introduction"},
		reads: []restRead{
			{id: "whoami", description: "Verify the Airtable token identity.", path: "/meta/whoami"},
			{id: "bases_list", description: "List authorized bases.", path: "/meta/bases", cursor: "offset"},
			{id: "tables_list", description: "Read table schema by base ID.", path: "/meta/bases/{id}/tables"},
			{id: "records_list", description: "List records. resource_id is baseID/tableID. Optional query is an Airtable view name or ID, cursor is offset.", path: "/{base}/{table}", limit: "pageSize", cursor: "offset", query: "view"},
			{id: "record_get", description: "Read an exact record. resource_id is baseID/tableID/recordID.", path: "/{base}/{table}/{id}"},
		},
		writes: []restWrite{
			{id: "record_create", description: "Review a record create with resource_id baseID/tableID and fields object.", path: "/{base}/{table}", method: http.MethodPost, fields: "fields"},
			{id: "record_update", description: "Review record changes with resource_id baseID/tableID/recordID and fields object.", path: "/{base}/{table}/{id}", method: http.MethodPatch, fields: "fields"},
		},
	},
	{
		WorkspaceService: WorkspaceService{"box", "Box", "https://api.box.com/2.0", "Search project documents and inspect file and folder metadata.", "Use a Box OAuth or developer access token from an authorized Box app. Developer tokens are short-lived. Files are limited to the token's enterprise and folder access.", "", "https://developer.box.com/reference/get-search"},
		reads: []restRead{
			{id: "whoami", description: "Verify the Box user.", path: "/users/me"},
			{id: "files_search", description: "Search Box files by keyword, using a numeric offset cursor.", path: "/search", limit: "limit", cursor: "offset", query: "query", params: url.Values{"type": {"file"}, "fields": {"id,name,description,modified_at,path_collection,web_link"}}},
			{id: "file_get", description: "Read Box file metadata by ID.", path: "/files/{id}"},
			{id: "folder_items", description: "List folder contents by ID (root is 0). Cursor is next_marker.", path: "/folders/{id}/items", limit: "limit", cursor: "marker", params: url.Values{"usemarker": {"true"}}},
		},
		writes: []restWrite{
			{id: "file_update", description: "Review a file name or description update.", path: "/files/{id}", method: http.MethodPut, fields: "name description", strings: "name description"},
		},
	},
	{
		WorkspaceService: WorkspaceService{"figma", "Figma", "https://api.figma.com/v1", "Read design metadata, nodes and comments.", "Use a Figma personal access token with current_user:read plus file_metadata:read or file_content:read. For comments add the corresponding read or write scope.", "", "https://developers.figma.com/docs/rest-api/file-endpoints/"},
		reads: []restRead{
			{id: "whoami", description: "Verify the Figma user.", path: "/me"},
			{id: "file_metadata", description: "Read design metadata by file key.", path: "/files/{id}/meta"},
			{id: "file_get", description: "Read top-level design structure by file key.", path: "/files/{id}", params: url.Values{"depth": {"2"}}},
			{id: "file_nodes", description: "Read selected nodes by file key and comma-separated node IDs in query.", path: "/files/{id}/nodes", query: "ids", params: url.Values{"depth": {"2"}}},
			{id: "comments_list", description: "Read comments on the exact Figma file key.", path: "/files/{id}/comments"},
		},
		writes: []restWrite{
			{id: "comment_create", description: "Review publishing a comment to a specified Figma file.", path: "/files/{id}/comments", method: http.MethodPost, fields: "message comment_id", required: "message", strings: "message comment_id", capability: action.Publish},
		},
	},
	{
		WorkspaceService: WorkspaceService{"miro", "Miro", "https://api.miro.com/v2", "Read workshop boards and review creation of follow-up cards.", "Use a Miro app OAuth access token with boards:read, plus boards:write for reviewed changes. Only boards available to the granted user and team are accessible.", "", "https://developers.miro.com/docs/miro-rest-api-introduction"},
		reads: []restRead{
			{id: "whoami", description: "Check board read access with a one-board list.", path: "/boards", params: url.Values{"limit": {"1"}}},
			{id: "boards_list", description: "List accessible Miro boards, optionally matching a name.", path: "/boards", limit: "limit", cursor: "offset", query: "query"},
			{id: "board_get", description: "Read exact board metadata.", path: "/boards/{id}"},
			{id: "items_list", description: "List board items including notes and cards. Cursor is the response cursor.", path: "/boards/{id}/items", limit: "limit", cursor: "cursor"},
		},
		writes: []restWrite{
			{id: "card_create", description: "Review creating a follow-up card on an exact board. Supply title and optional description.", path: "/boards/{id}/cards", method: http.MethodPost, fields: "title description", required: "title", strings: "title description"},
		},
	},
}

func WorkspaceServices() []WorkspaceService {
	services := make([]WorkspaceService, 0, len(workspaceServices))
	for _, service := range workspaceServices {
		services = append(services, service.WorkspaceService)
	}
	return services
}

func workspaceAPI(kind string) *workspaceService {
	for i := range workspaceServices {
		if workspaceServices[i].Kind == kind {
			return &workspaceServices[i]
		}
	}
	return nil
}

func (s workspaceService) operations() []Operation {
	ops := make([]Operation, 0, len(s.reads)+len(s.writes))
	for _, r := range s.reads {
		properties := map[string]any{}
		var required []string
		if strings.Contains(r.path, "{") || r.id == "events_list" && s.Kind == "calendly" {
			properties["resource_id"] = stringField()
			required = append(required, "resource_id")
		}
		if r.query != "" {
			properties["query"] = stringField()
			if r.id == "tickets_search" || r.id == "file_nodes" || r.id == "files_search" {
				required = append(required, "query")
			}
		}
		if r.cursor != "" {
			properties["cursor"] = stringField()
		}
		if r.limit != "" {
			properties["limit"] = map[string]any{"type": "integer", "minimum": 1, "maximum": 100}
		}
		if r.id == "events_list" && s.Kind == "calendly" {
			properties["time_min"], properties["time_max"] = stringField(), stringField()
		}
		ops = append(ops, Operation{ID: r.id, Description: r.description, Capability: action.ConnectedRead,
			InputSchema: nativeJSON(objectSchema(properties, required)), OutputSchema: json.RawMessage(`{"type":"object"}`)})
	}
	for _, w := range s.writes {
		capability := w.capability
		if capability == "" {
			capability = action.ConnectedMutate
		}
		properties := map[string]any{"resource_id": stringField()}
		for _, field := range strings.Fields(w.strings) {
			properties[field] = stringField()
		}
		for _, field := range strings.Fields(w.booleans) {
			properties[field] = map[string]string{"type": "boolean"}
		}
		required := append([]string{"resource_id"}, strings.Fields(w.required)...)
		if s.Kind == "airtable" {
			properties["fields"] = map[string]string{"type": "object"}
			required = append(required, "fields")
		}
		input := objectSchema(map[string]any{"payload": objectSchema(properties, required)}, []string{"payload"})
		ops = append(ops, Operation{ID: w.id, Description: w.description + " Supply resource_id and only the requested changed fields.", Capability: capability,
			InputSchema: nativeJSON(input), OutputSchema: json.RawMessage(`{"type":"object"}`)})
	}
	return ops
}

func stringField() map[string]string { return map[string]string{"type": "string"} }

func objectSchema(properties map[string]any, required []string) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func workspacePath(path, resource string) (string, error) {
	count := strings.Count(path, "{")
	if count == 0 {
		if resource != "" {
			return "", errors.New("this operation does not take resource_id")
		}
		return path, nil
	}
	ids := strings.Split(resource, "/")
	if len(ids) != count {
		return "", errors.New("provide the resource_id components described by this operation")
	}
	for _, id := range ids {
		if len(id) > 512 || !workspaceResourceID.MatchString(id) {
			return "", errors.New("invalid connector resource ID")
		}
		start := strings.IndexByte(path, '{')
		end := start + strings.IndexByte(path[start:], '}')
		path = path[:start] + url.PathEscape(id) + path[end+1:]
	}
	return path, nil
}

func (s workspaceService) read(d Descriptor, op string, in serviceInput) (string, string, []byte, error) {
	for _, spec := range s.reads {
		if spec.id != op {
			continue
		}
		return s.readRoute(d, spec, in)
	}
	return "", "", nil, errors.New("unsupported connector read")
}

func (s workspaceService) readRoute(d Descriptor, spec restRead, in serviceInput) (string, string, []byte, error) {
	if len(in.Payload) != 0 || in.Fields != "" || in.ThreadTS != "" || in.CalendarID != "" || in.EventID != "" || len(in.CalendarIDs) != 0 ||
		(in.TimeMin != "" || in.TimeMax != "") && !(d.Kind == "calendly" && spec.id == "events_list") ||
		in.Query != "" && spec.query == "" || in.Cursor != "" && spec.cursor == "" || in.Limit != 0 && spec.limit == "" {
		return "", "", nil, errors.New("unsupported arguments for this connector read")
	}
	pathID := in.ResourceID
	params := make(url.Values)
	for key, values := range spec.params {
		params[key] = values
	}
	if d.Kind == "calendly" && spec.id == "events_list" {
		if !nativeID(pathID) {
			return "", "", nil, errors.New("provide the Calendly user UUID")
		}
		params.Set("user", "https://api.calendly.com/users/"+url.PathEscape(pathID))
		pathID = ""
		for _, bound := range []struct{ key, value string }{{"min_start_time", in.TimeMin}, {"max_start_time", in.TimeMax}} {
			if bound.value == "" {
				continue
			}
			if _, err := time.Parse(time.RFC3339, bound.value); err != nil {
				return "", "", nil, errors.New("provide RFC3339 time bounds")
			}
			params.Set(bound.key, bound.value)
		}
	}
	if d.Kind == "zoom" && spec.id == "meeting_transcript" {
		if len(pathID) > 128 || !zoomMeetingID.MatchString(pathID) {
			return "", "", nil, errors.New("provide a Zoom meeting ID or UUID")
		}
		encoded := url.PathEscape(pathID)
		if strings.Contains(pathID, "/") {
			encoded = url.PathEscape(encoded)
		}
		return d.Resource + strings.Replace(spec.path, "{id}", encoded, 1), http.MethodGet, nil, nil
	}
	path, err := workspacePath(spec.path, pathID)
	if err != nil {
		return "", "", nil, err
	}
	if spec.limit != "" {
		limit := nativeLimit(in)
		if d.Kind == "miro" {
			limit = max(1, min(50, limit))
		}
		params.Set(spec.limit, strconv.Itoa(limit))
	}
	if in.Cursor != "" {
		if spec.cursor == "page" || spec.cursor == "offset" && d.Kind == "miro" {
			if n, err := strconv.Atoi(in.Cursor); err != nil || n < 0 || n > 100000 {
				return "", "", nil, errors.New("provide a nonnegative numeric paging cursor")
			}
		}
		params.Set(spec.cursor, in.Cursor)
	}
	if in.Query != "" {
		query := in.Query
		if d.Kind == "zendesk" {
			query = "type:ticket " + query
		}
		params.Set(spec.query, query)
	} else if spec.query == "ids" || spec.id == "tickets_search" || spec.id == "files_search" {
		return "", "", nil, errors.New("this operation requires a query")
	}
	if d.Kind == "hubspot" && strings.HasSuffix(spec.id, "_search") {
		body := map[string]any{"limit": nativeLimit(in)}
		if in.Query != "" {
			body["query"] = in.Query
		}
		if in.Cursor != "" {
			body["after"] = in.Cursor
		}
		return d.Resource + path, http.MethodPost, nativeJSON(body), nil
	}
	endpoint := d.Resource + path
	if encoded := params.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	return endpoint, http.MethodGet, nil, nil
}

func (s workspaceService) write(d Descriptor, op string, raw []byte) (string, []byte, error) {
	for _, spec := range s.writes {
		if spec.id != op {
			continue
		}
		resource, payload, err := nativeResourcePayload(raw, spec.fields)
		if err != nil {
			return "", nil, err
		}
		path, err := workspacePath(spec.path, resource)
		if err != nil {
			return "", nil, err
		}
		if len(payload) == 0 {
			return "", nil, errors.New("provide at least one changed field")
		}
		if err := nativeRequire(payload, strings.Fields(spec.required)...); err != nil {
			return "", nil, err
		}
		for _, field := range strings.Fields(spec.strings) {
			if _, err := nativeString(payload, field, false); err != nil {
				return "", nil, err
			}
		}
		for _, field := range strings.Fields(spec.booleans) {
			if raw, ok := payload[field]; ok && string(raw) != "true" && string(raw) != "false" {
				return "", nil, fmt.Errorf("%s must be a boolean", field)
			}
		}
		if d.Kind == "airtable" {
			var fields map[string]json.RawMessage
			if json.Unmarshal(payload["fields"], &fields) != nil || len(fields) == 0 || len(fields) > 100 {
				return "", nil, errors.New("provide a fields object with 1–100 field values")
			}
		}
		var body any = payload
		if envelope := map[string]string{"asana": "data", "zendesk": "ticket", "hubspot": "properties", "miro": "data"}[d.Kind]; envelope != "" {
			body = map[string]any{envelope: payload}
		}
		return d.Resource + path, nativeJSON(body), nil
	}
	return "", nil, errors.New("unsupported connector change")
}
