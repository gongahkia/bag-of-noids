package workactivity

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TodoTool names the tool whose arguments are the to-do list. The list is
// written for the person to read, so unlike other tools its arguments are
// shown; they are bounded plain text.
const TodoTool = "update_todo"

const (
	maxTodoItems = 12
	maxTodoText  = 120
)

// Todo is the assistant's own list for the current task, in its own words. Its
// states are what the assistant reported, not a check of the work.
type Todo struct {
	Note  string     `json:"note,omitempty"`
	Items []TodoItem `json:"items"`
}

type TodoItem struct {
	Text  string `json:"text"`
	State string `json:"state"`
}

// ParseTodo reads and checks one whole list.
func ParseTodo(raw json.RawMessage) (Todo, error) {
	var todo Todo
	if len(raw) > 16*1024 || json.Unmarshal(raw, &todo) != nil {
		return Todo{}, errors.New("the to-do list must be an object with items")
	}
	if len(todo.Items) == 0 || len(todo.Items) > maxTodoItems {
		return Todo{}, errors.New("a to-do list has 1 to 12 items")
	}
	var err error
	if todo.Note, err = todoText(todo.Note, true); err != nil {
		return Todo{}, err
	}
	running := 0
	for i := range todo.Items {
		if todo.Items[i].Text, err = todoText(todo.Items[i].Text, false); err != nil {
			return Todo{}, err
		}
		switch todo.Items[i].State {
		case "pending", "completed":
		case "running":
			running++
		default:
			return Todo{}, errors.New("each item's state is pending, running or completed")
		}
	}
	if running > 1 {
		return Todo{}, errors.New("only one item can be running at a time")
	}
	return todo, nil
}

func todoText(value string, optional bool) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" && !optional {
		return "", errors.New("each item needs text")
	}
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxTodoText || strings.ContainsFunc(value, unicode.IsControl) {
		return "", errors.New("to-do text is one plain line of at most 120 characters")
	}
	return value, nil
}
