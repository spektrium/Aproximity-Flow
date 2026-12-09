package modules

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var (
	secretRef = regexp.MustCompile(`^\$\{\{\s*secrets\.([A-Za-z_][A-Za-z0-9_]{0,63})\s*\}\}$`)
	stepRef   = regexp.MustCompile(`^\$\{\{\s*steps\.([A-Za-z_][A-Za-z0-9_-]{0,63})\.outputs\.([A-Za-z_][A-Za-z0-9_-]{0,63})\s*\}\}$`)
	pathOK    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,200}$`)
)

// Apply checks module inputs. A missing node uses defaults.
// Secret fields become {"$secret": name}. They are not string values.
func Apply(node *yaml.Node, fields []Field, path string) (map[string]any, []Ref, error) {
	present := map[string]*yaml.Node{}
	lines := map[string]int{}
	columns := map[string]int{}
	if node != nil {
		node = resolve(node)
		if node.Kind != yaml.MappingNode {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "invalid", Message: "Module inputs must be a mapping."}
		}
		if len(node.Content)%2 != 0 {
			return nil, nil, &Error{Field: path, Line: node.Line, Code: "yaml", Message: "Module inputs are not a valid mapping."}
		}
		known := map[string]Field{}
		for _, field := range fields {
			known[field.Name] = field
		}
		for i := 0; i < len(node.Content); i += 2 {
			key := resolve(node.Content[i])
			value := resolve(node.Content[i+1])
			if _, ok := known[key.Value]; !ok {
				return nil, nil, &Error{Field: path + "." + key.Value, Line: key.Line, Column: key.Column, Code: "unknown", Message: "The parameter is not part of this module.", Suggestion: "Remove it or check the module documentation."}
			}
			if _, ok := present[key.Value]; ok {
				return nil, nil, &Error{Field: path + "." + key.Value, Line: key.Line, Code: "duplicate", Message: "The parameter is repeated."}
			}
			present[key.Value] = value
			lines[key.Value] = key.Line
			columns[key.Value] = key.Column
		}
	}
	out := map[string]any{}
	var refs []Ref
	for _, field := range fields {
		value, ok := present[field.Name]
		fieldPath := path + "." + field.Name
		if !ok {
			if field.Required && field.Default == nil {
				return nil, nil, &Error{Field: fieldPath, Line: lineOf(node), Code: "required", Message: "Add " + field.Name + "."}
			}
			if field.Default != nil {
				out[field.Name] = field.Default
			}
			continue
		}
		decoded, more, err := decodeField(value, field, fieldPath)
		if err != nil {
			return nil, nil, err
		}
		out[field.Name] = decoded
		for _, ref := range more {
			ref.Input = field.Name
			refs = append(refs, ref)
		}
	}
	for _, field := range fields {
		if _, ok := out[field.Name]; !ok {
			continue
		}
		for _, other := range field.Conflicts {
			if _, also := out[other]; also {
				return nil, nil, &Error{Field: path + "." + field.Name, Line: lines[field.Name], Column: columns[field.Name], Code: "conflict", Message: field.Name + " cannot be combined with " + other + "."}
			}
		}
	}
	return out, refs, nil
}

func decodeField(node *yaml.Node, field Field, path string) (any, []Ref, error) {
	node = resolve(node)
	switch field.Type {
	case "string", "path", "url", "enum", "duration":
		if node.Kind != yaml.ScalarNode || node.Tag == "!!map" || node.Tag == "!!seq" {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "type", Message: field.Name + " must be a string."}
		}
		text := node.Value
		if field.Type != "string" && (strings.Contains(text, "${{") || node.Tag == "!!null") {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "type", Message: field.Name + " must be a literal " + field.Type + "."}
		}
		if match := secretRef.FindStringSubmatch(strings.TrimSpace(text)); match != nil {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "secret_reference", Message: "This parameter does not accept a secret. Use a secret parameter.", Suggestion: "Secrets passed as ordinary strings can leak into logs and arguments."}
		}
		if match := stepRef.FindStringSubmatch(strings.TrimSpace(text)); match != nil && field.Type == "string" {
			return map[string]any{"$step": match[1], "$output": match[2]}, nil, nil
		}
		if strings.Contains(text, "${{") {
			if field.Type == "string" && (strings.Contains(text, "inputs.") || strings.Contains(text, "matrix.")) {
				return text, nil, nil
			}
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "expression", Message: "This value cannot contain an expression.", Suggestion: "Use a whole-string input or matrix expression on a string parameter, a secret reference on a secret parameter, or a step output reference."}
		}
		if err := checkText(field, text, path, node); err != nil {
			return nil, nil, err
		}
		return text, nil, nil
	case "secret":
		if node.Kind != yaml.ScalarNode {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "secret_reference", Message: "Pass a secret reference such as ${{ secrets.NAME }}."}
		}
		match := secretRef.FindStringSubmatch(strings.TrimSpace(node.Value))
		if match == nil {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "secret_reference", Message: "A secret parameter must be a secret reference, not a literal.", Suggestion: "Use ${{ secrets.NAME }}. The value stays out of the plan."}
		}
		return map[string]any{"$secret": match[1]}, []Ref{{Name: match[1], Input: field.Name}}, nil
	case "integer":
		if node.Kind != yaml.ScalarNode || node.Tag != "!!int" {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "type", Message: field.Name + " must be an integer."}
		}
		number, err := strconv.ParseInt(node.Value, 10, 64)
		if err != nil {
			return nil, nil, &Error{Field: path, Line: node.Line, Code: "type", Message: field.Name + " must be an integer."}
		}
		if err := checkRange(field, float64(number), path, node); err != nil {
			return nil, nil, err
		}
		return number, nil, nil
	case "number":
		if node.Kind != yaml.ScalarNode || (node.Tag != "!!int" && node.Tag != "!!float") {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "type", Message: field.Name + " must be a number."}
		}
		number, err := strconv.ParseFloat(node.Value, 64)
		if err != nil {
			return nil, nil, &Error{Field: path, Line: node.Line, Code: "type", Message: field.Name + " must be a number."}
		}
		if err := checkRange(field, number, path, node); err != nil {
			return nil, nil, err
		}
		return number, nil, nil
	case "boolean":
		if node.Kind != yaml.ScalarNode || node.Tag != "!!bool" {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "type", Message: field.Name + " must be true or false."}
		}
		return node.Value == "true", nil, nil
	case "array":
		if node.Kind != yaml.SequenceNode {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "type", Message: field.Name + " must be a list."}
		}
		if len(node.Content) > 32 {
			return nil, nil, &Error{Field: path, Line: node.Line, Code: "limit", Message: field.Name + " has too many items."}
		}
		item := Field{Name: field.Name, Type: field.ItemType}
		if item.Type == "" {
			item.Type = "string"
		}
		var items []any
		var refs []Ref
		for i, child := range node.Content {
			decoded, more, err := decodeField(child, item, fmt.Sprintf("%s[%d]", path, i))
			if err != nil {
				return nil, nil, err
			}
			items = append(items, decoded)
			refs = append(refs, more...)
		}
		if items == nil {
			items = []any{}
		}
		return items, refs, nil
	case "string_map":
		if node.Kind != yaml.MappingNode {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "type", Message: field.Name + " must be a mapping of strings."}
		}
		out := map[string]any{}
		if len(node.Content)%2 != 0 {
			return nil, nil, &Error{Field: path, Line: node.Line, Code: "yaml", Message: "The mapping is not valid."}
		}
		for i := 0; i < len(node.Content); i += 2 {
			key := resolve(node.Content[i])
			value := resolve(node.Content[i+1])
			if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`).MatchString(key.Value) {
				return nil, nil, &Error{Field: path + "." + key.Value, Line: key.Line, Code: "invalid", Message: "The name contains unsupported characters."}
			}
			if value.Kind != yaml.ScalarNode || value.Tag == "!!map" || value.Tag == "!!seq" {
				return nil, nil, &Error{Field: path + "." + key.Value, Line: value.Line, Code: "type", Message: "The value must be a string."}
			}
			if secretRef.MatchString(strings.TrimSpace(value.Value)) || strings.Contains(value.Value, "${{") {
				return nil, nil, &Error{Field: path + "." + key.Value, Line: value.Line, Code: "secret_reference", Message: "Do not pass a secret in this mapping.", Suggestion: "BuildKit secrets use the secrets parameter, not build arguments."}
			}
			out[key.Value] = value.Value
		}
		return out, nil, nil
	case "object":
		if node.Kind != yaml.MappingNode {
			return nil, nil, &Error{Field: path, Line: node.Line, Column: node.Column, Code: "type", Message: field.Name + " must be a mapping."}
		}
		decoded, refs, err := Apply(node, field.Properties, path)
		return decoded, refs, err
	default:
		return nil, nil, &Error{Field: path, Code: "type", Message: "Unsupported input type " + field.Type + "."}
	}
}

func checkText(field Field, text, path string, node *yaml.Node) error {
	if strings.ContainsAny(text, "\x00\r\n") {
		return &Error{Field: path, Line: node.Line, Code: "invalid", Message: "The value cannot contain a line break."}
	}
	switch field.Type {
	case "enum":
		for _, item := range field.Enum {
			if item == text {
				return nil
			}
		}
		return &Error{Field: path, Line: node.Line, Column: node.Column, Code: "enum", Message: "The value is not one of the allowed choices."}
	case "duration":
		parsed, err := time.ParseDuration(text)
		if err != nil || parsed < 0 {
			return &Error{Field: path, Line: node.Line, Code: "type", Message: "Use a duration such as 30s or 5m."}
		}
		return nil
	case "path":
		if text == "." || text == "./" {
			return nil
		}
		cleaned := strings.TrimPrefix(text, "./")
		if !pathOK.MatchString(cleaned) || strings.Contains(cleaned, "..") || strings.HasPrefix(text, "/") {
			return &Error{Field: path, Line: node.Line, Column: node.Column, Code: "path", Message: "The path must stay inside the workspace."}
		}
		return nil
	case "url":
		parsed, err := url.Parse(text)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil {
			return &Error{Field: path, Line: node.Line, Column: node.Column, Code: "url", Message: "Use an http or https URL without embedded credentials."}
		}
		return nil
	default:
		if len(text) > 4096 {
			return &Error{Field: path, Line: node.Line, Code: "limit", Message: "The value is too long."}
		}
		return nil
	}
}

func checkRange(field Field, number float64, path string, node *yaml.Node) error {
	if field.Min != nil && number < *field.Min {
		return &Error{Field: path, Line: node.Line, Code: "range", Message: field.Name + " is below the minimum."}
	}
	if field.Max != nil && number > *field.Max {
		return &Error{Field: path, Line: node.Line, Code: "range", Message: field.Name + " is above the maximum."}
	}
	return nil
}

func resolve(node *yaml.Node) *yaml.Node {
	for node != nil && node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	return node
}

func lineOf(node *yaml.Node) int {
	if node == nil {
		return 0
	}
	return node.Line
}
