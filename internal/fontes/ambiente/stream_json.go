package ambiente

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type jsonRecord struct {
	normValues map[string]fieldValue
}

func newJSONRecord(obj map[string]any) jsonRecord {
	normValues := make(map[string]fieldValue, len(obj))
	for k, v := range obj {
		nk := normalizeKey(k)
		if nk == "" {
			continue
		}
		if _, exists := normValues[nk]; exists {
			continue
		}
		fv, ok := anyToFieldValue(v)
		if ok {
			normValues[nk] = fv
		}
	}
	return jsonRecord{normValues: normValues}
}

func (r jsonRecord) get(aliases ...string) string {
	for _, alias := range aliases {
		fv, ok := r.normValues[normalizeKey(alias)]
		if !ok {
			continue
		}
		if v := cleanValue(fv.raw); v != "" {
			return v
		}
	}
	return ""
}

func (r jsonRecord) getMoney(aliases ...string) (fieldValue, bool) {
	for _, alias := range aliases {
		fv, ok := r.normValues[normalizeKey(alias)]
		if !ok {
			continue
		}
		if strings.TrimSpace(fv.raw) != "" {
			return fv, true
		}
	}
	return fieldValue{}, false
}

func anyToFieldValue(v any) (fieldValue, bool) {
	if v == nil {
		return fieldValue{}, false
	}
	switch x := v.(type) {
	case string:
		return fieldValue{raw: strings.TrimSpace(x)}, true
	case json.Number:
		return fieldValue{raw: x.String(), isJSONNumber: true}, true
	case bool:
		return fieldValue{raw: strconv.FormatBool(x)}, true
	case float64:
		return fieldValue{raw: strconv.FormatFloat(x, 'f', -1, 64), isJSONNumber: true}, true
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return fieldValue{}, false
		}
		return fieldValue{raw: string(b)}, true
	}
}

func streamJSONRecords(r io.Reader, onRecord func(src fieldSource, geom, ptLat, ptLon string) error) error {
	dec := json.NewDecoder(r)
	dec.UseNumber()

	parsedAny := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			if !parsedAny {
				return fmt.Errorf("%w: empty JSON stream", ErrUnsupportedFormat)
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: decode JSON token: %v", ErrUnsupportedFormat, err)
		}
		parsedAny = true

		switch d := tok.(type) {
		case json.Delim:
			switch d {
			case '[':
				if err := streamJSONArray(dec, onRecord); err != nil {
					return err
				}
			case '{':
				if err := streamJSONObject(dec, onRecord); err != nil {
					return err
				}
			default:
				return fmt.Errorf("%w: unexpected JSON delimiter %q", ErrUnsupportedFormat, d)
			}
		default:
			return fmt.Errorf("%w: expected JSON array or object", ErrUnsupportedFormat)
		}
	}
}

func streamJSONArray(dec *json.Decoder, onRecord func(src fieldSource, geom, ptLat, ptLon string) error) error {
	for dec.More() {
		var obj map[string]any
		if err := dec.Decode(&obj); err != nil {
			return fmt.Errorf("%w: decode JSON element: %v", ErrUnsupportedFormat, err)
		}
		if obj == nil {
			continue
		}
		if err := emitDecodedJSONObject(obj, onRecord); err != nil {
			return err
		}
	}
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("%w: expected closing ']': %v", ErrUnsupportedFormat, err)
	}
	if d, ok := tok.(json.Delim); !ok || d != ']' {
		return fmt.Errorf("%w: expected closing ']', got %v", ErrUnsupportedFormat, tok)
	}
	return nil
}

func streamJSONObject(dec *json.Decoder, onRecord func(src fieldSource, geom, ptLat, ptLon string) error) error {
	foundArray := false
	flatObj := make(map[string]any)

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("%w: decode JSON object key: %v", ErrUnsupportedFormat, err)
		}
		key, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("%w: expected JSON object key string", ErrUnsupportedFormat)
		}

		if isArrayWrapperKey(key) {
			valTok, err := dec.Token()
			if err != nil {
				return fmt.Errorf("%w: decode JSON field %q: %v", ErrUnsupportedFormat, key, err)
			}
			if d, isDelim := valTok.(json.Delim); isDelim && d == '[' {
				foundArray = true
				if err := streamJSONArray(dec, onRecord); err != nil {
					return err
				}
				continue
			}
			if d, isDelim := valTok.(json.Delim); isDelim && d == '{' {
				nestedFound, err := streamNestedWrapperObject(dec, onRecord)
				if err != nil {
					return err
				}
				if nestedFound {
					foundArray = true
				}
				continue
			}
			if !foundArray {
				flatObj[key] = valTok
			}
			continue
		}

		if isNestedContainerKey(key) {
			valTok, err := dec.Token()
			if err != nil {
				return fmt.Errorf("%w: decode JSON field %q: %v", ErrUnsupportedFormat, key, err)
			}
			if d, isDelim := valTok.(json.Delim); isDelim && d == '{' {
				nestedFound, err := streamNestedWrapperObject(dec, onRecord)
				if err != nil {
					return err
				}
				if nestedFound {
					foundArray = true
				}
				continue
			}
			if d, isDelim := valTok.(json.Delim); isDelim && d == '[' {
				foundArray = true
				if err := streamJSONArray(dec, onRecord); err != nil {
					return err
				}
				continue
			}
			if !foundArray {
				flatObj[key] = valTok
			}
			continue
		}

		if foundArray {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return fmt.Errorf("%w: skip JSON field %q: %v", ErrUnsupportedFormat, key, err)
			}
			continue
		}

		var val any
		if err := dec.Decode(&val); err != nil {
			return fmt.Errorf("%w: decode JSON field %q: %v", ErrUnsupportedFormat, key, err)
		}
		flatObj[key] = val
	}

	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("%w: expected closing '}': %v", ErrUnsupportedFormat, err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '}' {
		return fmt.Errorf("%w: expected closing '}', got %v", ErrUnsupportedFormat, tok)
	}

	if !foundArray && len(flatObj) > 0 {
		// Ignore empty wrapper metadata objects if they had no data fields,
		// unless they actually represent a single record or GeoJSON Feature.
		if isEmptyCollectionEnvelope(flatObj) {
			return nil
		}
		return emitDecodedJSONObject(flatObj, onRecord)
	}
	return nil
}

func streamNestedWrapperObject(dec *json.Decoder, onRecord func(src fieldSource, geom, ptLat, ptLon string) error) (bool, error) {
	foundArray := false
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return false, fmt.Errorf("%w: decode nested JSON key: %v", ErrUnsupportedFormat, err)
		}
		key, ok := keyTok.(string)
		if !ok {
			return false, fmt.Errorf("%w: expected nested JSON key string", ErrUnsupportedFormat)
		}
		if isArrayWrapperKey(key) {
			valTok, err := dec.Token()
			if err != nil {
				return false, fmt.Errorf("%w: decode nested JSON field %q: %v", ErrUnsupportedFormat, key, err)
			}
			if d, isDelim := valTok.(json.Delim); isDelim && d == '[' {
				foundArray = true
				if err := streamJSONArray(dec, onRecord); err != nil {
					return false, err
				}
				continue
			}
			// Consume unexpected non-array value inside container.
			if d, isDelim := valTok.(json.Delim); isDelim && d == '{' {
				if _, err := streamNestedWrapperObject(dec, onRecord); err != nil {
					return false, err
				}
			}
			continue
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return false, fmt.Errorf("%w: skip nested JSON field %q: %v", ErrUnsupportedFormat, key, err)
		}
	}
	tok, err := dec.Token()
	if err != nil {
		return false, fmt.Errorf("%w: expected nested closing '}': %v", ErrUnsupportedFormat, err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '}' {
		return false, fmt.Errorf("%w: expected nested closing '}', got %v", ErrUnsupportedFormat, tok)
	}
	return foundArray, nil
}

func isArrayWrapperKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "records", "features", "data", "items", "rows", "results", "autos", "embargos", "areas", "lista":
		return true
	default:
		return false
	}
}

func isNestedContainerKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "result", "payload", "response":
		return true
	default:
		return false
	}
}

func isEmptyCollectionEnvelope(obj map[string]any) bool {
	if typ, ok := obj["type"].(string); ok && strings.EqualFold(typ, "FeatureCollection") {
		return true
	}
	_, hasSuccess := obj["success"]
	_, hasResult := obj["result"]
	return hasSuccess && hasResult && len(obj) <= 3
}

func emitDecodedJSONObject(obj map[string]any, onRecord func(src fieldSource, geom, ptLat, ptLon string) error) error {
	var geomStr, ptLat, ptLon string

	// Handle GeoJSON Feature: { "type": "Feature", "properties": {...}, "geometry": {...} }
	if propsRaw, hasProps := obj["properties"]; hasProps {
		if propsMap, ok := propsRaw.(map[string]any); ok {
			if geomRaw, hasGeom := obj["geometry"]; hasGeom && geomRaw != nil {
				geomStr, ptLat, ptLon = extractGeometryInfo(geomRaw)
			}
			return onRecord(newJSONRecord(propsMap), geomStr, ptLat, ptLon)
		}
	}

	if geomRaw, hasGeom := obj["geometry"]; hasGeom && geomRaw != nil {
		geomStr, ptLat, ptLon = extractGeometryInfo(geomRaw)
	}
	return onRecord(newJSONRecord(obj), geomStr, ptLat, ptLon)
}

func extractGeometryInfo(geomRaw any) (geomJSON, ptLat, ptLon string) {
	b, err := json.Marshal(geomRaw)
	if err != nil {
		return "", "", ""
	}
	geomJSON = string(b)

	m, ok := geomRaw.(map[string]any)
	if !ok {
		return geomJSON, "", ""
	}
	typ, _ := m["type"].(string)
	if !strings.EqualFold(typ, "Point") {
		return geomJSON, "", ""
	}
	coords, ok := m["coordinates"].([]any)
	if !ok || len(coords) < 2 {
		return geomJSON, "", ""
	}
	lonFV, okLon := anyToFieldValue(coords[0])
	latFV, okLat := anyToFieldValue(coords[1])
	if okLon && okLat {
		return geomJSON, latFV.raw, lonFV.raw
	}
	return geomJSON, "", ""
}
