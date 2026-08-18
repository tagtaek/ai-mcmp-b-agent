package adapter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"
)

var timeType = reflect.TypeOf(time.Time{})

// validateExactFieldNames closes encoding/json's case-insensitive fallback.
// Schema property names are case-sensitive, so "SchemaVersion" must not be
// accepted as an alias for "schemaVersion".
func validateExactFieldNames(data []byte, value any) error {
	return validateJSONValue(json.RawMessage(data), reflect.TypeOf(value), "$")
}

func validateJSONValue(raw json.RawMessage, valueType reflect.Type, path string) error {
	raw = bytes.TrimSpace(raw)
	if bytes.Equal(raw, []byte("null")) || valueType == nil {
		return nil
	}
	for valueType.Kind() == reflect.Pointer {
		valueType = valueType.Elem()
	}

	switch valueType.Kind() {
	case reflect.Struct:
		if valueType == timeType {
			return nil
		}
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			return nil // The typed decoder reports syntax and type errors first.
		}
		fields := exactJSONFields(valueType)
		for name, child := range object {
			fieldType, ok := fields[name]
			if !ok {
				return fmt.Errorf("property %q at %s does not exactly match the contract; property names are case-sensitive", name, path)
			}
			if err := validateJSONValue(child, fieldType, path+"."+name); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil
		}
		for index, item := range items {
			if err := validateJSONValue(item, valueType.Elem(), fmt.Sprintf("%s[%d]", path, index)); err != nil {
				return err
			}
		}
	}
	return nil
}

func exactJSONFields(valueType reflect.Type) map[string]reflect.Type {
	result := make(map[string]reflect.Type)
	for index := 0; index < valueType.NumField(); index++ {
		field := valueType.Field(index)
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name == "-" {
			continue
		}
		if field.Anonymous && name == "" {
			embedded := field.Type
			for embedded.Kind() == reflect.Pointer {
				embedded = embedded.Elem()
			}
			if embedded.Kind() == reflect.Struct {
				for embeddedName, embeddedType := range exactJSONFields(embedded) {
					result[embeddedName] = embeddedType
				}
				continue
			}
		}
		if name == "" {
			name = field.Name
		}
		result[name] = field.Type
	}
	return result
}
