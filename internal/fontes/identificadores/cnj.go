package identificadores

import (
	"strings"

	"git.sr.ht/~paemuri/brdoc/v5"
)

// CNJ represents a validated, normalized 20-digit CNJ unique judicial process
// number (NNNNNNNDDAAAAJTROOOO) per Res. CNJ 65/2008.
type CNJ string

// ParseCNJ validates and normalizes a 20-digit CNJ process number (formatted as
// "NNNNNNN-DD.AAAA.J.TR.OOOO" or unformatted 20 digits), delegating Res. CNJ
// 65/2008 court-table and mod-97 validation to brdoc.IsCNJ.
func ParseCNJ(raw string) (CNJ, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrEmpty
	}

	if !brdoc.IsCNJ(trimmed) {
		return "", ErrInvalidCNJ
	}

	return CNJ(stripPunctuation(trimmed)), nil
}

// String returns the normalized 20-digit CNJ number without punctuation.
func (c CNJ) String() string {
	return string(c)
}

// IsZero reports whether the CNJ number is empty.
func (c CNJ) IsZero() bool {
	return c == ""
}

// Formatted returns the CNJ number formatted as "NNNNNNN-DD.AAAA.J.TR.OOOO".
func (c CNJ) Formatted() string {
	if len(c) != 20 {
		return string(c)
	}
	s := string(c)
	return s[:7] + "-" + s[7:9] + "." + s[9:13] + "." + s[13:14] + "." + s[14:16] + "." + s[16:20]
}

// Sequential returns the 7-digit sequential process number (NNNNNNN).
func (c CNJ) Sequential() string {
	if len(c) != 20 {
		return ""
	}
	return string(c[:7])
}

// CheckDigits returns the 2 check digits (DD).
func (c CNJ) CheckDigits() string {
	if len(c) != 20 {
		return ""
	}
	return string(c[7:9])
}

// Year returns the 4-digit filing year (AAAA).
func (c CNJ) Year() string {
	if len(c) != 20 {
		return ""
	}
	return string(c[9:13])
}

// Segment returns the 1-digit judiciary segment code (J).
func (c CNJ) Segment() string {
	if len(c) != 20 {
		return ""
	}
	return string(c[13:14])
}

// Court returns the 2-digit court code (TR).
func (c CNJ) Court() string {
	if len(c) != 20 {
		return ""
	}
	return string(c[14:16])
}

// Origin returns the 4-digit origin unit code (OOOO).
func (c CNJ) Origin() string {
	if len(c) != 20 {
		return ""
	}
	return string(c[16:20])
}
