package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const origin = "https://test.local"

func fixture(t testing.TB) *app {
	t.Helper()
	t.Setenv("ADMIN_USERNAME", "tester")
	t.Setenv("ADMIN_INITIAL_PASSWORD", "testing-only-long-password")
	dir := t.TempDir()
	a := openApp(config{base: origin, admin: "test.local", scheme: "https", hosts: []string{"test.local", "s.local"}, path: filepath.Join(dir, "db.sqlite"), dir: dir, secure: true, key: token(32), secret: token(32), salt: token(32), loc: time.UTC, analytics: true, aliasLen: 7, cacheSize: 16, sessionHours: 2, retention: 90, backupDays: 7, milestone: 100, timeout: 1, interval: 360})
	t.Cleanup(a.close)
	return a
}
func link(t testing.TB, a *app) *Link {
	t.Helper()
	l := &Link{Enabled: true, Alias: "demo", Dest: "https://example.org/x?fixed=1"}
	if e := a.save(l, "", false, "test"); e != nil {
		t.Fatal(e)
	}
	return l
}
func req(a *app, method, path string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, origin+path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("User-Agent", "Mozilla/5.0")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}
func expect(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("got %d want %d %s", w.Code, status, clip(w.Body.String(), 300))
	}
}
func challenge(a *app, path string) (url.Values, []*http.Cookie) {
	w := req(a, "GET", path, nil)
	cookies := w.Result().Cookies()
	f := url.Values{}
	for _, c := range cookies {
		if c.Name == a.cookieName("csrf") {
			f.Set("csrf", mac(a.secret, c.Value+"|"))
		}
	}
	return f, cookies
}
func TestCRUDCacheAndValidation(t *testing.T) {
	a := fixture(t)
	l := link(t, a)
	for _, s := range []string{"javascript:alert(1)", "https://test.local./loop", "https://s.local/path", "//evil.org", "http://a:b@evil.org/", "https://bad..org", "https://a.com:70000/", "https://x.org/%xx"} {
		if a.destination(s) {
			t.Error(s)
		}
	}
	if validAlias("ADMIN") || validAlias("x/y") || validAlias(" ") || a.save(&Link{Alias: l.Alias, Dest: l.Dest}, "", false, "test") == nil {
		t.Fatal("alias")
	}
	get := func() *httptest.ResponseRecorder { return req(a, "GET", "/demo", nil) }
	expect(t, get(), 302)
	expect(t, get(), 302)
	if a.hits.Load() == 0 {
		t.Fatal("cache")
	}
	l.Dest = "https://example.org/new"
	check(a.save(l, "", false, "test"))
	if get().Header().Get("Location") != l.Dest {
		t.Fatal("stale")
	}
	l.Enabled = false
	check(a.save(l, "", false, "test"))
	expect(t, get(), 410)
	l.Enabled = true
	l.Starts = now() + 30
	check(a.save(l, "", false, "test"))
	expect(t, get(), 403)
	l.Starts = 0
	l.Ends = now() - 30
	check(a.save(l, "", false, "test"))
	expect(t, get(), 410)
	l.Fallback = "https://example.org/safe"
	check(a.save(l, "", false, "test"))
	expect(t, get(), 302)
	l.Deleted = true
	check(a.save(l, "", false, "test"))
	expect(t, get(), 404)
	l.Deleted = false
	l.Ends = 0
	check(a.save(l, "", false, "test"))
	expect(t, get(), 302)
	l.Deleted = true
	check(a.save(l, "", false, "test"))
	check(a.purge(l, "test"))
	expect(t, get(), 404)
}
func TestConcurrentLimitAndOneTime(t *testing.T) {
	for _, cap := range []int64{1, 8} {
		t.Run(str(cap), func(t *testing.T) {
			a := fixture(t)
			l := link(t, a)
			l.Cap = cap
			check(a.save(l, "", false, "test"))
			method := "GET"
			var f url.Values
			var cookies []*http.Cookie
			req(a, "HEAD", "/demo", nil)
			if cap == 1 {
				method = "POST"
				f, cookies = challenge(a, "/demo")
				f.Set("redeem", "yes")
				r := httptest.NewRequest("POST", origin+"/demo", strings.NewReader(f.Encode()))
				r.Header.Set("User-Agent", "Googlebot")
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.AddCookie(cookies[0])
				w := httptest.NewRecorder()
				a.ServeHTTP(w, r)
				expect(t, w, 403)
			}
			var wg sync.WaitGroup
			var success atomic.Int64
			for range 48 {
				wg.Go(func() {
					w := req(a, method, "/demo", f, cookies...)
					if w.Code == 303 || w.Code == 302 {
						success.Add(1)
					} else if w.Code != 410 && w.Code != 429 {
						t.Errorf("unexpected %d", w.Code)
					}
				})
			}
			wg.Wait()
			if success.Load() != cap || a.count("select used from links") != cap {
				t.Fatal(success.Load())
			}
			expect(t, req(a, "GET", "/demo", nil), 410)
		})
	}
}
func TestAuthenticationSessionCSRFAndTOTP(t *testing.T) {
	a := fixture(t)
	f, c := challenge(a, "/login")
	expect(t, req(a, "POST", "/login", nil, c...), 403)
	f.Set("username", "tester")
	f.Set("password", "testing-only-long-password")
	w := req(a, "POST", "/login", f, c...)
	expect(t, w, 303)
	s := w.Result().Cookies()[0]
	if !s.HttpOnly || !s.Secure || !strings.HasPrefix(s.Name, "__Host-") {
		t.Fatal("cookie")
	}
	expect(t, req(a, "GET", "/admin", nil, s), 200)
	expect(t, req(a, "POST", "/admin", f, s, c[0]), 403)
	f.Set("op", "logout")
	f.Set("csrf", mac(a.secret, c[0].Value+"|"+s.Value))
	expect(t, req(a, "POST", "/admin", f, s, c[0]), 303)
	expect(t, req(a, "GET", "/admin", nil, s), 303)
	k := newOTP()
	enc := a.seal(k)
	code := totp(k, now()/30)
	if !a.second(enc, code) || a.second(enc, code) {
		t.Fatal("TOTP replay")
	}
	_, e := a.db.Exec("insert into recovery values(?)", digest("single"))
	check(e)
	if !a.second(enc, "single") || a.second(enc, "single") {
		t.Fatal("recovery")
	}
}
func TestPassword(t *testing.T) {
	a := fixture(t)
	l := link(t, a)
	check(a.save(l, "private-access", false, "test"))
	f, c := challenge(a, "/demo")
	f.Set("password", "bad")
	expect(t, req(a, "POST", "/demo", f, c...), 200)
	f.Set("password", "private-access")
	w := req(a, "POST", "/demo", f, c...)
	expect(t, w, 303)
	expect(t, req(a, "GET", "/demo", nil, w.Result().Cookies()...), 302)
}
func TestAPIAndQR(t *testing.T) {
	a := fixture(t)
	_, e := a.db.Exec("insert into keys(hash,scopes,expires) values(?,?,0)", digest("secret"), "read,write")
	check(e)
	call := func(method, path, key, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+"/api/v1/"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	expect(t, call("GET", "links", "bad", ""), 401)
	expect(t, call("GET", "analytics", "secret", ""), 403)
	w := call("POST", "links", "secret", `{"Dest":"https://example.org","Alias":"abc","Password":"not-plaintext"}`)
	expect(t, w, 201)
	if strings.Contains(w.Body.String(), "not-plaintext") || strings.Contains(w.Body.String(), "$2a$") {
		t.Fatal("password exposed")
	}
	expect(t, call("PATCH", "links/1", "secret", `{"ID":2,"Title":"changed"}`), 200)
	expect(t, call("GET", "links/1/qr?domain=s.local", "secret", ""), 422)
	expect(t, call("GET", "links/1/qr?domain=test.local", "secret", ""), 200)
	if !strings.Contains(call("GET", "links/1/qr?format=svg", "secret", "").Body.String(), "<svg") {
		t.Fatal("SVG")
	}
	expect(t, call("DELETE", "links/1", "secret", ""), 200)
	expect(t, req(a, "GET", "/abc", nil), 404)
}
func TestRulesWeightsAndForward(t *testing.T) {
	a := fixture(t)
	l := link(t, a)
	l.Rules = []Rule{{Name: "android", Op: "AND", Conditions: []Condition{{"os", "Android"}, {"query.x", "1"}}, URL: "https://m.example.org"}}
	l.Variants = []Variant{{Name: "A", Weight: 30, URL: "https://a.example.org"}, {Name: "B", Weight: 70, URL: "https://b.example.org"}}
	check(a.validate(l))
	ev := event{OS: "Android", TS: now()}
	if a.choose(l, &ev, url.Values{"x": {"1"}}) != l.Rules[0].URL {
		t.Fatal("rule")
	}
	n := 0
	for range 10000 {
		if a.choose(l, &ev, nil) == l.Variants[0].URL {
			n++
		}
	}
	if n < 2600 || n > 3400 {
		t.Fatal(n)
	}
	l.Sticky = true
	v := a.choose(l, &ev, nil)
	for range 100 {
		if v != a.choose(l, &ev, nil) {
			t.Fatal("sticky")
		}
	}
	l.Forward = "allow"
	l.Allow = "fixed,x"
	if s := forward(l, l.Dest, url.Values{"fixed": {"2"}, "x": {"hello + world"}, "token": {"secret"}}); s != "https://example.org/x?fixed=1&x=hello+%2B+world" {
		t.Fatal(s)
	}
}
func TestWorkerReportingPrivacyAndSaturation(t *testing.T) {
	a := fixture(t)
	link(t, a)
	a.queue = make(chan event, 1)
	for range 3 {
		expect(t, req(a, "GET", "/demo?utm_campaign=limited&secret=hidden", nil), 302)
	}
	if a.dropped.Load() != 2 {
		t.Fatal("queue")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.collect(ctx)
	rep := a.report(url.Values{}, true)
	if rep.Clicks != 1 || rep.Unique != 1 || rep.Groups["campaign"][0]["label"] != "limited" || rep.Recent[0]["country"] != "Unknown" || strings.Contains(encode(rep), "hidden") {
		t.Fatal(rep)
	}
	if classify("WhatsApp/2") != "Preview" || classify("BingBot") != "Crawler" || classify("curl/8") != "Bot" {
		t.Fatal("classify")
	}
	for _, format := range []string{"pdf", "csv"} {
		r := httptest.NewRequest("GET", origin+"/admin/report?format="+format, nil)
		w := httptest.NewRecorder()
		a.exportReport(w, r)
		expect(t, w, 200)
		if format == "pdf" && !strings.HasPrefix(w.Body.String(), "%PDF") {
			t.Fatal("pdf")
		}
	}
}
func TestPublicShare(t *testing.T) {
	a := fixture(t)
	l := link(t, a)
	expect(t, req(a, "GET", "/share/key", nil), 404)
	_, e := a.db.Exec("insert into shares values(?,?,?,?)", digest("key"), l.ID, "", now()+10)
	check(e)
	w := req(a, "GET", "/share/key", nil)
	expect(t, w, 200)
	if strings.Contains(w.Body.String(), l.Dest) {
		t.Fatal("privacy")
	}
	_, e = a.db.Exec("delete from shares")
	check(e)
	expect(t, req(a, "GET", "/share/key", nil), 404)
}
func TestSSRFProxyAndWebhook(t *testing.T) {
	a := fixture(t)
	for _, s := range strings.Fields("127.0.0.1 10.0.0.1 192.168.1.1 169.254.169.254 ::1 ::ffff:127.0.0.1 fd00::1 100.64.0.1 64:ff9b::a00:1") {
		if external(netip.MustParseAddr(s)) {
			t.Error(s)
		}
	}
	if !external(netip.MustParseAddr("8.8.8.8")) {
		t.Error("public")
	}
	r := httptest.NewRequest("GET", origin, nil)
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	if a.ip(r).String() == "1.2.3.4" {
		t.Fatal("spoofed")
	}
	_, e := a.db.Exec("insert into hooks(url,secret,events,enabled) values(?,?,?,1)", a.seal("https://127.0.0.1"), a.seal("secret"), "link.created")
	check(e)
	a.dispatch(notice{"link.created", "test", now(), 0})
	a.sendDue(context.Background())
	if a.count("select count(*) from deliveries where attempt=1 and due>unixepoch()") != 1 {
		t.Fatal("retry")
	}
}
func TestBackupRestorePersistence(t *testing.T) {
	a := fixture(t)
	l := link(t, a)
	name, e := a.snapshot("test")
	check(e)
	l.Title = "after"
	check(a.save(l, "", false, "test"))
	c := a.config
	a.close()
	b := openApp(c)
	got, e := b.byID(l.ID)
	check(e)
	b.close()
	if got.Title != "after" {
		t.Fatal("persistence")
	}
	orig := os.Args
	defer func() { os.Args = orig }()
	os.Args = []string{"nunno", "restore", filepath.Join(c.dir, "backups", name), "--offline-confirm"}
	restore(c)
	b = openApp(c)
	defer b.close()
	got, e = b.byID(l.ID)
	check(e)
	if got.Title != "" || b.count("select count(*) from backups") < 2 {
		t.Fatal("restore")
	}
}
func TestHostsAndHealth(t *testing.T) {
	a := fixture(t)
	link(t, a)
	for _, v := range []struct {
		host, path string
		status     int
	}{{"test.local", "/demo", 302}, {"s.local", "/demo", 404}, {"s.local", "/admin", 403}, {"bad.local", "/demo", 400}, {"bad.local", "/readyz", 200}} {
		t.Run(fmt.Sprint(v.status), func(t *testing.T) {
			r := httptest.NewRequest("GET", "https://"+v.host+v.path, nil)
			w := httptest.NewRecorder()
			a.ServeHTTP(w, r)
			expect(t, w, v.status)
		})
	}
}
func TestAdminFlowsAndRevocation(t *testing.T) {
	a := fixture(t)
	f, c := challenge(a, "/login")
	f.Set("username", "tester")
	f.Set("password", "testing-only-long-password")
	w := req(a, "POST", "/login", f, c...)
	expect(t, w, 303)
	s := w.Result().Cookies()[0]
	c = append(c, s)
	post := func(path, op string, v url.Values) *httptest.ResponseRecorder {
		if v == nil {
			v = url.Values{}
		}
		v.Set("csrf", mac(a.secret, c[0].Value+"|"+s.Value))
		v.Set("op", op)
		return req(a, "POST", "/admin/"+path, v, c...)
	}
	expect(t, post("edit", "save", url.Values{"alias": {"article"}, "enabled": {"on"}, "dest": {"https://example.org/"}, "title": {"<script>test</script>"}, "redirect": {"302"}}), 303)
	for _, tab := range strings.Fields("links edit?id=1 qr?id=1 tools analytics security integrations settings audit system backups monitor bio live") {
		w = req(a, "GET", "/admin/"+tab, nil, c...)
		expect(t, w, 200)
		if strings.Contains(w.Body.String(), "<script>test") || strings.Contains(w.Body.String(), "ZgotmplZ") {
			t.Error(tab)
		}
	}
	expect(t, post("links", "bulk", url.Values{"ids": {"1"}, "bulk": {"disable"}}), 303)
	expect(t, req(a, "GET", "/article", nil), 410)
	expect(t, post("links", "toggle", url.Values{"id": {"1"}}), 303)
	expect(t, post("links", "duplicate", url.Values{"id": {"1"}}), 303)
	expect(t, post("edit?id=1", "share", url.Values{"id": {"1"}, "password": {"private-key"}}), 200)
	expect(t, post("edit?id=1", "unshare", url.Values{"id": {"1"}}), 303)
	expect(t, post("bio", "bio", url.Values{"alias": {"authors"}, "name": {"Demo"}, "lines": {"Article | /article"}, "accent": {"#4433ff"}, "background": {"#ffffff"}, "published": {"1"}}), 303)
	expect(t, req(a, "GET", "/bio/authors", nil), 200)
	expect(t, req(a, "GET", "/bio/authors?go=0", nil), 302)
	expect(t, post("integrations", "key", url.Values{"scope": {"read", "write"}, "name": {"qa"}}), 200)
	expect(t, post("integrations", "keydelete", url.Values{"id": {"1"}}), 303)
	expect(t, post("integrations", "hook", url.Values{"events": {"link.created"}, "url": {"https://example.org/endpoint"}}), 200)
	expect(t, post("integrations", "hookdelete", url.Values{"id": {"1"}}), 303)
	expect(t, post("settings", "brand", url.Values{"name": {"Demo"}, "color": {"#123456"}}), 303)
	expect(t, post("tools", "preset", url.Values{"preset": {"launch"}}), 303)
	expect(t, post("backups", "backup", nil), 303)
	w = post("security", "setup", url.Values{"current": {"testing-only-long-password"}})
	expect(t, w, 200)
	var setup *http.Cookie
	for _, co := range w.Result().Cookies() {
		if co.Name == a.cookieName("setup") {
			setup = co
		}
	}
	if setup == nil {
		t.Fatal("no setup cookie")
	}
	c = append(c, setup)
	v := a.unseal(setup.Value)
	key := v[len(v)-32:]
	w = post("security", "activate", url.Values{"current": {"testing-only-long-password"}, "code": {totp(key, now()/30)}, "key": {key}})
	expect(t, w, 200)
	if a.count("select count(*) from recovery") != 8 {
		t.Fatal("codes")
	}
	expect(t, req(a, "GET", "/admin", nil, c...), 303)
}
func TestRetentionAndNewVisitors(t *testing.T) {
	a := fixture(t)
	l := link(t, a)
	ev := event{IP: netip.MustParseAddr("203.0.113.5"), TS: now(), Link: l.ID, Result: 302}
	check(a.batch([]event{ev, ev}))
	r := a.report(url.Values{}, true)
	if r.New != 1 || r.Returning != 1 {
		t.Fatal(r)
	}
	ev.TS -= 100 * 86400
	check(a.batch([]event{ev}))
	r = a.report(url.Values{}, true)
	if r.New != 0 {
		t.Fatal(r.New)
	}
	a.cleanup()
	if a.count("select count(*) from events") != 2 {
		t.Fatal("retention")
	}
}
func TestBackupRejectWrongKey(t *testing.T) {
	a := fixture(t)
	name, e := a.snapshot("test")
	check(e)
	c := a.config
	c.key = token(32)
	if unpack(c, filepath.Join(c.dir, "backups", name), t.TempDir()) == nil {
		t.Fatal("wrong key accepted")
	}
}
func TestGeoIPFixtures(t *testing.T) {
	dir := os.Getenv("NUNNO_TEST_MMDB")
	if dir == "" {
		t.Skip("optional MaxMind test databases")
	}
	a := fixture(t)
	a.city = geoOpen(filepath.Join(dir, "city-test.mmdb"))
	a.asn = geoOpen(filepath.Join(dir, "asn-test.mmdb"))
	if a.city == nil || a.asn == nil {
		t.Fatal("files unavailable")
	}
	ev := event{IP: netip.MustParseAddr("81.2.69.142")}
	a.enrich(&ev)
	if ev.Code != "GB" || ev.City != "London" {
		t.Fatalf("%s %s", ev.Code, ev.City)
	}
	ev = event{IP: netip.MustParseAddr("1.0.0.1")}
	a.enrich(&ev)
	if ev.ASN == "" {
		t.Fatal("no ASN")
	}
}
