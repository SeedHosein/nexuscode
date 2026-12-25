package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

func jsonName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	return name
}

// Walk the validated document in input order so repeated fields and explicit
// assignments of the same value still have the right source.
func (c *Config) recordFile(path string, data []byte) {
	c.recordObject(reflect.TypeOf(*c), "", path, data)
}

func (c *Config) recordObject(t reflect.Type, prefix, path string, raw []byte) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if token, _ := dec.Token(); token != json.Delim('{') {
		return
	}
	for dec.More() {
		name, _ := dec.Token()
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return
		}
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			tag := jsonName(field)
			if tag == "" || !strings.EqualFold(tag, name.(string)) {
				continue
			}
			key := prefix + tag
			switch field.Type.Kind() {
			case reflect.Struct:
				c.recordObject(field.Type, key+".", path, value)
			case reflect.Map:
				// encoding/json replaces each named entry as a unit.
				var entries map[string]json.RawMessage
				if json.Unmarshal(value, &entries) == nil {
					c.origins[key] = path
					for entry := range entries {
						c.origins[key+"."+entry] = path
					}
				}
			case reflect.Slice:
				c.origins[key] = path
			default:
				if string(value) != "null" { // null leaves scalars unchanged
					c.origins[key] = path
				}
			}
			break
		}
	}
}

func settingKeys(v reflect.Value, prefix string) []string {
	var keys []string
	for i := 0; i < v.NumField(); i++ {
		name := jsonName(v.Type().Field(i))
		if name == "" {
			continue
		}
		key, field := prefix+name, v.Field(i)
		switch {
		case field.Kind() == reflect.Struct:
			keys = append(keys, settingKeys(field, key+".")...)
		case field.Kind() == reflect.Map && field.Len() > 0:
			for _, entry := range field.MapKeys() {
				keys = append(keys, key+"."+entry.String())
			}
		default:
			keys = append(keys, key)
		}
	}
	return keys
}

func safeLabel(text string) string {
	if strings.IndexFunc(text, func(r rune) bool { return !strconv.IsPrint(r) }) >= 0 {
		return strconv.Quote(text)
	}
	return text
}

// Sources reports discovered files in load order and the winning source for
// each setting, without formatting any configuration values.
func (c *Config) Sources() string {
	var b strings.Builder
	b.WriteString("Config files:\n")
	if len(c.sourceFiles) == 0 {
		b.WriteString("(none)\n")
	}
	for _, file := range c.sourceFiles {
		fmt.Fprintln(&b, safeLabel(file))
	}
	b.WriteString("Effective sources:\n")
	keys := settingKeys(reflect.ValueOf(c).Elem(), "")
	sort.Strings(keys)
	for _, key := range keys {
		source := c.origins[key]
		if source == "" {
			source = "default"
		}
		fmt.Fprintf(&b, "%s: %s\n", safeLabel(key), safeLabel(source))
	}
	return b.String()
}
