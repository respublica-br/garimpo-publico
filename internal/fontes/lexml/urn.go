package lexml

import (
	"fmt"
	"strings"
)

// ParseURN parses a LexML URN (for example, "urn:lex:br:federal:lei:2021-04-01;14133")
// into its country, jurisdiction/sphere, authority, document type, date, and number.
func ParseURN(raw string) (URN, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return URN{}, fmt.Errorf("%w: empty URN", ErrInvalidURN)
	}

	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "urn:lex:") {
		return URN{}, fmt.Errorf("%w: %q must start with \"urn:lex:\"", ErrInvalidURN, raw)
	}

	rest := lower[len("urn:lex:"):]
	parts := strings.Split(rest, ":")
	if len(parts) != 4 {
		return URN{}, fmt.Errorf("%w: %q must have 4 segments after urn:lex:", ErrInvalidURN, raw)
	}

	jurisdiction := strings.TrimSpace(parts[0])
	authority := strings.TrimSpace(parts[1])
	docType := strings.TrimSpace(parts[2])
	descriptor := strings.TrimSpace(parts[3])

	if jurisdiction == "" || authority == "" || docType == "" || descriptor == "" {
		return URN{}, fmt.Errorf("%w: %q has empty segment", ErrInvalidURN, raw)
	}

	country, state, municipality, ok := parseJurisdiction(jurisdiction)
	if !ok {
		return URN{}, fmt.Errorf("%w: invalid jurisdiction %q in %q", ErrInvalidURN, jurisdiction, raw)
	}

	date, number, version, component, ok := parseDescriptor(descriptor)
	if !ok {
		return URN{}, fmt.Errorf("%w: invalid descriptor %q in %q", ErrInvalidURN, descriptor, raw)
	}

	return URN{
		Raw:          trimmed,
		Country:      country,
		State:        state,
		Municipality: municipality,
		Jurisdiction: jurisdiction,
		Sphere:       inferSphere(state, municipality, authority),
		Authority:    authority,
		DocumentType: docType,
		Date:         date,
		Number:       number,
		Version:      version,
		Component:    component,
	}, nil
}

// String formats the URN back into canonical urn:lex:... notation.
func (u URN) String() string {
	jurisdiction := u.Jurisdiction
	if jurisdiction == "" {
		parts := make([]string, 0, 3)
		if u.Country != "" {
			parts = append(parts, u.Country)
		}
		if u.State != "" {
			parts = append(parts, u.State)
		}
		if u.Municipality != "" {
			parts = append(parts, u.Municipality)
		}
		jurisdiction = strings.Join(parts, ";")
	}

	descriptor := u.Date
	if u.Number != "" {
		descriptor += ";" + u.Number
	}
	if u.Version != "" {
		descriptor += "@" + u.Version
	}
	if u.Component != "" {
		descriptor += "~" + u.Component
	}
	return fmt.Sprintf("urn:lex:%s:%s:%s:%s", jurisdiction, u.Authority, u.DocumentType, descriptor)
}

func parseJurisdiction(jurisdiction string) (country, state, municipality string, ok bool) {
	locParts := strings.Split(jurisdiction, ";")
	for _, p := range locParts {
		if strings.TrimSpace(p) == "" {
			return "", "", "", false
		}
	}
	if len(locParts) > 3 {
		return "", "", "", false
	}
	country = locParts[0]
	if len(locParts) >= 2 {
		state = locParts[1]
	}
	if len(locParts) == 3 {
		municipality = locParts[2]
	}
	return country, state, municipality, true
}

func parseDescriptor(descriptor string) (date, number, version, component string, ok bool) {
	core := descriptor
	if idx := strings.IndexByte(core, '~'); idx >= 0 {
		component = core[idx+1:]
		core = core[:idx]
		if component == "" {
			return "", "", "", "", false
		}
	}
	if idx := strings.IndexByte(core, '@'); idx >= 0 {
		version = core[idx+1:]
		core = core[:idx]
		if version == "" {
			return "", "", "", "", false
		}
	}
	if core == "" {
		return "", "", "", "", false
	}

	if idx := strings.IndexByte(core, ';'); idx >= 0 {
		date = core[:idx]
		number = core[idx+1:]
		if date == "" || number == "" {
			return "", "", "", "", false
		}
		return date, number, version, component, true
	}

	return core, "", version, component, true
}

func inferSphere(state, municipality, authority string) string {
	switch {
	case authority == "municipal" || strings.HasPrefix(authority, "municipal;") || municipality != "":
		return "municipal"
	case authority == "distrital" || strings.HasPrefix(authority, "distrital;"):
		return "distrital"
	case authority == "estadual" || strings.HasPrefix(authority, "estadual;") || state != "":
		if state == "distrito.federal" && (authority == "" || authority == "distrital" || strings.HasPrefix(authority, "distrital;")) {
			return "distrital"
		}
		return "estadual"
	case authority == "federal" || strings.HasPrefix(authority, "federal;") || (state == "" && municipality == ""):
		return "federal"
	default:
		return ""
	}
}
