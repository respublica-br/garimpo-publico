package coleta

import (
	"net/http"
	"time"
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithCacheDir sets the directory used to store cached payloads and manifests.
func WithCacheDir(dir string) Option {
	return func(c *Client) {
		c.cacheDir = dir
	}
}

// WithHTTPClient sets a custom *http.Client for outbound requests.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithUserAgent sets the User-Agent header sent on outbound requests.
func WithUserAgent(ua string) Option {
	return func(c *Client) {
		c.userAgent = ua
	}
}

// WithOffline enables or disables offline mode, serving only from the local cache.
func WithOffline(offline bool) Option {
	return func(c *Client) {
		c.offline = offline
	}
}

// WithReuseCache enables or disables reusing any valid cached entry regardless of CacheDays.
func WithReuseCache(reuse bool) Option {
	return func(c *Client) {
		c.reuseCache = reuse
	}
}

// WithReviewHistory forces revalidation of historical cached entries even when CacheDays > 0.
func WithReviewHistory(review bool) Option {
	return func(c *Client) {
		c.reviewHistory = review
	}
}

// WithRateLimit configures token-bucket rate limiting (requests per second and burst).
// Non-positive rps disables rate limiting.
func WithRateLimit(rps float64, burst int) Option {
	return func(c *Client) {
		c.rateRPS = rps
		c.rateBurst = burst
	}
}

// WithMaxAttempts sets the maximum number of attempts for transient errors.
func WithMaxAttempts(n int) Option {
	return func(c *Client) {
		if n > 0 {
			c.maxAttempts = n
		}
	}
}

// WithBaseDelay sets the initial exponential backoff delay between retries.
func WithBaseDelay(d time.Duration) Option {
	return func(c *Client) {
		if d >= 0 {
			c.baseDelay = d
		}
	}
}

// WithMaxDelay sets the maximum backoff delay between retries.
func WithMaxDelay(d time.Duration) Option {
	return func(c *Client) {
		if d >= 0 {
			c.maxDelay = d
		}
	}
}

// WithLicense sets the default license recorded in manifests when FetchOptions.License is empty.
func WithLicense(license string) Option {
	return func(c *Client) {
		c.defaultLicense = license
	}
}

// WithFrequency sets the default update frequency recorded in manifests when FetchOptions.Frequency is empty.
func WithFrequency(frequency string) Option {
	return func(c *Client) {
		c.defaultFrequency = frequency
	}
}

// WithClock overrides the clock function used for timestamps and cache freshness checks.
func WithClock(now func() time.Time) Option {
	return func(c *Client) {
		if now != nil {
			c.now = now
		}
	}
}
