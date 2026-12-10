package mapstructure

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var defaultNormalizeTimeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
	"2006/01/02 15:04:05",
	"2006/01/02",
	time.RFC1123Z,
	time.RFC1123,
	time.ANSIC,
	time.UnixDate,
}

// NormalizeTimeHookFunc decodes common string, map, and numeric representations
// of an instant into time.Time. It is opt-in so existing StringToTimeHookFunc
// layouts and direct time.Time decoding remain unchanged.
func NormalizeTimeHookFunc(layouts ...string) DecodeHookFunc {
	if len(layouts) == 0 {
		layouts = append([]string(nil), defaultNormalizeTimeLayouts...)
	}

	return func(from reflect.Type, to reflect.Type, data interface{}) (interface{}, error) {
		if to != reflect.TypeOf(time.Time{}) {
			return data, nil
		}

		switch value := data.(type) {
		case time.Time:
			return value, nil
		case string:
			return parseNormalizedTimeString(value, layouts)
		case map[string]interface{}:
			return timeFromNormalizedMap(value)
		case map[string]string:
			converted := make(map[string]interface{}, len(value))
			for key, item := range value {
				converted[key] = item
			}
			return timeFromNormalizedMap(converted)
		case map[interface{}]interface{}:
			converted := make(map[string]interface{}, len(value))
			for key, item := range value {
				converted[fmt.Sprint(key)] = item
			}
			return timeFromNormalizedMap(converted)
		default:
			if seconds, ok := normalizedNumericFloat(data); ok {
				return timeFromNumericInstant(seconds), nil
			}
			return data, nil
		}
	}
}

// NormalizationDecoderConfig builds the shared tolerant profile used by ingress
// paths that must decode the same business document into identical fields.
// Callers can override fields before passing the config to NewDecoder.
func NormalizationDecoderConfig(result interface{}) *DecoderConfig {
	return &DecoderConfig{
		Result:                   result,
		WeaklyTypedInput:         true,
		StringSliceSeparator:     ",",
		RejectNonIntegralNumbers: true,
		DecodeHook:               NormalizeTimeHookFunc(),
	}
}

// NormalizeDecode decodes heterogeneous map or generic values with the shared
// normalization profile. It does not change the default Decode behavior.
func NormalizeDecode(input interface{}, output interface{}) error {
	decoder, err := NewDecoder(NormalizationDecoderConfig(output))
	if err != nil {
		return err
	}
	return decoder.Decode(input)
}

// NormalizeJSON decodes JSON bytes using json.Number for numeric literals and
// then applies the shared normalization profile.
func NormalizeJSON(data []byte, output interface{}) error {
	var input interface{}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&input); err != nil {
		return err
	}
	return NormalizeDecode(input, output)
}

func parseNormalizedTimeString(value string, layouts []string) (time.Time, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return time.Time{}, fmt.Errorf("cannot parse empty string as time.Time")
	}

	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed, nil
		}
	}

	if seconds, err := strconv.ParseFloat(text, 64); err == nil {
		return timeFromNumericInstant(seconds), nil
	}

	return time.Time{}, fmt.Errorf("cannot parse %q as time.Time", value)
}

func timeFromNormalizedMap(values map[string]interface{}) (time.Time, error) {
	for _, key := range []string{"time", "Time", "created_at", "CreatedAt", "timestamp", "Timestamp"} {
		if text, ok := values[key].(string); ok && strings.TrimSpace(text) != "" {
			return parseNormalizedTimeString(text, defaultNormalizeTimeLayouts)
		}
	}

	if seconds, ok := normalizedMapNumber(values, "seconds", "Seconds", "unix", "Unix", "unix_seconds", "unixSeconds"); ok {
		nanos, _ := normalizedMapNumber(values, "nanos", "Nanos", "nanoseconds", "Nanoseconds")
		return time.Unix(int64(seconds), int64(nanos)).UTC(), nil
	}

	year, hasYear := normalizedMapNumber(values, "year", "Year")
	month, hasMonth := normalizedMapNumber(values, "month", "Month")
	day, hasDay := normalizedMapNumber(values, "day", "Day")
	if hasYear && hasMonth && hasDay {
		hour, _ := normalizedMapNumber(values, "hour", "Hour")
		minute, _ := normalizedMapNumber(values, "minute", "Minute")
		second, _ := normalizedMapNumber(values, "second", "Second")
		nanosecond, _ := normalizedMapNumber(values, "nanosecond", "Nanosecond", "nanos", "Nanos")
		location := time.UTC
		if offset, hasOffset := normalizedMapNumber(values, "utc_offset", "UTC_Offset", "timezone_offset", "TimezoneOffset", "offset", "Offset"); hasOffset {
			location = time.FixedZone("normalized", int(offset))
		}
		return time.Date(
			int(year), time.Month(int(month)), int(day),
			int(hour), int(minute), int(second), int(nanosecond), location,
		), nil
	}

	return time.Time{}, fmt.Errorf("cannot normalize time map %#v", values)
}

func normalizedMapNumber(values map[string]interface{}, keys ...string) (float64, bool) {
	for _, key := range keys {
		if value, ok := values[key]; ok {
			if number, ok := normalizedNumericFloat(value); ok {
				return number, true
			}
		}
	}
	return 0, false
}

func normalizedNumericFloat(value interface{}) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int8:
		return float64(number), true
	case int16:
		return float64(number), true
	case int32:
		return float64(number), true
	case int64:
		return float64(number), true
	case uint:
		return float64(number), true
	case uint8:
		return float64(number), true
	case uint16:
		return float64(number), true
	case uint32:
		return float64(number), true
	case uint64:
		return float64(number), true
	case json.Number:
		parsed, err := number.Float64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(number), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func timeFromNumericInstant(value float64) time.Time {
	absolute := math.Abs(value)
	switch {
	case absolute >= 1e18:
		return time.Unix(0, int64(value)).UTC()
	case absolute >= 1e15:
		return time.Unix(0, int64(value*float64(time.Microsecond))).UTC()
	case absolute >= 1e12:
		return time.Unix(int64(value/1e3), int64((math.Mod(value, 1e3))*1e6)).UTC()
	default:
		return time.Unix(int64(value), 0).UTC()
	}
}
