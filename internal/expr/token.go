// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package expr

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ErrNullCapture reports a token whose captured value is null.
var ErrNullCapture = errors.New("captured value is null")

var tokenPattern = regexp.MustCompile(`^captured\.([A-Za-z_][A-Za-z0-9_-]*)$`)

// part is literal text, or the name of a captured value.
type part struct{ text, name string }

func parse(s string) ([]part, error) {
	var parts []part
	var text strings.Builder
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "{{"), strings.HasPrefix(s[i:], "}}"):
			text.WriteByte(s[i])
			i += 2
		case s[i] == '}':
			return nil, fmt.Errorf("unmatched } in %q; write }} for a literal brace", s)
		case s[i] == '{':
			end := strings.IndexByte(s[i:], '}')
			if end < 0 {
				return nil, fmt.Errorf("unmatched { in %q; write {{ for a literal brace", s)
			}
			token := s[i+1 : i+end]
			match := tokenPattern.FindStringSubmatch(token)
			if match == nil {
				return nil, fmt.Errorf("unknown token {%s}; only {captured.<name>} is supported, and {{ is a literal brace", token)
			}
			if text.Len() > 0 {
				parts = append(parts, part{text: text.String()})
				text.Reset()
			}
			parts = append(parts, part{name: match[1]})
			i += end + 1
		default:
			text.WriteByte(s[i])
			i++
		}
	}
	if text.Len() > 0 {
		parts = append(parts, part{text: text.String()})
	}
	return parts, nil
}

func lookup(name string, captured map[string]any) (any, error) {
	v, ok := captured[name]
	if !ok {
		return nil, fmt.Errorf("{captured.%s} is not available: no such captured value", name)
	}
	if v == nil {
		return nil, fmt.Errorf("{captured.%s}: %w", name, ErrNullCapture)
	}
	return v, nil
}

func text(name string, v any) (string, error) {
	switch v := v.(type) {
	case string:
		return v, nil
	case json.Number:
		return v.String(), nil
	case bool:
		return strconv.FormatBool(v), nil
	}
	return "", fmt.Errorf("{captured.%s} is %s and cannot be part of a string", name, kind(v))
}

// Expand replaces tokens in every string inside v. A string that is only a token
// becomes the captured value with its JSON type.
func Expand(v any, captured map[string]any) (any, error) {
	switch v := v.(type) {
	case string:
		parts, err := parse(v)
		if err != nil {
			return nil, err
		}
		if len(parts) == 1 && parts[0].name != "" {
			return lookup(parts[0].name, captured)
		}
		return ExpandString(v, captured)
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			c, err := Expand(e, captured)
			if err != nil {
				return nil, err
			}
			out[i] = c
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			c, err := Expand(e, captured)
			if err != nil {
				return nil, err
			}
			out[k] = c
		}
		return out, nil
	}
	return v, nil
}

// ExpandString is Expand for a string that must stay a string.
func ExpandString(s string, captured map[string]any) (string, error) {
	parts, err := parse(s)
	if err != nil {
		return "", err
	}
	return render(parts, captured, func(_, v string) (string, error) { return v, nil })
}

// ExpandPath replaces tokens in a URL path and escapes the captured values. It
// refuses values that would make the path point at a parent or a collection.
func ExpandPath(s string, captured map[string]any) (string, error) {
	parts, err := parse(s)
	if err != nil {
		return "", err
	}
	return render(parts, captured, func(name, v string) (string, error) {
		if v == "" || v == "." || v == ".." {
			return "", fmt.Errorf("{captured.%s} is %q, which would change which object the path refers to", name, v)
		}
		return url.PathEscape(v), nil
	})
}

func render(parts []part, captured map[string]any, escape func(name, v string) (string, error)) (string, error) {
	var out strings.Builder
	for _, p := range parts {
		if p.name == "" {
			out.WriteString(p.text)
			continue
		}
		v, err := lookup(p.name, captured)
		if err != nil {
			return "", err
		}
		s, err := text(p.name, v)
		if err != nil {
			return "", err
		}
		if s, err = escape(p.name, s); err != nil {
			return "", err
		}
		out.WriteString(s)
	}
	return out.String(), nil
}

// ValidateTokens checks every string inside v without needing captured values.
func ValidateTokens(v any, names []string) error {
	switch v := v.(type) {
	case string:
		parts, err := parse(v)
		if err != nil {
			return err
		}
		for _, p := range parts {
			if p.name != "" && !slices.Contains(names, p.name) {
				return fmt.Errorf("{captured.%s} is not declared in capture", p.name)
			}
		}
	case []any:
		for _, e := range v {
			if err := ValidateTokens(e, names); err != nil {
				return err
			}
		}
	case map[string]any:
		for _, e := range v {
			if err := ValidateTokens(e, names); err != nil {
				return err
			}
		}
	}
	return nil
}

var onlyToken = regexp.MustCompile(`^\{captured\.([^{}]+)\}$`)

// Link returns the captured value when s is a single token and the value is a
// URL or an absolute path, such as a Location header. Otherwise it returns "".
func Link(s string, captured map[string]any) string {
	m := onlyToken.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	v, _ := captured[m[1]].(string)
	if strings.HasPrefix(v, "/") || strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		return v
	}
	return ""
}
