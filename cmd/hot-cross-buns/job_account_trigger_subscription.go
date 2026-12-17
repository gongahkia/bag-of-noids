package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

// Subscription tools answer in their own shapes, which may change without
// notice. These readers accept the common shapes and fail closed: a result
// they cannot read is an error, never "nothing new".

// subscriptionDocument unwraps a subscription read: the structured result
// when the tool gave one, otherwise the first text part that is a JSON
// object.
func subscriptionDocument(raw json.RawMessage) (map[string]any, error) {
	var envelope struct {
		Content    []struct{ Type, Text string } `json:"content"`
		Structured json.RawMessage               `json:"structured"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return nil, errors.New("the subscription returned an unreadable result")
	}
	candidates := []json.RawMessage{envelope.Structured}
	for _, part := range envelope.Content {
		if part.Type == "text" {
			candidates = append(candidates, json.RawMessage(part.Text))
		}
	}
	for _, candidate := range candidates {
		candidate = bytes.TrimSpace(candidate)
		if len(candidate) == 0 || candidate[0] != '{' {
			continue
		}
		decoder := json.NewDecoder(bytes.NewReader(candidate))
		decoder.UseNumber()
		var document map[string]any
		if decoder.Decode(&document) == nil {
			return document, nil
		}
	}
	return nil, errors.New("the subscription returned no readable data")
}

// findField returns the first value under one of keys, searching the
// document and the objects nested in it, nearest first, to a small depth.
func findField(document map[string]any, keys ...string) (any, bool) {
	level := []map[string]any{document}
	for depth := 0; depth < 4 && len(level) > 0; depth++ {
		for _, key := range keys {
			for _, object := range level {
				if value, ok := object[key]; ok && value != nil {
					return value, true
				}
			}
		}
		var next []map[string]any
		for _, object := range level {
			for _, value := range object {
				if nested, ok := value.(map[string]any); ok {
					next = append(next, nested)
				}
			}
		}
		level = next
	}
	return nil, false
}

func findList(document map[string]any, keys ...string) ([]any, bool) {
	value, ok := findField(document, keys...)
	list, isList := value.([]any)
	return list, ok && isList
}

func stringField(object map[string]any, keys ...string) string {
	for _, key := range keys {
		switch value := object[key].(type) {
		case string:
			return strings.TrimSpace(value)
		case json.Number:
			return value.String()
		}
	}
	return ""
}

// subscriptionPage reads one page of a mail search or calendar search.
func subscriptionPage(raw json.RawMessage, kind string) ([]accountItem, string, error) {
	document, err := subscriptionDocument(raw)
	if err != nil {
		return nil, "", err
	}
	cursor := ""
	if value, ok := findField(document, "next_page_token", "nextPageToken"); ok {
		cursor, _ = value.(string)
	}
	var items []accountItem
	switch kind {
	case "new_mail":
		list, ok := findList(document, "message_ids", "ids", "messages", "emails", "results")
		if !ok {
			return nil, "", errors.New("Gmail returned an unrecognized search result")
		}
		for _, entry := range list {
			switch entry := entry.(type) {
			case string:
				items = append(items, accountItem{ID: entry})
			case map[string]any:
				items = append(items, accountItem{ID: stringField(entry, "id", "message_id", "messageId"), Summary: stringField(entry, "subject")})
			}
		}
	case "before_meeting":
		list, ok := findList(document, "events", "items", "results")
		if !ok {
			return nil, "", errors.New("Google Calendar returned an unrecognized event list")
		}
		for _, entry := range list {
			event, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			item := accountItem{ID: stringField(event, "id", "event_id", "eventId"), Status: stringField(event, "status"), Summary: stringField(event, "summary", "title")}
			item.Start.DateTime = eventStart(event)
			items = append(items, item)
		}
	default:
		return nil, "", errors.New("this account trigger has no subscription reader")
	}
	return items, cursor, nil
}

// eventStart is an event's timed start as RFC 3339, or "" for an all-day
// or unreadable start, which a meeting check then skips.
func eventStart(event map[string]any) string {
	for _, key := range []string{"start", "start_time", "startTime"} {
		switch value := event[key].(type) {
		case string:
			return value
		case map[string]any:
			if text := stringField(value, "dateTime", "date_time", "datetime"); text != "" {
				return text
			}
		}
	}
	return ""
}

// subscriptionThreadMessages reads the messages of one Gmail thread.
func subscriptionThreadMessages(raw json.RawMessage) ([]threadMessage, error) {
	document, err := subscriptionDocument(raw)
	if err != nil {
		return nil, err
	}
	list, ok := findList(document, "messages", "emails")
	if !ok || len(list) == 0 {
		return nil, errors.New("the reviewed thread returned no readable messages")
	}
	out := make([]threadMessage, 0, len(list))
	for _, entry := range list {
		message, ok := entry.(map[string]any)
		if !ok {
			return nil, errors.New("the reviewed thread returned an unreadable message")
		}
		if hasLabel(message, "DRAFT") {
			out = append(out, threadMessage{draft: true})
			continue
		}
		at, ok := messageTime(message)
		if !ok {
			return nil, errors.New("the thread omitted a reliable message timestamp")
		}
		out = append(out, threadMessage{at: at, from: messageSender(message)})
	}
	return out, nil
}

func hasLabel(message map[string]any, label string) bool {
	for _, key := range []string{"label_ids", "labelIds", "labels"} {
		if list, ok := message[key].([]any); ok {
			for _, value := range list {
				if text, ok := value.(string); ok && strings.EqualFold(text, label) {
					return true
				}
			}
		}
	}
	return false
}

// messageTime prefers Gmail's internal date in milliseconds, then a Date
// header or date field.
func messageTime(message map[string]any) (time.Time, bool) {
	if text := stringField(message, "internalDate", "internal_date"); text != "" {
		if millis, err := strconv.ParseInt(text, 10, 64); err == nil && millis > 0 {
			return time.UnixMilli(millis), true
		}
		if at, err := time.Parse(time.RFC3339, text); err == nil {
			return at, true
		}
	}
	text := stringField(message, "date", "sent_at", "received_at")
	if text == "" {
		text = header(message, "Date")
	}
	if text == "" {
		return time.Time{}, false
	}
	if at, err := time.Parse(time.RFC3339, text); err == nil {
		return at, true
	}
	if at, err := mail.ParseDate(text); err == nil {
		return at, true
	}
	return time.Time{}, false
}

// messageSender is the From address as written, or "" when absent.
func messageSender(message map[string]any) string {
	for _, key := range []string{"from", "sender"} {
		switch value := message[key].(type) {
		case string:
			return strings.TrimSpace(value)
		case map[string]any:
			if address := stringField(value, "email", "address"); address != "" {
				return address
			}
		}
	}
	return header(message, "From")
}

// header finds a header in a headers list ([{name, value}]) or map, at the
// top of the message or under its payload.
func header(message map[string]any, name string) string {
	for _, holder := range []map[string]any{message, asObject(message["payload"])} {
		switch headers := holder["headers"].(type) {
		case []any:
			for _, entry := range headers {
				object := asObject(entry)
				if strings.EqualFold(stringField(object, "name"), name) {
					return stringField(object, "value")
				}
			}
		case map[string]any:
			for key, value := range headers {
				if text, ok := value.(string); ok && strings.EqualFold(key, name) {
					return strings.TrimSpace(text)
				}
			}
		}
	}
	return ""
}

func asObject(value any) map[string]any {
	object, _ := value.(map[string]any)
	return object
}
