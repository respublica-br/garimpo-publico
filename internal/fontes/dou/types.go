// Package dou provides a streaming parser and INLABS client for daily
// Diário Oficial da União (DOU) XML publications and ZIP archives.
package dou

import (
	"errors"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Section identifies a Diário Oficial da União (DOU) section.
type Section string

const (
	// SectionDO1 is DOU Seção 1 (laws, decrees, normative acts).
	SectionDO1 Section = "DO1"
	// SectionDO2 is DOU Seção 2 (personnel appointments and dismissals).
	SectionDO2 Section = "DO2"
	// SectionDO3 is DOU Seção 3 (contracts, tenders, public notices).
	SectionDO3 Section = "DO3"
	// SectionDO1E is DOU Seção 1 Edição Extra.
	SectionDO1E Section = "DO1E"
	// SectionDO2E is DOU Seção 2 Edição Extra.
	SectionDO2E Section = "DO2E"
	// SectionDO3E is DOU Seção 3 Edição Extra.
	SectionDO3E Section = "DO3E"
)

var (
	// ErrInvalidSection indicates an unsupported or empty DOU section.
	ErrInvalidSection = errors.New("dou: invalid section")

	// ErrInvalidDate indicates an empty or unparseable publication date.
	ErrInvalidDate = errors.New("dou: invalid date")

	// ErrInvalidZIP indicates a corrupted or unreadable ZIP archive.
	ErrInvalidZIP = errors.New("dou: invalid ZIP archive")

	// ErrUnexpectedHTML indicates an HTML payload was returned instead of XML or ZIP
	// (common when INLABS redirects unauthenticated requests to its login page).
	ErrUnexpectedHTML = errors.New("dou: unexpected HTML payload")

	// ErrNilCallback indicates a nil streaming callback function was supplied.
	ErrNilCallback = errors.New("dou: callback function must not be nil")

	// ErrNilReader indicates a nil reader was supplied.
	ErrNilReader = errors.New("dou: reader must not be nil")
)

// ValidateSection normalizes and validates a DOU section code.
func ValidateSection(s Section) (Section, error) {
	norm := Section(strings.ToUpper(strings.TrimSpace(string(s))))
	switch norm {
	case SectionDO1, SectionDO2, SectionDO3, SectionDO1E, SectionDO2E, SectionDO3E:
		return norm, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidSection, s)
	}
}

// Article represents a single official publication item parsed from a DOU XML.
type Article struct {
	ID         string   `json:"id,omitempty"`
	IDOficio   string   `json:"idOficio,omitempty"`
	IDMateria  string   `json:"idMateria,omitempty"`
	Section    Section  `json:"section,omitempty"`
	PubDate    string   `json:"pubDate,omitempty"`
	Edition    string   `json:"edition,omitempty"`
	Page       string   `json:"page,omitempty"`
	PDFPage    string   `json:"pdfPage,omitempty"`
	Organ      string   `json:"organ,omitempty"`
	ActType    string   `json:"actType,omitempty"`
	Identifica string   `json:"identifica,omitempty"`
	ActDate    string   `json:"actDate,omitempty"`
	Ementa     string   `json:"ementa,omitempty"`
	Title      string   `json:"title,omitempty"`
	Subtitle   string   `json:"subtitle,omitempty"`
	BodyHTML   string   `json:"bodyHtml,omitempty"`
	BodyText   string   `json:"bodyText,omitempty"`
	CNPJs      []string `json:"cnpjs,omitempty"`
	SourceFile string   `json:"sourceFile,omitempty"`
	SourceURL  string   `json:"sourceUrl,omitempty"`
}

// FetchOptions configures a daily DOU ZIP download and stream via Client.FetchZIP.
type FetchOptions struct {
	// Date is the publication date (YYYY-MM-DD, DD/MM/YYYY, or YYYYMMDD).
	Date string

	// Section is the DOU section (DO1, DO2, or DO3; plus DO1E/DO2E/DO3E).
	Section Section

	// CacheDays overrides cache freshness in days (0 uses conditional revalidation).
	CacheDays int

	// Headers passes optional per-request HTTP headers (e.g. Cookie for INLABS).
	Headers map[string]string
}

// FetchMeta summarizes provenance and streaming metrics for a fetched DOU ZIP.
type FetchMeta struct {
	Date         string          `json:"date"`
	Section      Section         `json:"section"`
	SourceURL    string          `json:"sourceUrl"`
	ArticleCount int             `json:"articleCount"`
	Manifest     coleta.Manifest `json:"manifest"`
}
