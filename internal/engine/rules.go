package engine

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// RulesOf returns the effective rule lines of a profile with override merged
// over it.
func RulesOf(profileYAML, overrideYAML []byte) ([]string, error) {
	merged, err := MergeOverride(profileYAML, overrideYAML)
	if err != nil {
		return nil, err
	}
	doc := map[string]any{}
	if len(merged) > 0 {
		if err := yaml.Unmarshal(merged, &doc); err != nil {
			return nil, err
		}
	}
	out := []string{}
	if list, ok := doc["rules"].([]any); ok {
		for _, v := range list {
			out = append(out, fmt.Sprint(v))
		}
	}
	return out, nil
}

// SetOverrideRules returns an override YAML with its rules list replaced by
// rules, keeping the override's other keys.
func SetOverrideRules(overrideYAML []byte, rules []string) ([]byte, error) {
	doc := map[string]any{}
	if len(strings.TrimSpace(string(overrideYAML))) > 0 {
		if err := yaml.Unmarshal(overrideYAML, &doc); err != nil {
			return nil, fmt.Errorf("override is not valid YAML: %w", err)
		}
	}
	if doc == nil {
		doc = map[string]any{}
	}
	list := make([]any, 0, len(rules))
	for _, r := range rules {
		list = append(list, r)
	}
	doc["rules"] = list
	return yaml.Marshal(doc)
}

// SplitRuleLines splits the rules editor's text into rule lines, trimming
// blanks and dropping empty lines and comments.
func SplitRuleLines(text string) []string {
	out := []string{}
	for _, line := range strings.Split(text, "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		out = append(out, s)
	}
	return out
}
