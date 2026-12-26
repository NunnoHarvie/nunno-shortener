package main

import (
	"bytes"
	"compress/gzip"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoolifyProxyBoundary(t *testing.T) {
	a := fixture(t)
	proxy := netip.MustParseAddr("172.18.0.3")
	a.setProxy([]netip.Addr{proxy})
	r := httptest.NewRequest("GET", origin, nil)
	r.RemoteAddr = "172.18.0.3:1234"
	r.Header.Add("X-Forwarded-For", "203.0.113.5")
	r.Header.Add("X-Forwarded-For", "8.8.8.8")
	if a.ip(r).String() != "8.8.8.8" || !strings.Contains(a.proxyStatus(r), "172.18.0.3/32") {
		t.Fatal("unexpected client IP")
	}
	r.RemoteAddr = "172.18.0.4:1234"
	if a.ip(r).String() != "172.18.0.4" {
		t.Fatal("trusted another container")
	}
	r.RemoteAddr = "172.18.0.3:1234"
	for _, bad := range [][]netip.Addr{nil, {proxy, netip.MustParseAddr("10.0.0.1")}, {netip.MustParseAddr("8.8.8.8")}, {netip.MustParseAddr("127.0.0.1")}} {
		a.setProxy([]netip.Addr{proxy})
		if a.setProxy(bad) || a.trusted(proxy) || a.ip(r) != proxy {
			t.Fatal("proxy must fail closed")
		}
	}
}

func TestBadGeoUpdate(t *testing.T) {
	a := fixture(t)
	a.dbip = true
	path := a.geoPath("City")
	if err := os.WriteFile(path, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte("bad MMDB"))
	z.Close()
	if a.installGeo("City", &b) == nil {
		t.Fatal("invalid update accepted")
	}
	if prior, err := os.ReadFile(path); err != nil || string(prior) != "previous" {
		t.Fatal("previous file lost")
	}
}

func TestDBIPLite(t *testing.T) {
	dir := os.Getenv("NUNNO_TEST_DBIP")
	if dir == "" {
		t.Skip("optional official DB-IP downloads")
	}
	a := fixture(t)
	a.dbip = true
	for _, kind := range []string{"City", "ASN"} {
		paths, _ := filepath.Glob(filepath.Join(dir, "dbip-"+strings.ToLower(kind)+"-lite-????-??.mmdb.gz"))
		if len(paths) == 0 {
			t.Fatal(kind)
		}
		f, err := os.Open(paths[len(paths)-1])
		if err != nil {
			t.Fatal(err)
		}
		err = a.installGeo(kind, f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	e := event{IP: netip.MustParseAddr("8.8.8.8")}
	a.enrich(&e)
	if e.Country == "" || e.Country == "Unknown" || e.ASN != "15169" || e.Org == "" {
		t.Fatalf("lookup: %s %s %s", e.Country, e.ASN, e.Org)
	}
	t.Log(a.geoStatus())
}
