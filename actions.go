package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

func (a *app) action(w http.ResponseWriter, r *http.Request, d page, user string) (string, error) {
	f := r.PostFormValue
	op := f("op")
	id := integer(f("id"))
	resource := str(id)
	tab := d["Tab"].(string)
	bad := errors.New("Periksa kembali data formulir")
	var e error
	for _, key := range []string{"starts", "ends", "expstart", "expend", "expires"} {
		if f(key) != "" && a.parse(f(key)) <= 0 {
			return "", bad
		}
	}
	next := "/admin/" + tab
	switch op {
	case "logout":
		a.db.Exec("delete from sessions where hash=?", a.session(r))
		a.set(w, "session", "", -1)
		next = "/login"
	case "save", "quick", "simulate":
		l := &Link{Enabled: true}
		if id > 0 {
			l, e = a.byID(id)
			if e != nil {
				return "", bad
			}
			if integer(f("updated")) != l.Updated {
				return "", errors.New("Data berubah, muat ulang")
			}
		}
		l.Dest = strings.TrimSpace(f("dest"))
		l.Alias = strings.TrimSpace(f("alias"))
		l.Domain = f("domain")
		if op != "quick" {
			l.Title = f("title")
			l.Description = f("description")
			l.Notes = f("notes")
			l.Tags = f("tags")
			l.Folder = f("folder")
			l.Enabled = f("enabled") != ""
			l.Fav = f("fav") != ""
			if f("cap") != "" && !digits.MatchString(f("cap")) {
				return "", bad
			}
			l.Redirect = int(integer(f("redirect")))
			l.Cap = integer(f("cap"))
			l.Starts = a.parse(f("starts"))
			l.Ends = a.parse(f("ends"))
			if n := integer(f("duration")); n > 0 {
				l.Ends = now() + n*60
			}
			l.Fallback = f("fallback")
			l.AutoFallback = f("auto") != ""
			l.Forward = f("forward")
			l.Allow = f("allow")
			l.Collision = f("collision")
			l.Sticky = f("sticky") != ""
			l.ExperimentStart = a.parse(f("expstart"))
			l.ExperimentEnd = a.parse(f("expend"))
			l.Preview = f("preview") != ""
			l.PreviewTitle = f("previewtitle")
			l.Image, e = a.upload(r, "image", l.Image)
			if e != nil {
				return "", e
			}
			l.Rules = nil
			l.Variants = nil
			if f("rules") != "" && decode(f("rules"), &l.Rules) != nil || f("variants") != "" && decode(f("variants"), &l.Variants) != nil {
				return "", errors.New("Format JSON tidak valid")
			}
			if op == "simulate" {
				if f("password") != "" || f("clear") != "" {
					return "", errors.New("Uji aturan sebelum mengubah kata sandi")
				}
				if l.Alias == "" {
					l.Alias = randomAlias(a.aliasLen)
				}
				if e = a.validate(l); e != nil {
					return "", e
				}
				ev := a.event(r, 0, 302, l.Dest, "", "")
				if f("agent") != "" {
					ev.UA = f("agent")
				}
				ev.Query = f("query")
				a.enrich(&ev)
				if f("country") != "" {
					ev.Code = f("country")
				}
				q, _ := url.ParseQuery(ev.Query)
				d["Simulation"] = a.choose(l, &ev, q)
				d["Draft"] = l
				return "", nil
			}
		}
		if e = a.save(l, f("password"), f("clear") != "", user); e != nil {
			return "", e
		}
		return "/admin/edit?id=" + str(l.ID), nil
	case "bulk", "favorite", "duplicate", "toggle", "recheck", "trash", "restore", "purge":
		ids := r.PostForm["ids"]
		if id > 0 {
			ids = []string{str(id)}
		}
		if len(ids) == 0 || len(ids) > 100 {
			return "", bad
		}
		if op == "bulk" {
			op = f("bulk")
		}
		for _, s := range ids {
			l, err := a.byID(integer(s))
			if err != nil {
				return "", bad
			}
			switch op {
			case "favorite":
				l.Fav = !l.Fav
			case "duplicate":
				l.ID = 0
				l.Alias = randomAlias(a.aliasLen)
				l.Title = clip(l.Title, 225) + " (salinan)"
			case "toggle":
				l.Enabled = !l.Enabled
			case "enable", "disable":
				l.Enabled = op == "enable"
			case "organize":
				l.Folder = f("folder")
				l.Tags = f("tags")
			case "trash":
				l.Deleted = true
			case "restore":
				l.Deleted = false
			case "purge":
				if f("confirm") != l.Alias {
					return "", errors.New("Ketik alias untuk menghapus permanen")
				}
				if e = a.purge(l, user); e != nil {
					return "", e
				}
				continue
			case "recheck":
				select {
				case a.inspect <- l.ID:
				default:
					return "", errors.New("Antrean penuh")
				}
				continue
			default:
				return "", bad
			}
			if e = a.save(l, "", false, user); e != nil {
				return "", e
			}
		}
		return next, nil
	case "import":
		file, _, err := r.FormFile("file")
		if err != nil {
			return "", bad
		}
		defer file.Close()
		in := csv.NewReader(file)
		in.FieldsPerRecord = -1
		domainColumn := -1
		for i := 0; i <= 500; i++ {
			v, err := in.Read()
			if err == io.EOF {
				break
			}
			if err != nil || len(v) < 2 || i == 500 {
				return "", fmt.Errorf("CSV tidak valid pada baris %d. Baris sebelumnya disimpan", i+1)
			}
			if i == 0 && v[1] == "dest" {
				domainColumn = slices.Index(v, "domain")
				continue
			}
			domain := ""
			if domainColumn >= 0 {
				if domainColumn >= len(v) || strings.TrimSpace(v[domainColumn]) == "" {
					return "", fmt.Errorf("Domain kosong pada baris %d", i+1)
				}
				domain = strings.TrimSpace(v[domainColumn])
				v = slices.Delete(v, domainColumn, domainColumn+1)
			}
			v = append(v, "", "", "")
			l := &Link{Alias: v[0], Dest: v[1], Title: v[2], Folder: v[3], Tags: v[4], Enabled: true}
			l.Domain = domain
			if e = a.save(l, "", false, user); e != nil {
				return "", fmt.Errorf("Baris %d · %w", i+1, e)
			}
		}
		next = "/admin/links"
	case "preset":
		if !validAlias(f("preset")) {
			return "", bad
		}
		params := url.Values{}
		for _, s := range strings.Fields("source medium campaign content term id") {
			params.Set("utm_"+s, clip(f("utm_"+s), 100))
		}
		_, e = a.db.Exec("insert or replace into settings values(?,?)", "preset:"+f("preset"), params.Encode())
	case "share", "unshare":
		if _, err := a.byID(id); err != nil {
			return "", bad
		}
		if op == "unshare" {
			_, e = a.db.Exec("delete from shares where link=?", id)
			next = "/admin/edit?id=" + resource
		} else {
			key := token(32)
			pass := ""
			if f("password") != "" {
				if len(f("password")) > 72 {
					return "", bad
				}
				pass = hash(f("password"))
			}
			_, e = a.db.Exec("insert or replace into shares values(?,?,?,?)", digest(key), id, pass, a.parse(f("expires")))
			d["Secret"] = a.base + "/share/" + key
			next = ""
		}
	case "bio":
		return a.saveBio(r, user)
	case "key", "hook":
		key := token(32)
		d["Secret"] = key
		next = ""
		if op == "key" {
			scopes := r.PostForm["scope"]
			if len(scopes) == 0 {
				return "", bad
			}
			for _, s := range scopes {
				if !slices.Contains([]string{"read", "write", "analytics"}, s) {
					return "", bad
				}
			}
			_, e = a.db.Exec("insert into keys(name,hash,scopes,expires) values(?,?,?,?)", clip(f("name"), 80), digest(key), strings.Join(scopes, ","), a.parse(f("expires")))
		} else {
			if !a.destination(f("url")) || !strings.HasPrefix(f("url"), "https://") || len(r.PostForm["events"]) == 0 {
				return "", bad
			}
			_, e = a.db.Exec("insert into hooks(url,secret,events,enabled) values(?,?,?,1)", a.seal(f("url")), a.seal(key), strings.Join(r.PostForm["events"], ","))
		}
	case "keydelete":
		_, e = a.db.Exec("delete from keys where id=?", id)
	case "hookdelete":
		_, e = a.db.Exec("delete from hooks where id=?", id)
	case "hooktoggle":
		_, e = a.db.Exec("update hooks set enabled=not enabled where id=?", id)
	case "hooktest":
		select {
		case a.jobs <- notice{"test", "manual", now(), id}:
		default:
			return "", bad
		}
	case "session":
		_, e = a.db.Exec("delete from sessions where hash=?", f("session"))
	case "others":
		_, e = a.db.Exec("delete from sessions where hash!=?", a.session(r))
	case "password", "setup", "activate", "codes", "disableotp":
		if !a.allow("reauth"+a.ip(r).String(), 8) {
			return "", errors.New("Tunggu satu menit")
		}
		var pass, otp string
		check(a.db.QueryRow("select pass,otp from admin").Scan(&pass, &otp))
		if !match(pass, f("current")) {
			return "", errors.New("Kata sandi tidak cocok")
		}
		switch op {
		case "password":
			if len(f("new")) < 12 || len(f("new")) > 72 {
				return "", bad
			}
			_, e = a.db.Exec("update admin set pass=?", hash(f("new")))
		case "setup":
			if otp != "" {
				return "", bad
			}
			key := newOTP()
			a.grant(w, "setup", a.session(r)+key)
			d["Setup"] = key
			d["URI"] = "otpauth://totp/Nunno:" + url.PathEscape(user) + "?secret=" + key + "&issuer=Nunno"
			next = ""
		case "disableotp":
			if !a.second(otp, f("code")) {
				return "", bad
			}
			_, e = a.db.Exec("update admin set otp='',last_step=0; delete from recovery")
		case "activate", "codes":
			key := f("key")
			step := otpStep(key, f("code"))
			if op == "activate" && (otp != "" || step == 0 || !a.granted(r, "setup", a.session(r)+key)) || op == "codes" && (otp == "" || !a.second(otp, f("code"))) {
				return "", bad
			}
			tx, err := a.db.Begin()
			check(err)
			defer tx.Rollback()
			if op == "activate" {
				_, err = tx.Exec("update admin set otp=?,last_step=?", a.seal(key), step)
				check(err)
			}
			_, err = tx.Exec("delete from recovery")
			check(err)
			var codes []string
			for range 8 {
				code := token(12)
				codes = append(codes, code)
				_, err = tx.Exec("insert into recovery values(?)", digest(code))
				check(err)
			}
			e = tx.Commit()
			d["Secret"] = strings.Join(codes, " ")
			next = ""
		}
		if e == nil && op != "setup" {
			a.rotate(w, r, true)
			if next == "" {
				a.audit(user, op, resource, "ok")
				a.render(w, r, "issued", d)
				return "issued", nil
			}
		}
	case "brand":
		b := *a.brand.Load()
		b.Name = clip(f("name"), 64)
		b.Title = clip(f("title"), 100)
		b.Color = f("color")
		if !colorRE.MatchString(b.Color) || b.Name == "" {
			return "", bad
		}
		for k, p := range map[string]*string{"logo": &b.Logo, "icon": &b.Icon, "image": &b.Image} {
			*p, e = a.upload(r, k, *p)
			if e != nil {
				return "", e
			}
		}
		_, e = a.db.Exec("insert or replace into settings values('brand',?)", encode(b))
		if e == nil {
			a.brand.Store(&b)
		}
	case "backup":
		_, e = a.snapshot(user)
	case "cleanup":
		a.cleanup()
	default:
		return "", bad
	}
	if e != nil {
		return "", errors.New("Operasi gagal")
	}
	a.audit(user, op, resource, "ok")
	return next, nil
}
