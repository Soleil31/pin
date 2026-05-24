package gemini

import (
	"fmt"
	"strings"

	"google.golang.org/genai"
)

// OpenAISchemaToGenai converts an OpenAI-style JSON Schema (map[string]interface{})
// to a *genai.Schema suitable for the native Gemini SDK.
func OpenAISchemaToGenai(schema map[string]interface{}) (*genai.Schema, error) {
	return convertSchema(schema)
}

func convertSchema(schema map[string]interface{}) (*genai.Schema, error) {
	s := &genai.Schema{}

	// Type
	if t, ok := schema["type"]; ok {
		switch v := t.(type) {
		case string:
			s.Type = mapSchemaType(v)
		case []interface{}:
			// Nullable: ["string", "null"]
			for _, item := range v {
				str, ok := item.(string)
				if !ok {
					continue
				}
				if str == "null" {
					s.Nullable = new(true)
				} else {
					s.Type = mapSchemaType(str)
				}
			}
		case []string:
			for _, str := range v {
				if str == "null" {
					s.Nullable = new(true)
				} else {
					s.Type = mapSchemaType(str)
				}
			}
		}
	}

	// Description
	if desc, ok := schema["description"].(string); ok {
		s.Description = desc
	}

	// Enum
	if enumRaw, ok := schema["enum"]; ok {
		switch ev := enumRaw.(type) {
		case []interface{}:
			for _, e := range ev {
				if str, ok := e.(string); ok {
					s.Enum = append(s.Enum, str)
				}
			}
		case []string:
			s.Enum = append(s.Enum, ev...)
		}
	}

	// Properties (object type)
	if props, ok := schema["properties"].(map[string]interface{}); ok {
		s.Properties = make(map[string]*genai.Schema, len(props))
		for key, val := range props {
			propMap, ok := val.(map[string]interface{})
			if !ok {
				continue
			}
			propSchema, err := convertSchema(propMap)
			if err != nil {
				return nil, fmt.Errorf("property %q: %w", key, err)
			}
			s.Properties[key] = propSchema
		}
	}

	// Required
	if req, ok := schema["required"]; ok {
		switch rv := req.(type) {
		case []interface{}:
			for _, r := range rv {
				if str, ok := r.(string); ok {
					s.Required = append(s.Required, str)
				}
			}
		case []string:
			s.Required = append(s.Required, rv...)
		}
	}

	// Items (array type)
	if items, ok := schema["items"].(map[string]interface{}); ok {
		itemSchema, err := convertSchema(items)
		if err != nil {
			return nil, fmt.Errorf("items: %w", err)
		}
		s.Items = itemSchema
	}

	return s, nil
}

func mapSchemaType(t string) genai.Type {
	switch strings.ToLower(t) {
	case "string":
		return genai.TypeString
	case "number":
		return genai.TypeNumber
	case "integer":
		return genai.TypeInteger
	case "boolean":
		return genai.TypeBoolean
	case "array":
		return genai.TypeArray
	case "object":
		return genai.TypeObject
	default:
		return genai.TypeString
	}
}
