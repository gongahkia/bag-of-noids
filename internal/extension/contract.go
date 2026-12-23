package extension

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// DecodeValue reads the same object the tool will see. Ordinary unmarshalling silently
// accepts duplicate keys, which can change the meaning of a reviewed call.
func DecodeValue(data []byte) (any, error) {
	if len(data) > maxToolOutputBytes || !utf8.Valid(data) {
		return nil, errors.New("expected at most 64 KiB of UTF-8 JSON")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	value, err := readValue(d, 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("expected exactly one JSON value")
	}
	return value, nil
}

func readValue(d *json.Decoder, depth int) (any, error) {
	if depth > 48 {
		return nil, errors.New("extension JSON nesting exceeds 48 levels")
	}
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		object := make(map[string]any)
		for d.More() {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok {
				return nil, errors.New("invalid object key")
			}
			if _, exists := object[name]; exists {
				return nil, errors.New("duplicate JSON object key")
			}
			object[name], err = readValue(d, depth+1)
			if err != nil {
				return nil, err
			}
		}
		_, err := d.Token()
		return object, err
	case json.Delim('['):
		array := []any{}
		for d.More() {
			child, err := readValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			array = append(array, child)
		}
		_, err := d.Token()
		return array, err
	}
	// Bound expansion before the schema validator converts to exact rationals.
	if number, ok := token.(json.Number); ok {
		if i := strings.IndexAny(number.String(), "Ee"); i >= 0 {
			exponent, err := strconv.Atoi(number.String()[i+1:])
			if err != nil || exponent < -1024 || exponent > 1024 {
				return nil, errors.New("number exponent out of range")
			}
		}
	}
	return token, nil
}

type toolContract struct {
	input, output *jsonschema.Schema
	outputHint    string
}

func compileSchema(data json.RawMessage, object bool) (*jsonschema.Schema, error) {
	doc, err := DecodeValue(data)
	if err != nil {
		return nil, err
	}
	def, ok := doc.(map[string]any)
	if !ok || object && def["type"] != nil && def["type"] != "object" {
		return nil, errors.New("expected a JSON schema object describing the tool's value")
	}
	const resource = "https://noids.invalid/schema"
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	// No file, HTTP or other external resolver. Compiling a manifest does
	// not have the user's permission to read another resource.
	c.UseLoader(jsonschema.SchemeURLLoader{})
	if err := c.AddResource(resource, doc); err != nil {
		return nil, err
	}
	return c.Compile(resource)
}

func (t *ToolManifest) compile() error {
	if t.CardOnly() {
		if len(t.Parameters) > 0 && string(t.Parameters) != cardParameters || len(t.OutputSchema) > 0 {
			return fmt.Errorf("extension tool %q shows a card without a program, so it takes no parameters or output_schema of its own", t.Name)
		}
		t.Parameters = json.RawMessage(cardParameters)
	}
	if t.Screen {
		if len(t.Parameters) > 0 && string(t.Parameters) != screenParameters || len(t.OutputSchema) > 0 {
			return fmt.Errorf("extension tool %q draws a screen: the app decides its input, so it takes no parameters or output_schema of its own", t.Name)
		}
		t.Parameters = json.RawMessage(screenParameters)
	}
	input, err := compileSchema(t.Parameters, true)
	if err != nil {
		return fmt.Errorf("extension tool %q parameters: %w", t.Name, err)
	}
	t.contract = toolContract{input: input}
	if len(t.OutputSchema) > 0 {
		output, err := compileSchema(t.OutputSchema, false)
		if err != nil {
			return fmt.Errorf("extension tool %q output_schema: %w", t.Name, err)
		}
		t.contract.output = output
		t.contract.outputHint = outputFieldHint(output)
	}
	return nil
}

func validateValue(schema *jsonschema.Schema, value any) error {
	if err := schema.Validate(value); err != nil {
		// Do not echo data (e.g. actual input or output) into a tool error.
		var detail *jsonschema.ValidationError
		if errors.As(err, &detail) {
			for len(detail.Causes) > 0 {
				detail = detail.Causes[0]
			}
			return fmt.Errorf("expected schema at %q, failed %q", "/"+strings.Join(detail.InstanceLocation, "/"), strings.Join(detail.ErrorKind.KeywordPath(), "/"))
		}
		return errors.New("schema validation failed")
	}
	return nil
}

// ValidateArguments lets the review layer reject invalid requests before
// presenting a grant. Execute repeats it for callers outside foreground chat.
func (t SidecarTool) ValidateArguments(arguments json.RawMessage) error {
	return t.specification.ValidateArguments(arguments)
}

// ValidateArguments also checks examples before asking someone to review code.
func (t ToolManifest) ValidateArguments(arguments json.RawMessage) error {
	value, err := DecodeValue(arguments)
	if err != nil {
		return fmt.Errorf("invalid extension arguments: %w", err)
	}
	if _, ok := value.(map[string]any); !ok {
		return errors.New("extension arguments must be a JSON object")
	}
	if t.contract.input == nil {
		if err := t.compile(); err != nil {
			return err
		}
	}
	return validateValue(t.contract.input, value)
}

func (t SidecarTool) response(data []byte) (string, error) {
	value, err := DecodeValue(data)
	if err != nil {
		return "", err
	}
	obj, _ := value.(map[string]any)
	content, ok := obj["content"].(string)
	if !ok || len(obj) != 1 {
		return "", errors.New("expected only the content string")
	}
	if output := t.specification.contract.output; output != nil {
		result, err := DecodeValue([]byte(content))
		if err != nil {
			return "", errors.New("content must encode one JSON value for output_schema")
		}
		if err := validateValue(output, result); err != nil {
			return "", fmt.Errorf("output_schema: %w", err)
		}
	}
	return content, nil
}
