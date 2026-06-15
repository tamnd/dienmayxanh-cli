// Package dienmayxanh is the library behind the dienmayxanh command line:
// the HTTP client, HTML scraping, and typed data models for Điện Máy Xanh
// (dienmayxanh.com), Vietnam's #1 home appliances retail chain (MWG).
//
// Product detail pages embed JSON-LD Product schema. Category listing pages
// use ?p=N pagination. Product URLs follow the pattern:
// https://www.dienmayxanh.com/{category}/{product-slug}.
package dienmayxanh

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Host is the canonical site hostname.
const Host = "www.dienmayxanh.com"

// baseURL is the site root.
const baseURL = "https://www.dienmayxanh.com"

// DefaultUserAgent mimics a real browser.
const DefaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36"

// Config holds the tunable knobs for the HTTP client.
type Config struct {
	BaseURL   string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
	UserAgent string
}

// DefaultConfig returns sensible production defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   baseURL,
		Rate:      3 * time.Second,
		Retries:   3,
		Timeout:   30 * time.Second,
		UserAgent: DefaultUserAgent,
	}
}

// Client talks to the Điện Máy Xanh website over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client from DefaultConfig.
func NewClient() *Client { return NewClientWithConfig(DefaultConfig()) }

// NewClientWithConfig returns a Client built from cfg.
func NewClientWithConfig(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

// Get fetches rawURL and returns the body bytes, pacing and retrying on transient errors.
func (c *Client) Get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/json,*/*")
	req.Header.Set("Referer", baseURL+"/")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	return b, err != nil, err
}

func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// --- wire JSON-LD types ---

type wireJSONLD struct {
	Type    string           `json:"@type"`
	Name    string           `json:"name"`
	Desc    string           `json:"description"`
	Brand   wireJSONLDBrand  `json:"brand"`
	Model   string           `json:"model"`
	Offers  wireJSONLDOffer  `json:"offers"`
	Rating  wireJSONLDRating `json:"aggregateRating"`
}

type wireJSONLDBrand struct {
	Name string `json:"name"`
}

type wireJSONLDOffer struct {
	Price         string `json:"price"`
	HighPrice     string `json:"highPrice"`
	Availability  string `json:"availability"`
}

type wireJSONLDRating struct {
	Value       string `json:"ratingValue"`
	ReviewCount string `json:"reviewCount"`
}

// --- public types ---

// Product is one Điện Máy Xanh product.
type Product struct {
	// Path is "{category-slug}/{product-slug}" — the canonical ID.
	Path                string  `json:"path"                         kit:"id" table:"path"`
	Name                string  `json:"name"                                  table:"name"`
	URL                 string  `json:"url,omitempty"                         table:"url,url"`
	Price               float64 `json:"price"                                 table:"price"`
	OldPrice            float64 `json:"old_price,omitempty"                   table:"old_price"`
	Brand               string  `json:"brand,omitempty"                       table:"brand"`
	Model               string  `json:"model,omitempty"                       table:"model"`
	Description         string  `json:"description,omitempty"                 table:"-"`
	EnergyRating        string  `json:"energy_rating,omitempty"               table:"energy"`
	WarrantyMonths      int     `json:"warranty_months,omitempty"             table:"warranty_mo"`
	InstallAvailable    bool    `json:"installation_available,omitempty"      table:"install"`
	DeliveryExpress     bool    `json:"delivery_express,omitempty"            table:"express"`
	Rating              float64 `json:"rating,omitempty"                      table:"rating"`
	ReviewCount         int     `json:"review_count,omitempty"                table:"reviews"`
	FetchedAt           string  `json:"fetched_at,omitempty"                  table:"fetched_at"`
}

// --- regexps ---

var jsonLdRE = regexp.MustCompile(`(?is)<script[^>]+type="application/ld\+json"[^>]*>([\s\S]*?)</script>`)
var warrantyRE = regexp.MustCompile(`(?i)(\d+)\s*tháng`)
var energyStarRE = regexp.MustCompile(`(\d+)\s*sao`)

// productLinkRE finds product links in category listing HTML.
// DMX pattern: /{category}/{slug}
var productLinkRE = regexp.MustCompile(`href="(?:https://www\.dienmayxanh\.com)?/([a-z0-9-]+/[a-z0-9][a-z0-9-]+)"`)

// --- client methods ---

// GetProduct fetches a product detail page by its two-segment path.
func (c *Client) GetProduct(ctx context.Context, path string) (*Product, error) {
	base := c.cfg.BaseURL
	if base == "" {
		base = baseURL
	}
	path = strings.Trim(path, "/")
	pageURL := base + "/" + path
	body, err := c.Get(ctx, pageURL)
	if err != nil {
		return nil, fmt.Errorf("product %s: %w", path, err)
	}
	p := parseProductPage(body, path, base)
	if p == nil {
		return &Product{Path: path, URL: pageURL, FetchedAt: time.Now().UTC().Format(time.RFC3339)}, nil
	}
	return p, nil
}

// ListProducts fetches product links from a category listing page.
func (c *Client) ListProducts(ctx context.Context, categorySlug string, page, limit int) ([]*Product, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	base := c.cfg.BaseURL
	if base == "" {
		base = baseURL
	}
	pageURL := base + "/" + categorySlug + "?p=" + strconv.Itoa(page)
	body, err := c.Get(ctx, pageURL)
	if err != nil {
		return nil, fmt.Errorf("category %s: %w", categorySlug, err)
	}
	return parseListingPage(body, categorySlug, limit, base), nil
}

// --- parsers ---

func parseProductPage(body []byte, path, base string) *Product {
	html := string(body)
	now := time.Now().UTC().Format(time.RFC3339)

	for _, m := range jsonLdRE.FindAllStringSubmatch(html, -1) {
		if len(m) < 2 {
			continue
		}
		var ld wireJSONLD
		if err := json.Unmarshal([]byte(m[1]), &ld); err != nil {
			continue
		}
		if ld.Type != "Product" {
			continue
		}
		price, _ := strconv.ParseFloat(strings.ReplaceAll(ld.Offers.Price, ",", ""), 64)
		oldPrice, _ := strconv.ParseFloat(strings.ReplaceAll(ld.Offers.HighPrice, ",", ""), 64)
		rating, _ := strconv.ParseFloat(ld.Rating.Value, 64)
		reviewCount, _ := strconv.Atoi(ld.Rating.ReviewCount)

		warrantyMonths := 0
		if wm := warrantyRE.FindStringSubmatch(html); len(wm) >= 2 {
			warrantyMonths, _ = strconv.Atoi(wm[1])
		}

		energyRating := ""
		if em := energyStarRE.FindStringSubmatch(html); len(em) >= 2 {
			energyRating = em[1] + " sao"
		}

		installAvail := strings.Contains(html, "Dịch vụ lắp đặt") || strings.Contains(html, "lap-dat")
		exprDelivery := strings.Contains(html, "Giao siêu tốc") || strings.Contains(html, "Giao trong ngày")

		return &Product{
			Path:             path,
			Name:             ld.Name,
			URL:              base + "/" + path,
			Price:            price,
			OldPrice:         oldPrice,
			Brand:            ld.Brand.Name,
			Model:            ld.Model,
			Description:      ld.Desc,
			EnergyRating:     energyRating,
			WarrantyMonths:   warrantyMonths,
			InstallAvailable: installAvail,
			DeliveryExpress:  exprDelivery,
			Rating:           rating,
			ReviewCount:      reviewCount,
			FetchedAt:        now,
		}
	}
	return nil
}

func parseListingPage(body []byte, categorySlug string, limit int, base string) []*Product {
	html := string(body)
	matches := productLinkRE.FindAllStringSubmatch(html, -1)
	seen := map[string]bool{}
	var out []*Product

	for _, m := range matches {
		if len(out) >= limit {
			break
		}
		if len(m) < 2 {
			continue
		}
		path := m[1]
		// Only keep paths that start with the requested category.
		if !strings.HasPrefix(path, categorySlug+"/") {
			continue
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, &Product{
			Path:      path,
			URL:       base + "/" + path,
			FetchedAt: time.Now().UTC().Format(time.RFC3339),
		})
	}
	return out
}

// extractPath extracts the two-segment path from a DMX product URL.
func extractPath(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if idx := strings.Index(rawURL, "dienmayxanh.com/"); idx >= 0 {
		rawURL = rawURL[idx+len("dienmayxanh.com/"):]
	}
	if i := strings.Index(rawURL, "?"); i >= 0 {
		rawURL = rawURL[:i]
	}
	rawURL = strings.Trim(rawURL, "/")
	return rawURL
}
