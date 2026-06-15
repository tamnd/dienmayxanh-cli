package dienmayxanh

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestClient(srv *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 0
	return NewClientWithConfig(cfg)
}

func sampleProductPageHTML(name, brand, model string, price float64, warrantyMo int, withInstall bool) string {
	ld, _ := json.Marshal(map[string]any{
		"@type":       "Product",
		"name":        name,
		"description": "Quality appliance",
		"brand":       map[string]string{"name": brand},
		"model":       model,
		"offers": map[string]any{
			"price":     "15990000",
			"highPrice": "18000000",
		},
		"aggregateRating": map[string]string{
			"ratingValue": "4.6",
			"reviewCount": "890",
		},
	})
	installText := ""
	if withInstall {
		installText = `<div class="service">Dịch vụ lắp đặt</div>`
	}
	warrantyText := ""
	if warrantyMo > 0 {
		warrantyText = `<div>Bảo hành 24 tháng</div>`
	}
	energyText := `<span class="energy">5 sao</span>`
	return `<!DOCTYPE html><html><head>
<script type="application/ld+json">` + string(ld) + `</script>
</head><body>` + installText + warrantyText + energyText + `</body></html>`
}

func sampleListingHTML(n int, category string) string {
	var sb strings.Builder
	sb.WriteString(`<!DOCTYPE html><html><body><ul>`)
	for i := 0; i < n; i++ {
		sb.WriteString(`<li><a href="/` + category + `/product-`)
		sb.WriteString(string(rune('a' + i)))
		sb.WriteString(`-model">Product</a></li>`)
	}
	sb.WriteString(`</ul></body></html>`)
	return sb.String()
}

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want ok", body)
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := NewClientWithConfig(cfg)

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestGetProduct(t *testing.T) {
	html := sampleProductPageHTML("LG Tủ lạnh 350L", "LG", "GN-B352BG", 15990000, 24, true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	p, err := c.GetProduct(context.Background(), "tu-lanh/lg-gn-b352bg")
	if err != nil {
		t.Fatal(err)
	}
	if p.Path != "tu-lanh/lg-gn-b352bg" {
		t.Errorf("Path = %q", p.Path)
	}
	if p.Name != "LG Tủ lạnh 350L" {
		t.Errorf("Name = %q", p.Name)
	}
	if p.Brand != "LG" {
		t.Errorf("Brand = %q", p.Brand)
	}
	if p.Model != "GN-B352BG" {
		t.Errorf("Model = %q, want GN-B352BG", p.Model)
	}
	if p.Rating != 4.6 {
		t.Errorf("Rating = %v, want 4.6", p.Rating)
	}
	if p.ReviewCount != 890 {
		t.Errorf("ReviewCount = %d, want 890", p.ReviewCount)
	}
	if p.EnergyRating != "5 sao" {
		t.Errorf("EnergyRating = %q, want 5 sao", p.EnergyRating)
	}
	if p.WarrantyMonths != 24 {
		t.Errorf("WarrantyMonths = %d, want 24", p.WarrantyMonths)
	}
	if !p.InstallAvailable {
		t.Error("InstallAvailable = false, want true")
	}
}

func TestListProducts(t *testing.T) {
	html := sampleListingHTML(4, "tu-lanh")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	products, err := c.ListProducts(context.Background(), "tu-lanh", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 4 {
		t.Fatalf("got %d products, want 4", len(products))
	}
	if !strings.HasPrefix(products[0].Path, "tu-lanh/") {
		t.Errorf("products[0].Path = %q, want tu-lanh/... prefix", products[0].Path)
	}
}

func TestListProductsLimit(t *testing.T) {
	html := sampleListingHTML(8, "may-giat")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	products, err := c.ListProducts(context.Background(), "may-giat", 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 3 {
		t.Errorf("got %d products, want 3 (limit)", len(products))
	}
}

func TestListProductsDeduplicates(t *testing.T) {
	html := `<html><body>
<a href="/tu-lanh/lg-gn-b352bg">LG</a>
<a href="/tu-lanh/lg-gn-b352bg">LG duplicate</a>
<a href="/tu-lanh/samsung-rt38k5052s8">Samsung</a>
</body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	products, err := c.ListProducts(context.Background(), "tu-lanh", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 2 {
		t.Errorf("got %d products after dedup, want 2", len(products))
	}
}

func TestExtractPath(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://www.dienmayxanh.com/tu-lanh/lg-gn-b352bg", "tu-lanh/lg-gn-b352bg"},
		{"https://www.dienmayxanh.com/may-giat/samsung-ww90t634dln", "may-giat/samsung-ww90t634dln"},
		{"tu-lanh/lg-gn-b352bg", "tu-lanh/lg-gn-b352bg"},
		{"", ""},
	}
	for _, tc := range cases {
		got := extractPath(tc.in)
		if got != tc.want {
			t.Errorf("extractPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseProductPageNoJSONLD(t *testing.T) {
	html := `<html><body><h1>No JSON-LD</h1></body></html>`
	p := parseProductPage([]byte(html), "tu-lanh/some-fridge", baseURL)
	if p != nil {
		t.Errorf("expected nil for page without JSON-LD, got %+v", p)
	}
}
