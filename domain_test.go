package main

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func checkRoute(t *testing.T, a *app, domain, alias string, status int, target string) {
	t.Helper()
	r := httptest.NewRequest("HEAD", "https://"+domain+"/"+alias, nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != status || w.Header().Get("Location") != target {
		t.Fatalf("%s/%s: %d %q, want %d %q", domain, alias, w.Code, w.Header().Get("Location"), status, target)
	}
}

func TestIndependentDomains(t *testing.T) {
	a := fixture(t)
	first := &Link{Enabled: true, Alias: "brownies", Dest: "https://example.org/first", Options: Options{Domain: "s.local"}}
	other := &Link{Enabled: true, Alias: first.Alias, Dest: "https://example.org/other", Options: Options{Domain: "TEST.local"}}
	check(a.save(first, "", false, "admin"))
	checkRoute(t, a, "test.local", first.Alias, 404, "")
	check(a.save(other, "", false, "admin"))
	for range 4 {
		checkRoute(t, a, "s.local", first.Alias, 302, first.Dest)
		checkRoute(t, a, "TEST.local", other.Alias, 302, other.Dest)
	}
	dup := *other
	dup.ID = 0
	dup.Domain = "Test.Local"
	if err := a.save(&dup, "", false, "admin"); err == nil || !strings.Contains(err.Error(), "sudah dipakai di test.local") {
		t.Fatalf("duplicate: %v", err)
	}
	dup = *other
	dup.Domain = first.Domain
	if a.save(&dup, "", false, "admin") == nil {
		t.Fatal("conflicting domain change")
	}
	first.Dest = "https://example.org/new"
	check(a.save(first, "", false, "admin"))
	other.Enabled = false
	check(a.save(other, "", false, "admin"))
	checkRoute(t, a, "s.local", first.Alias, 302, first.Dest)
	checkRoute(t, a, "test.local", other.Alias, 410, "")
	other.Enabled = true
	other.Alias = "renamed"
	check(a.save(other, "", false, "admin"))
	checkRoute(t, a, "test.local", "brownies", 404, "")
	checkRoute(t, a, "test.local", "renamed", 302, other.Dest)
	checkRoute(t, a, "s.local", "brownies", 302, first.Dest)
}

func TestMigrateSharedLinks(t *testing.T) {
	c := fixture(t).config
	c.dir = t.TempDir()
	c.path = filepath.Join(c.dir, "legacy.db")
	db := database(c.path)
	check(migrate(db, 1))
	check(migrate(db, 2))
	_, err := db.Exec(`
 INSERT INTO links(id,alias,dest,title,folder,tags,fav,enabled,starts,ends,cap,opts,created,updated,clicks)
 VALUES(42,'brownies','https://example.org/original','Original','','',0,1,0,0,0,'{"Domain":"s.local","Redirect":302}',123,456,7);
 INSERT INTO events(link,ts,domain,result) VALUES(42,123,'s.local',302);
 INSERT INTO daily(day,link,hits) VALUES('2025-02-10',42,7);
 INSERT INTO history(link,ts,status,code) VALUES(42,123,'ok',200);
 INSERT INTO shares(hash,link,pass,expires) VALUES('test',42,'',0);
 UPDATE sqlite_sequence SET seq=71 WHERE name='links';`)
	check(err)
	check(db.Close())
	a := openApp(c)
	defer a.close()
	if a.count("pragma user_version") != 3 || a.count("pragma foreign_keys") != 1 || a.count("select count(*) from backups") != 1 {
		t.Fatal("migration state")
	}
	for _, table := range []string{"events", "daily", "history", "shares"} {
		if a.count("select count(*) from "+table+" where link=42") != 1 {
			t.Fatal("lost " + table)
		}
	}
	old, err := a.byID(42)
	check(err)
	if old.Clicks != 7 || old.Updated != 456 {
		t.Fatal("metadata reset")
	}
	checkRoute(t, a, "test.local", old.Alias, 302, old.Dest)
	checkRoute(t, a, "s.local", old.Alias, 302, old.Dest)
	next := &Link{Alias: old.Alias, Dest: "https://example.org/separate", Enabled: true}
	check(a.save(next, "", false, "admin"))
	if next.ID != 72 {
		t.Fatalf("sequence changed: %d", next.ID)
	}
	checkRoute(t, a, "test.local", old.Alias, 302, next.Dest)
	checkRoute(t, a, "s.local", old.Alias, 302, old.Dest)
	next.Deleted = true
	check(a.save(next, "", false, "admin"))
	checkRoute(t, a, "test.local", old.Alias, 404, "")
	check(a.purge(next, "admin"))
	checkRoute(t, a, "test.local", old.Alias, 404, "")
	checkRoute(t, a, "s.local", old.Alias, 302, old.Dest)
}

func TestDashboardDomainAlias(t *testing.T) {
	a := fixture(t)
	f, c := challenge(a, "/login")
	f.Set("username", "tester")
	f.Set("password", "testing-only-long-password")
	w := req(a, "POST", "/login", f, c...)
	expect(t, w, 303)
	s := w.Result().Cookies()[0]
	c = append(c, s)
	for _, host := range []string{"s.local", "test.local"} {
		v := url.Values{"csrf": {mac(a.secret, c[0].Value+"|"+s.Value)}, "op": {"save"}, "alias": {"brownies"}, "domain": {host}, "enabled": {"on"}, "redirect": {"302"}, "dest": {"https://example.org/" + host}}
		expect(t, req(a, "POST", "/admin/edit", v, c...), 303)
	}
	for _, host := range []string{"s.local", "test.local"} {
		checkRoute(t, a, host, "brownies", 302, "https://example.org/"+host)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "https://"+host+"/brownies", nil))
		expect(t, w, 302)
		check(a.batch([]event{<-a.queue}))
		for _, tab := range []string{"links", "qr", "analytics"} {
			w := req(a, "GET", "/admin/"+tab, nil, c...)
			if !strings.Contains(w.Body.String(), host+"/brownies") {
				t.Fatalf("missing %s on %s", host, tab)
			}
		}
	}
	for id, host := range []string{"s.local", "test.local"} {
		if a.count("select count(*) from events where link=? and domain=?", id+1, host) != 1 {
			t.Fatal("wrong analytics attribution")
		}
		expect(t, req(a, "GET", "/admin/qr?id="+str(int64(id+1))+"&image=1&domain="+host, nil, c...), 200)
	}
	csv := req(a, "GET", "/admin/csv", nil, c...)
	expect(t, csv, 200)
	restored := fixture(t)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	check(form.WriteField("op", "import"))
	file, err := form.CreateFormFile("file", "links.csv")
	check(err)
	_, err = file.Write(csv.Body.Bytes())
	check(err)
	check(form.Close())
	r := httptest.NewRequest("POST", origin+"/admin/tools", &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	check(r.ParseMultipartForm(1 << 20))
	_, err = restored.action(httptest.NewRecorder(), r, page{"Tab": "tools"}, "tester")
	check(err)
	for _, host := range []string{"s.local", "test.local"} {
		checkRoute(t, restored, host, "brownies", 302, "https://example.org/"+host)
	}
}
