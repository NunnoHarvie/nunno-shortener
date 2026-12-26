package main

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	mm "github.com/oschwald/maxminddb-golang/v2"
)

func periodic(ctx context.Context, interval time.Duration, run func(context.Context)) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			run(ctx)
		}
	}
}

// Docker service discovery is scoped to the attached network. Fail closed
// on ambiguity or DNS failure, including after a proxy replacement.
func (a *app) refreshProxy(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", "coolify-proxy.")
	if err != nil {
		ips = nil
	}
	if !a.setProxy(ips) {
		slog.Warn("Coolify proxy could not be verified")
	}
}

func (a *app) setProxy(ips []netip.Addr) bool {
	if len(ips) != 1 || !ips[0].Unmap().Is4() || !ips[0].Unmap().IsPrivate() {
		a.proxyIP.Store(nil)
		return false
	}
	ip := ips[0].Unmap()
	a.proxyIP.Store(&ip)
	return true
}

// Only the authenticated system page shows the proxy, never the visitor IP.
func (a *app) proxyStatus(r *http.Request) string {
	ip := a.proxyIP.Load()
	if ip == nil {
		return "Belum terverifikasi"
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || peer.Addr().Unmap() != *ip {
		return "Koneksi di luar proxy"
	}
	if !external(a.ip(r)) {
		return "IP publik tidak terdeteksi"
	}
	return ip.String() + "/32 · IP publik terdeteksi"
}

func (a *app) geoPath(kind string) string {
	if a.dbip {
		return filepath.Join(a.dir, "geoip", "dbip-"+strings.ToLower(kind)+"-lite.mmdb")
	}
	return env("GEOIP_"+strings.ToUpper(kind)+"_DB_PATH", filepath.Join(a.dir, "geoip", kind+".mmdb"))
}

func (a *app) geoStatus() (string, string) {
	a.geoMu.RLock()
	defer a.geoMu.RUnlock()
	return geoInfo(a.city), geoInfo(a.asn)
}

func (a *app) refreshGeo(ctx context.Context) {
	month := time.Now().UTC().Format("2006-01")
	for _, kind := range []string{"City", "ASN"} {
		path := a.geoPath(kind)
		// A successful install stamps the file with the release month. Reuse
		// that copy on restarts, including if published late in the prior month.
		if info, err := os.Stat(path); err == nil && info.ModTime().UTC().Format("2006-01") == month {
			a.geoMu.RLock()
			loaded := (kind == "City" && a.city != nil) || (kind == "ASN" && a.asn != nil)
			a.geoMu.RUnlock()
			if loaded {
				continue
			}
		}
		if err := a.fetchGeo(ctx, kind, month); err != nil && ctx.Err() == nil {
			slog.Warn("DB-IP update failed, retaining previous data", "kind", kind, "error", err)
		}
	}
}

func (a *app) fetchGeo(ctx context.Context, kind, month string) error {
	url := "https://download.db-ip.com/free/dbip-" + strings.ToLower(kind) + "-lite-" + month + ".mmdb.gz"
	client := &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("DB-IP HTTP %d", res.StatusCode)
	}
	return a.installGeo(kind, res.Body)
}

func (a *app) installGeo(kind string, body io.Reader) error {
	gz, err := gzip.NewReader(io.LimitReader(body, 160<<20))
	if err != nil {
		return err
	}
	defer gz.Close()
	path := a.geoPath(kind)
	f, err := os.CreateTemp(filepath.Dir(path), ".dbip-*.part")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	const limit = 256 << 20
	n, err := io.Copy(f, io.LimitReader(gz, limit+1))
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n > limit {
		return fmt.Errorf("MMDB exceeds size limit")
	}
	db, err := mm.Open(tmp)
	if err != nil {
		return err
	}
	// Check the schema and decode a known public address before publishing.
	var g geo
	sample := db.Lookup(netip.MustParseAddr("8.8.8.8"))
	if !strings.HasPrefix(db.Metadata.DatabaseType, "DBIP-"+kind+"-Lite") ||
		sample.Decode(&g) != nil || (kind == "City" && g.Country.Code == "") || (kind == "ASN" && g.Number == 0) {
		db.Close()
		return fmt.Errorf("invalid %s database", kind)
	}
	a.geoMu.Lock()
	defer a.geoMu.Unlock()
	dst := &a.city
	if kind == "ASN" {
		dst = &a.asn
	}
	if *dst != nil && db.Metadata.BuildEpoch < (*dst).Metadata.BuildEpoch {
		db.Close()
		return fmt.Errorf("older %s database", kind)
	}
	if err = os.Rename(tmp, path); err != nil {
		db.Close()
		return err
	}
	if *dst != nil {
		(*dst).Close()
	}
	*dst = db
	slog.Info("DB-IP ready", "database", geoInfo(db))
	return nil
}
