package main

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

type Button struct{ Label, URL string }
type Bio struct {
	Alias, Name, Image, Description, Accent, Background, Lines string
	Dark, Published                                            bool
	Items                                                      []Button
}

func (a *app) saveBio(r *http.Request, user string) (string, error) {
	f := r.PostFormValue
	b := Bio{Alias: f("alias"), Name: f("name"), Description: f("description"), Accent: f("accent"), Background: f("background"), Lines: f("lines"), Dark: f("dark") != "", Published: f("published") != ""}
	bad := errors.New("Periksa alias, warna, atau format tombol")
	if !validAlias(b.Alias) || !colorRE.MatchString(b.Accent) || !colorRE.MatchString(b.Background) || len(b.Lines) > 20000 {
		return "", bad
	}
	var raw string
	var old Bio
	if a.db.QueryRow("select config from bio where alias=?", b.Alias).Scan(&raw) == nil {
		check(decode(raw, &old))
	}
	var e error
	b.Image, e = a.upload(r, "photo", old.Image)
	if e != nil {
		return "", e
	}
	for _, line := range strings.Split(b.Lines, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, target, _ := strings.Cut(line, "|")
		target = strings.TrimSpace(target)
		if strings.HasPrefix(target, "/") {
			if !validAlias(target[1:]) {
				return "", bad
			}
		} else if !a.destination(target) {
			return "", bad
		}
		b.Items = append(b.Items, Button{strings.TrimSpace(name), target})
	}
	_, e = a.db.Exec("insert or replace into bio values(?,?,?)", b.Alias, encode(b), b.Published)
	if e != nil {
		return "", bad
	}
	a.audit(user, "bio", b.Alias, "ok")
	return "/admin/bio?alias=" + b.Alias, nil
}
func (a *app) showBio(w http.ResponseWriter, r *http.Request) {
	alias := strings.TrimPrefix(r.URL.Path, "/bio/")
	var raw string
	if a.db.QueryRow("select config from bio where published=1 and alias=?", alias).Scan(&raw) != nil {
		a.fail(w, 404, "Halaman tidak ditemukan")
		return
	}
	var b Bio
	check(decode(raw, &b))
	if s := r.URL.Query().Get("go"); s != "" {
		n := integer(s)
		if n < 0 || n >= int64(len(b.Items)) || str(n) != s {
			a.fail(w, 404, "Tautan tidak ditemukan")
			return
		}
		item := b.Items[n]
		if !strings.HasPrefix(item.URL, "/") && !a.destination(item.URL) {
			a.fail(w, 403, "Tujuan diblokir")
			return
		}
		http.Redirect(w, r, item.URL, 302)
		a.record(r, 0, 302, alias+"#"+s)
		return
	}
	a.record(r, 0, 200, alias)
	a.render(w, r, "profile", page{"B": b})
}
func (a *app) public(w http.ResponseWriter, r *http.Request) {
	if !a.allow("share"+a.ip(r).String(), 40) {
		a.fail(w, 429, "Tunggu satu menit")
		return
	}
	k := digest(strings.TrimPrefix(r.URL.Path, "/share/"))
	var id int64
	var alias, pass string
	if a.db.QueryRow("select l.id,l.alias,s.pass from shares s join links l on l.id=s.link where s.hash=? and not l.deleted and (s.expires=0 or s.expires>?)", k, now()).Scan(&id, &alias, &pass) != nil {
		a.fail(w, 404, "Laporan tidak tersedia")
		return
	}
	if pass != "" && !a.granted(r, "share", k) {
		if r.Method != "POST" {
			a.render(w, r, "unlock", page{"Locked": true})
			return
		}
		if !a.valid(w, r) || !a.allow("sharepass"+a.ip(r).String(), 8) || !match(pass, r.PostFormValue("password")) {
			a.fail(w, 403, "Akses ditolak")
			return
		}
		a.grant(w, "share", k)
	}
	q := url.Values{"link": {str(id)}, "from": {r.URL.Query().Get("from")}, "to": {r.URL.Query().Get("to")}}
	rep := a.report(q, false)
	a.render(w, r, "shared", page{"Alias": alias, "Series": rep.Series, "Clicks": rep.Clicks, "Unique": rep.Unique, "From": rep.From, "To": rep.To})
}
