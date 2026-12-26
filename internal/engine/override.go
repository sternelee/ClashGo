package engine

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// MergeOverride deep-merges an override YAML over a profile's YAML: maps merge
// key by key, and any other value (scalar, list, null) in the override
// replaces the profile's. An empty override returns base unchanged.
func MergeOverride(base, override []byte) ([]byte, error) {
	if len(override) == 0 {
		return base, nil
	}
	baseDoc := map[string]any{}
	if len(base) > 0 {
		if err := yaml.Unmarshal(base, &baseDoc); err != nil {
			return nil, fmt.Errorf("profile is not valid YAML: %w", err)
		}
	}
	overDoc := map[string]any{}
	if err := yaml.Unmarshal(override, &overDoc); err != nil {
		return nil, fmt.Errorf("override is not valid YAML: %w", err)
	}
	if baseDoc == nil {
		baseDoc = map[string]any{}
	}
	merged := mergeMaps(baseDoc, overDoc)
	out, err := yaml.Marshal(merged)
	if err != nil {
		return nil, fmt.Errorf("encode merged override: %w", err)
	}
	return out, nil
}

func mergeMaps(dst, src map[string]any) map[string]any {
	if dst == nil {
		dst = map[string]any{}
	}
	for k, v := range src {
		if sm, ok := v.(map[string]any); ok {
			if dm, ok := dst[k].(map[string]any); ok {
				dst[k] = mergeMaps(dm, sm)
				continue
			}
		}
		dst[k] = v
	}
	return dst
}
