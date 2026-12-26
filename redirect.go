package main

import (
	"database/sql"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

var static, _ = fs.Sub(files, "web")
var assets = http.StripPrefix("/assets/", http.FileServerFS(static))

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.requests.Add(1)
	defer func() {
		if recover() != nil {
			a.errors.Add(1)
			slog.Error("request failed")
			a.fail(w, 500, "Terjadi kesalahan")
		}
	}()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self' https: http:; img-src 'self' data:; style-src 'self' 'unsafe-inline'")
	if a.secure {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
	r.Body = http.MaxBytesReader(w, r.Body, 3<<20)
	p := r.URL.Path
	if p == "/healthz" {
		w.Write([]byte("ok"))
		return
	}
	if p == "/readyz" {
		if a.db.PingContext(r.Context()) != nil || a.maintenance {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte("ready"))
		return
	}
	if !a.allowed(r.Host) {
		a.fail(w, 400, "Host tidak valid")
		return
	}
	if r.Method == "GET" || r.Method == "HEAD" {
		if strings.HasPrefix(p, "/assets/") && slices.Contains([]string{"style.css", "app.js", "mark.svg", "world.json", "plot.js"}, strings.TrimPrefix(p, "/assets/")) {
			h.Set("Cache-Control", "public,max-age=3600")
			assets.ServeHTTP(w, r)
			return
		}
		if assetRE.MatchString(p) {
			h.Set("Cache-Control", "public,max-age=86400")
			http.ServeFile(w, r, a.dir+p)
			return
		}
	}
	if a.maintenance {
		a.fail(w, 503, "Pemeliharaan sedang berlangsung")
		return
	}
	if len(r.URL.RequestURI()) > 8192 {
		a.fail(w, 400, "URL terlalu panjang")
		return
	}
	if strings.HasPrefix(p, "/api/v1/") {
		a.api(w, r)
		return
	}
	if !slices.Contains([]string{"GET", "HEAD", "POST"}, r.Method) {
		w.WriteHeader(405)
		return
	}
	if p == "/" {
		http.Redirect(w, r, a.scheme+"://"+a.admin+"/admin", 302)
		return
	}
	if p == "/privacy" {
		a.render(w, r, "privacy", page{})
		return
	}
	if p == "/login" || p == "/admin" || strings.HasPrefix(p, "/admin/") {
		h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'")
		if !strings.EqualFold(r.Host, a.admin) {
			a.fail(w, 403, "Gunakan domain admin")
			return
		}
		if p == "/login" {
			a.login(w, r)
			return
		}
		if !a.authorized(r) {
			http.Redirect(w, r, "/login", 303)
			return
		}
		if r.Method == "POST" && !a.valid(w, r) {
			a.fail(w, 403, "Sesi formulir berakhir")
			return
		}
		a.dashboard(w, r)
		return
	}
	if strings.HasPrefix(p, "/bio/") {
		a.showBio(w, r)
		return
	}
	if strings.HasPrefix(p, "/share/") {
		a.public(w, r)
		return
	}
	alias := strings.TrimPrefix(p, "/")
	if !validAlias(alias) {
		a.fail(w, 404, "Tautan tidak ditemukan")
		return
	}
	a.redirect(w, r, alias)
}
func forward(l *Link, target string, q url.Values) string {
	if (l.Forward != "all" && l.Forward != "allow") || len(q) == 0 {
		return target
	}
	u, _ := url.Parse(target)
	v := u.Query()
	allow := list(l.Allow)
	for k, x := range q {
		if l.Forward == "allow" && !slices.Contains(allow, strings.ToLower(k)) {
			continue
		}
		if _, ok := v[k]; ok {
			switch l.Collision {
			case "append":
				v[k] = append(v[k], x...)
				continue
			case "replace":
			default:
				continue
			}
		}
		v[k] = x
	}
	u.RawQuery = v.Encode()
	return u.String()
}
func (a *app) condition(c Condition, e *event, q url.Values) bool {
	t := time.Unix(e.TS, 0).In(a.loc)
	var s string
	switch c.Field {
	case "country":
		s = e.Code
		if strings.EqualFold(c.Value, e.Country) && e.Country != "" && e.Country != "Unknown" {
			return true
		}
	case "region":
		s = e.Region
	case "device":
		s = e.Device
	case "os":
		s = e.OS
	case "browser":
		s = e.Browser
	case "language":
		s = e.Language
	case "app":
		s = e.App
	case "source":
		s = e.Source
	case "domain":
		s = e.Domain
	case "day":
		s = t.Weekday().String()
	case "time", "date":
		x, y, _ := strings.Cut(c.Value, "/")
		s = t.Format("15:04")
		if c.Field == "date" {
			s = t.Format("2006-01-02")
		}
		if x > y {
			return s >= x || s <= y
		}
		return s >= x && s <= y
	default:
		s = q.Get(strings.TrimPrefix(c.Field, "query."))
	}
	return s != "" && s != "Unknown" && strings.EqualFold(s, c.Value)
}
func (a *app) choose(l *Link, e *event, q url.Values) string {
	for _, rule := range l.Rules {
		if rule.Disabled {
			continue
		}
		ok := rule.Op == "AND"
		for _, c := range rule.Conditions {
			if a.condition(c, e, q) != (rule.Op == "AND") {
				ok = !ok
				break
			}
		}
		if ok {
			e.Rule = rule.Name
			return rule.URL
		}
	}
	if len(l.Variants) > 0 && l.ExperimentStart <= e.TS && (l.ExperimentEnd == 0 || l.ExperimentEnd > e.TS) {
		n := rand.IntN(100)
		if l.Sticky {
			v, _ := strconv.ParseUint(mac(a.salt, l.Alias+e.IP.String()+e.UA)[:8], 16, 32)
			n = int(v % 100)
		}
		for _, v := range l.Variants {
			if !v.Disabled {
				n -= v.Weight
				if n < 0 {
					e.Variant = v.Name
					return v.URL
				}
			}
		}
	}
	return l.Dest
}
func (a *app) redirect(w http.ResponseWriter, r *http.Request, alias string) {
	start := time.Now()
	m := a.stripe(alias)
	m.RLock()
	defer m.RUnlock()
	l, err := a.resolve(r.Host, alias)
	if err != nil && err != sql.ErrNoRows {
		a.fail(w, 500, "Penyimpanan tidak tersedia")
		return
	}
	if err != nil || l.Deleted {
		a.fail(w, 404, "Tautan tidak ditemukan")
		return
	}
	if !l.Enabled {
		a.fail(w, 410, "Tautan dinonaktifkan")
		return
	}
	t := now()
	if l.Starts > t {
		a.fail(w, 403, "Tautan belum aktif")
		return
	}
	fallback := func(msg string) {
		if l.Fallback != "" && a.destination(l.Fallback) {
			w.Header().Set("Location", l.Fallback)
			w.WriteHeader(302)
			if r.Method != "HEAD" {
				a.enqueue(a.event(r, l.ID, 302, l.Fallback, "fallback", ""))
			}
			return
		}
		a.fail(w, 410, msg)
	}
	if l.Ends > 0 && l.Ends <= t {
		fallback("Tautan kedaluwarsa")
		return
	}
	if l.Preview && classify(r.UserAgent()) == "Preview" {
		a.render(w, r, "preview", page{"L": l, "URL": a.scheme + "://" + r.Host + "/" + alias})
		a.record(r, l.ID, 200, "")
		return
	}
	if l.Cap > 0 && l.Used >= l.Cap {
		if l.Cap == 1 {
			fallback("Tautan sudah digunakan")
		} else {
			fallback("Batas klik tercapai")
		}
		return
	}
	scope := ""
	if l.pass != "" {
		scope = fmt.Sprint(l.ID, "|", l.pass)
	}
	locked := l.pass != "" && !a.granted(r, "access", scope)
	if locked || l.Cap == 1 {
		d := page{"Locked": locked, "Once": l.Cap == 1}
		if r.Method != "POST" {
			a.render(w, r, "unlock", d)
			return
		}
		if !a.valid(w, r) {
			a.fail(w, 403, "Verifikasi formulir gagal")
			return
		}
		if !a.allow("unlock"+a.ip(r).String(), 10) {
			a.fail(w, 429, "Terlalu banyak percobaan")
			return
		}
		if l.Cap == 1 && (classify(r.UserAgent()) != "Human" || r.PostFormValue("redeem") != "yes") {
			a.fail(w, 403, "Konfirmasi diperlukan")
			return
		}
		if locked {
			if !match(l.pass, r.PostFormValue("password")) {
				d["Error"] = "Kata sandi salah"
				a.render(w, r, "unlock", d)
				return
			}
			a.grant(w, "access", scope)
		}
	} else if r.Method == "POST" {
		w.WriteHeader(405)
		return
	}
	e := a.event(r, l.ID, l.Redirect, l.Dest, "", "")
	target := l.Dest
	if len(l.Rules) > 0 || len(l.Variants) > 0 {
		signals := e
		signals.Target = ""
		var geoNeeded, clientNeeded bool
		for _, rule := range l.Rules {
			if !rule.Disabled {
				for _, c := range rule.Conditions {
					switch c.Field {
					case "country", "region":
						geoNeeded = true
					case "app", "browser", "device", "os", "source":
						clientNeeded = true
					}
				}
			}
		}
		if clientNeeded {
			a.clientSignals(&signals)
		}
		if geoNeeded {
			a.locate(&signals)
		}
		target = a.choose(l, &signals, r.URL.Query())
		e.Rule, e.Variant = signals.Rule, signals.Variant
	}
	if target == l.Dest && l.AutoFallback && l.Failures >= 3 && l.Fallback != "" {
		target = l.Fallback
		e.Rule = "fallback"
	}
	if len(a.blocked) > 0 || !a.allowed(l.Domain) {
		if !a.destination(target) {
			a.fail(w, 403, "Tujuan diblokir")
			return
		}
	}
	if l.Forward != "" && l.Forward != "off" {
		target = forward(l, target, r.URL.Query())
	}
	if r.Method == "POST" {
		e.Result = 303
	}
	if l.Cap > 0 && r.Method != "HEAD" {
		var used int64
		err = a.db.QueryRow("UPDATE links SET used=used+1 WHERE id=? AND used<cap AND (ends=0 OR ends>?) RETURNING used", l.ID, now()).Scan(&used)
		if err == sql.ErrNoRows {
			a.invalidate(alias)
			if l.Cap == 1 {
				fallback("Tautan sudah digunakan")
			} else {
				fallback("Batas klik tercapai")
			}
			return
		}
		if err != nil {
			a.fail(w, 503, "Coba lagi nanti")
			return
		}
		if used == l.Cap {
			a.invalidate(alias)
			a.notify("link.limit", alias)
		}
	}
	w.Header().Set("Location", target)
	w.WriteHeader(e.Result)
	a.redirects.Add(1)
	a.nanos.Add(time.Since(start).Nanoseconds())
	if r.Method != "HEAD" {
		e.Target = target
		a.enqueue(e)
	}
}
