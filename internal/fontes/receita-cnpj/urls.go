package receitacnpj

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the base URL for RFB CNPJ monthly open data directories.
	DefaultBaseURL = "https://arquivos.receitafederal.gov.br/dados/cnpj/dados_abertos_cnpj"

	// DefaultMinhaReceitaBaseURL is the base URL for optional point-lookup queries.
	DefaultMinhaReceitaBaseURL = "https://minhareceita.org"

	// DataLicense documents the license status of RFB CNPJ open data.
	// Receita Federal does not declare an explicit license on these files.
	DataLicense = "Não declarada"

	// DataFrequency is the publication cadence of RFB CNPJ open data snapshots.
	DataFrequency = "monthly"

	// ShardCount is the number of shards (0..9) for partitioned RFB tables
	// (Empresas, Estabelecimentos, Socios).
	ShardCount = 10
)

var (
	snapshotRegexp = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
	hrefRegexp     = regexp.MustCompile(`(?i)href\s*=\s*["']([^"']+)["']`)
)

// ParseSnapshot validates and normalizes a monthly snapshot identifier in YYYY-MM format.
func ParseSnapshot(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !snapshotRegexp.MatchString(trimmed) {
		return "", fmt.Errorf("%w: %q", ErrInvalidSnapshot, raw)
	}
	if _, err := time.Parse("2006-01", trimmed); err != nil {
		return "", fmt.Errorf("%w: %q", ErrInvalidSnapshot, raw)
	}
	return trimmed, nil
}

func snapshotYear(snapshot string) (int, error) {
	clean, err := ParseSnapshot(snapshot)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(clean[:4])
}

func validateShard(shard int) error {
	if shard < 0 || shard >= ShardCount {
		return fmt.Errorf("%w: %d", ErrInvalidShard, shard)
	}
	return nil
}

func validateDominioKind(kind DominioKind) error {
	switch kind {
	case DominioCNAE, DominioMunicipio, DominioNatureza, DominioQualificacao, DominioPais, DominioMotivo:
		return nil
	default:
		return fmt.Errorf("%w: %q", ErrInvalidDominio, kind)
	}
}

// SnapshotsIndexURL returns the directory index URL listing monthly snapshots.
func (c *Client) SnapshotsIndexURL() string {
	return strings.TrimRight(c.baseURL, "/") + "/"
}

// SnapshotsIndexURL returns the default RFB directory index URL listing monthly snapshots.
func SnapshotsIndexURL() string {
	return DefaultBaseURL + "/"
}

// SnapshotBaseURL returns the base directory URL for a monthly snapshot (YYYY-MM).
func (c *Client) SnapshotBaseURL(snapshot string) (string, error) {
	return snapshotBaseURL(c.baseURL, snapshot)
}

// SnapshotBaseURL returns the default RFB directory URL for a monthly snapshot (YYYY-MM).
func SnapshotBaseURL(snapshot string) (string, error) {
	return snapshotBaseURL(DefaultBaseURL, snapshot)
}

func snapshotBaseURL(base, snapshot string) (string, error) {
	clean, err := ParseSnapshot(snapshot)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(base, "/") + "/" + clean, nil
}

// EmpresasURL returns the URL for Empresas{shard}.zip in the given monthly snapshot.
func (c *Client) EmpresasURL(snapshot string, shard int) (string, error) {
	return shardArchiveURL(c.baseURL, snapshot, "Empresas", shard)
}

// EmpresasURL returns the default RFB URL for Empresas{shard}.zip in the given monthly snapshot.
func EmpresasURL(snapshot string, shard int) (string, error) {
	return shardArchiveURL(DefaultBaseURL, snapshot, "Empresas", shard)
}

// EstabelecimentosURL returns the URL for Estabelecimentos{shard}.zip in the given monthly snapshot.
func (c *Client) EstabelecimentosURL(snapshot string, shard int) (string, error) {
	return shardArchiveURL(c.baseURL, snapshot, "Estabelecimentos", shard)
}

// EstabelecimentosURL returns the default RFB URL for Estabelecimentos{shard}.zip in the given monthly snapshot.
func EstabelecimentosURL(snapshot string, shard int) (string, error) {
	return shardArchiveURL(DefaultBaseURL, snapshot, "Estabelecimentos", shard)
}

// SociosURL returns the URL for Socios{shard}.zip in the given monthly snapshot.
func (c *Client) SociosURL(snapshot string, shard int) (string, error) {
	return shardArchiveURL(c.baseURL, snapshot, "Socios", shard)
}

// SociosURL returns the default RFB URL for Socios{shard}.zip in the given monthly snapshot.
func SociosURL(snapshot string, shard int) (string, error) {
	return shardArchiveURL(DefaultBaseURL, snapshot, "Socios", shard)
}

func shardArchiveURL(base, snapshot, prefix string, shard int) (string, error) {
	if err := validateShard(shard); err != nil {
		return "", err
	}
	snapBase, err := snapshotBaseURL(base, snapshot)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s%d.zip", snapBase, prefix, shard), nil
}

// SimplesURL returns the URL for Simples.zip in the given monthly snapshot.
func (c *Client) SimplesURL(snapshot string) (string, error) {
	return simplesURL(c.baseURL, snapshot)
}

// SimplesURL returns the default RFB URL for Simples.zip in the given monthly snapshot.
func SimplesURL(snapshot string) (string, error) {
	return simplesURL(DefaultBaseURL, snapshot)
}

func simplesURL(base, snapshot string) (string, error) {
	snapBase, err := snapshotBaseURL(base, snapshot)
	if err != nil {
		return "", err
	}
	return snapBase + "/Simples.zip", nil
}

// DominioURL returns the URL for the given domain table ZIP in the given monthly snapshot.
func (c *Client) DominioURL(snapshot string, kind DominioKind) (string, error) {
	return dominioURL(c.baseURL, snapshot, kind)
}

// DominioURL returns the default RFB URL for the given domain table ZIP in the given monthly snapshot.
func DominioURL(snapshot string, kind DominioKind) (string, error) {
	return dominioURL(DefaultBaseURL, snapshot, kind)
}

func dominioURL(base, snapshot string, kind DominioKind) (string, error) {
	if err := validateDominioKind(kind); err != nil {
		return "", err
	}
	snapBase, err := snapshotBaseURL(base, snapshot)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s.zip", snapBase, kind), nil
}

// MinhaReceitaURL returns the point-lookup URL for a normalized CNPJ string.
func (c *Client) MinhaReceitaURL(cnpj string) string {
	return minhaReceitaURL(c.minhaReceitaBaseURL, cnpj)
}

// MinhaReceitaURL returns the default Minha Receita point-lookup URL for a CNPJ string.
func MinhaReceitaURL(cnpj string) string {
	return minhaReceitaURL(DefaultMinhaReceitaBaseURL, cnpj)
}

func minhaReceitaURL(base, cnpj string) string {
	return strings.TrimRight(base, "/") + "/" + strings.TrimSpace(cnpj)
}

// DiscoverSnapshots fetches the RFB directory index and returns available monthly
// snapshot identifiers (YYYY-MM) sorted chronologically ascending.
func (c *Client) DiscoverSnapshots(ctx context.Context) ([]string, error) {
	if c == nil || c.httpClient == nil {
		return nil, ErrNilClient
	}
	indexURL := c.SnapshotsIndexURL()
	resp, err := c.httpClient.Get(ctx, indexURL, coleta.FetchOptions{
		License:   DataLicense,
		Frequency: DataFrequency,
	})
	if err != nil {
		if coleta.IsNotFound(err) {
			return nil, fmt.Errorf("%w: %s", ErrPackageUnavailable, indexURL)
		}
		return nil, err
	}

	snapshots := extractSnapshotsFromHTML(resp.Body)
	if len(snapshots) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrNoSnapshots, indexURL)
	}
	return snapshots, nil
}

// LatestSnapshot discovers available monthly snapshots and returns the most recent YYYY-MM.
func (c *Client) LatestSnapshot(ctx context.Context) (string, error) {
	snapshots, err := c.DiscoverSnapshots(ctx)
	if err != nil {
		return "", err
	}
	return snapshots[len(snapshots)-1], nil
}

func extractSnapshotsFromHTML(body []byte) []string {
	matches := hrefRegexp.FindAllSubmatch(body, -1)
	seen := make(map[string]struct{}, len(matches))
	snapshots := make([]string, 0, len(matches))

	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		href := strings.TrimSpace(string(m[1]))
		if idx := strings.IndexAny(href, "?#"); idx >= 0 {
			href = href[:idx]
		}
		href = strings.TrimRight(href, "/")
		if href == "" {
			continue
		}
		base := path.Base(href)
		snap, err := ParseSnapshot(base)
		if err != nil {
			continue
		}
		if _, exists := seen[snap]; exists {
			continue
		}
		seen[snap] = struct{}{}
		snapshots = append(snapshots, snap)
	}

	sort.Strings(snapshots)
	return snapshots
}
