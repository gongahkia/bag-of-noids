package extension

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

var simpleOutputField = regexp.MustCompile(`^\$\.[a-zA-Z_][a-zA-Z0-9_]*$`)

func outputFieldHint(schema *jsonschema.Schema) string {
	var object jsonschema.Types
	object.Add("object")
	if len(schema.Properties) == 0 || schema.Types != nil && *schema.Types&object == 0 {
		return ""
	}
	// The list is advisory. Never copy schema descriptions, examples or nested values.
	var keys []string
	for _, name := range slices.Sorted(maps.Keys(schema.Properties)) {
		field := schema.Properties[name]
		if len(name) > 24 || !simpleOutputField.MatchString("$."+name) || privateDiagnostic(name+":") ||
			field.Bool != nil && !*field.Bool {
			continue
		}
		keys = append(keys, name)
		if len(keys) == 6 {
			break
		}
	}
	if len(keys) == 0 {
		return ""
	}
	names, _ := json.Marshal(keys)
	return " JSON keys for bind include " + string(names) + "."
}

// ValidateBindings checks a partial call and normalizes unambiguous field
// names in the caller's plan. Execute still validates the fully resolved
// call, including conditionals and constraints spanning fields.
func (t SidecarTool) ValidateBindings(previous agent.Tool, literals map[string]json.RawMessage, bindings map[string]string) error {
	input := t.specification.contract.input
	if input == nil {
		return errors.New("extension tool has no validated parameters")
	}
	for _, key := range input.Required {
		if _, present := literals[key]; !present && bindings[key] == "" {
			return fmt.Errorf("missing required argument %q", key)
		}
	}
	for key, data := range literals {
		schema, allowed := property(input, key)
		if !allowed {
			return fmt.Errorf("unknown argument %q", key)
		}
		if schema != nil {
			value, err := DecodeValue(data)
			if err != nil {
				return err
			}
			if err := validateValue(schema, value); err != nil {
				return fmt.Errorf("argument %q: %w", key, err)
			}
		}
	}
	source, _ := previous.(SidecarTool)
	for key, field := range bindings {
		target, allowed := property(input, key)
		if !allowed {
			return fmt.Errorf("unknown bound argument %q", key)
		}
		output := source.specification.contract.output
		switch field {
		case "$text":
			var text jsonschema.Types
			text.Add("string")
			output = &jsonschema.Schema{Types: &text}
		case "$":
		default:
			var object jsonschema.Types
			object.Add("object")
			if !overlap(output, &jsonschema.Schema{Types: &object}) {
				return errors.New("cannot bind a field from a non-object output")
			}
			declared := output
			output, allowed = property(declared, field)
			// Preserve literal dotted keys, even when the output is untyped.
			if !allowed && simpleOutputField.MatchString(field) && declared.Properties[field[2:]] != nil {
				output, allowed = property(declared, field[2:])
				if allowed {
					bindings[key] = field[2:]
				}
			}
			if !allowed {
				return fmt.Errorf("previous tool does not produce field %q. Bind a top-level field by its bare name without a result wrapper.%s", field, source.specification.contract.outputHint)
			}
		}
		if !overlap(target, output) {
			return fmt.Errorf("incompatible type for bound argument %q", key)
		}
	}
	return nil
}

func property(schema *jsonschema.Schema, key string) (*jsonschema.Schema, bool) {
	if schema == nil {
		return nil, true
	}
	if field := schema.Properties[key]; field != nil {
		return field, field.Bool == nil || *field.Bool
	}
	for pattern := range schema.PatternProperties {
		if pattern.MatchString(key) {
			return nil, true
		}
	}
	switch more := schema.AdditionalProperties.(type) {
	case bool:
		return nil, more
	case *jsonschema.Schema:
		return more, more.Bool == nil || *more.Bool
	}
	return nil, true
}

func overlap(a, b *jsonschema.Schema) bool {
	if a == nil || b == nil || a.Types == nil || b.Types == nil {
		return true
	}
	// "number" also admits integers.
	possible := func(types jsonschema.Types) jsonschema.Types {
		var number jsonschema.Types
		number.Add("number")
		if types&number != 0 {
			types.Add("integer")
		}
		return types
	}
	return possible(*a.Types)&possible(*b.Types) != 0
}
