package dienmayxanh

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "dienmayxanh" {
		t.Errorf("Scheme = %q, want dienmayxanh", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "dienmayxanh" {
		t.Errorf("Identity.Binary = %q, want dienmayxanh", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"tu-lanh/lg-gn-b352bg", "product", "tu-lanh/lg-gn-b352bg"},
		{"may-giat/samsung-ww90t634dln", "product", "may-giat/samsung-ww90t634dln"},
		{"https://" + Host + "/dieu-hoa/panasonic-cs-pu12xkh", "product", "dieu-hoa/panasonic-cs-pu12xkh"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("product", "tu-lanh/lg-gn-b352bg")
	want := baseURL + "/tu-lanh/lg-gn-b352bg"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "x")
	if err == nil {
		t.Error("expected error for unknown type, got nil")
	}
}

func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	p := &Product{
		Path:  "tu-lanh/lg-gn-b352bg",
		URL:   baseURL + "/tu-lanh/lg-gn-b352bg",
		Name:  "LG Tủ lạnh 350L",
		Price: 15990000,
	}
	u, err := h.Mint(p)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	want := "dienmayxanh://product/tu-lanh/lg-gn-b352bg"
	if u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("dienmayxanh", "may-giat/samsung-ww90t634dln")
	if err != nil || got.String() != "dienmayxanh://product/may-giat/samsung-ww90t634dln" {
		t.Errorf("ResolveOn = (%q, %v)", got.String(), err)
	}
}
