package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/model"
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

func credentialSource(name string) string { _, source := ResolveCredential(name); return source }

// ResolveCredential is shared by chat and diagnostics. Never log the first result.
func ResolveCredential(name string) (string, string) {
	if name == "" {
		return "", "not configured"
	}
	if v, src := model.EnvCredential(name); v != "" {
		return v, src
	}
	path := filepath.Join(DataDir(), "credentials.json")
	var creds map[string]string
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &creds) == nil && creds[name] != "" {
		return creds[name], "credential store " + path
	}
	return "", "missing (resolver: " + name + ")"
}

// Sources reports discovered files, winning setting sources and safe runtime
// credential provenance. It never formats configuration or credential values.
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
	b.WriteString("Credential sources (values hidden):\n")
	providers := make([]string, 0, len(c.Providers))
	for name := range c.Providers {
		providers = append(providers, name)
	}
	sort.Strings(providers)
	for _, name := range providers {
		p := c.Providers[name]
		providerSource := c.origins["providers."+name]
		if providerSource == "" {
			providerSource = "default"
		}
		label := "providers." + safeLabel(name)
		modelSrc, baseSrc := providerSource, providerSource
		if p.Model == "" {
			modelSrc = "not configured"
		}
		if name == c.Provider && c.Model != "" {
			modelSrc = c.origins["model"]
			if modelSrc == "" {
				modelSrc = "runtime"
			}
		}
		if p.BaseURL == "" {
			baseSrc = "transport default"
		}
		dest := p.Destination()
		if dest == "" {
			dest = "unavailable"
		}
		cred := credentialSource(p.APIKeyEnv)
		header := "Authorization"
		if strings.HasPrefix(p.Type, "anthropic") {
			header = "x-api-key"
		}
		for k := range p.Headers {
			if strings.EqualFold(k, header) {
				cred = "header override: " + providerSource
			}
		}
		if p.Type == "mock" {
			dest = "local"
			baseSrc = "none"
			cred = "not configured"
		}
		fmt.Fprintf(&b, "%s model source: %s\n%s destination source: %s\n%s destination: %s\n%s credential: %s\n", label, safeLabel(modelSrc), label, safeLabel(baseSrc), label, dest, label, safeLabel(cred))
	}
	return b.String()
}
