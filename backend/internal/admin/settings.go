package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var settingKinds = map[string]string{
	"business_name":      "string",
	"logo_url":           "string",
	"theme_color":        "string",
	"default_dp_percent": "dp",
	"open_hour":          "open_hour",
	"close_hour":         "close_hour",
	"hold_minutes":       "hold_minutes",
}

func normalizeSettings(req map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	out := make(map[string]json.RawMessage, len(req))
	for key, raw := range req {
		kind, ok := settingKinds[key]
		if !ok {
			return nil, fmt.Errorf("setting %q tidak dikenal", key)
		}
		switch kind {
		case "string":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return nil, fmt.Errorf("setting %q harus string", key)
			}
			b, _ := json.Marshal(s)
			out[key] = b
		case "dp":
			n, err := parseIntRaw(raw)
			if err != nil || n < 1 || n > 100 {
				return nil, errors.New("default_dp_percent harus 1-100")
			}
			b, _ := json.Marshal(n)
			out[key] = b
		case "open_hour":
			n, err := parseIntRaw(raw)
			if err != nil || n < 0 || n > 23 {
				return nil, errors.New("open_hour harus 0-23")
			}
			b, _ := json.Marshal(n)
			out[key] = b
		case "close_hour":
			n, err := parseIntRaw(raw)
			if err != nil || n < 1 || n > 24 {
				return nil, errors.New("close_hour harus 1-24")
			}
			b, _ := json.Marshal(n)
			out[key] = b
		case "hold_minutes":
			n, err := parseIntRaw(raw)
			if err != nil || n < 1 || n > 1440 {
				return nil, errors.New("hold_minutes harus 1-1440")
			}
			b, _ := json.Marshal(n)
			out[key] = b
		}
	}
	return out, nil
}

func parseIntRaw(raw json.RawMessage) (int, error) {
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strconv.Atoi(strings.TrimSpace(s))
	}
	return 0, errors.New("bukan angka")
}
