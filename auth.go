package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

func token(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func mac(key, s string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil))
}
func same(x, y string) bool { return x != "" && hmac.Equal([]byte(x), []byte(y)) }
func hash(s string) string {
	b, e := bcrypt.GenerateFromPassword([]byte(s), 11)
	check(e)
	return string(b)
}
func match(h, s string) bool {
	return len(s) <= 72 && bcrypt.CompareHashAndPassword([]byte(h), []byte(s)) == nil
}
func (a *app) gcm() cipher.AEAD {
	k := sha256.Sum256([]byte(a.key))
	b, e := aes.NewCipher(k[:])
	check(e)
	g, e := cipher.NewGCMWithRandomNonce(b)
	check(e)
	return g
}
func (a *app) seal(s string) string {
	return base64.RawURLEncoding.EncodeToString(a.gcm().Seal(nil, nil, []byte(s), nil))
}
func (a *app) unseal(s string) string {
	b, e := base64.RawURLEncoding.DecodeString(s)
	if e != nil || len(b) < 28 {
		return ""
	}
	v, e := a.gcm().Open(nil, nil, b, nil)
	if e != nil {
		return ""
	}
	return string(v)
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func newOTP() string { b := make([]byte, 20); rand.Read(b); return b32.EncodeToString(b) }
func totp(secret string, step int64) string {
	k, e := b32.DecodeString(secret)
	if e != nil || len(k) == 0 {
		return ""
	}
	h := hmac.New(sha1.New, k)
	h.Write(binary.BigEndian.AppendUint64(nil, uint64(step)))
	b := h.Sum(nil)
	v := binary.BigEndian.Uint32(b[b[19]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}
func otpStep(secret, code string) int64 {
	for i := now()/30 - 1; i <= now()/30+1; i++ {
		if same(totp(secret, i), code) {
			return i
		}
	}
	return 0
}
func (a *app) second(enc, code string) bool {
	if enc == "" {
		return true
	}
	var n int64
	if step := otpStep(a.unseal(enc), code); step > 0 {
		r, e := a.db.Exec("update admin set last_step=? where last_step<?", step, step)
		if e == nil {
			n, _ = r.RowsAffected()
		}
	} else {
		r, e := a.db.Exec("delete from recovery where hash=?", digest(code))
		if e == nil {
			n, _ = r.RowsAffected()
		}
	}
	return n == 1
}
func (a *app) trusted(ip netip.Addr) bool {
	if proxy := a.proxyIP.Load(); proxy != nil && *proxy == ip {
		return true
	}
	for _, p := range a.proxies {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
func (a *app) ip(r *http.Request) netip.Addr {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip, _ := netip.ParseAddr(h)
	ip = ip.Unmap()
	if a.trusted(ip) {
		parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		for i := len(parts) - 1; i >= 0 && a.trusted(ip); i-- {
			v, e := netip.ParseAddr(strings.TrimSpace(parts[i]))
			if e != nil {
				break
			}
			ip = v.Unmap()
		}
	}
	return ip
}

type bucket struct {
	until int64
	n     int
}

func (a *app) allow(key string, n int) bool {
	a.limits.Lock()
	defer a.limits.Unlock()
	b := a.buckets[key]
	if b.until <= now() {
		b = bucket{now() + 60, 0}
	}
	if b.n >= n {
		return false
	}
	if len(a.buckets) >= 10000 {
		for k, v := range a.buckets {
			if v.until <= now() {
				delete(a.buckets, k)
			}
		}
		if len(a.buckets) >= 10000 {
			return false
		}
	}
	b.n++
	a.buckets[key] = b
	return true
}
func (a *app) cookieName(k string) string {
	if a.secure {
		return "__Host-" + k
	}
	return k
}
func (a *app) set(w http.ResponseWriter, k, v string, age int) {
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(k), Value: v, Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func (a *app) get(r *http.Request, k string) string {
	c, e := r.Cookie(a.cookieName(k))
	if e != nil {
		return ""
	}
	return c.Value
}
func (a *app) csrf(w http.ResponseWriter, r *http.Request) string {
	v := a.get(r, "csrf")
	if len(v) != 32 {
		v = token(24)
		a.set(w, "csrf", v, 0)
	}
	return mac(a.secret, v+"|"+a.get(r, "session"))
}
func (a *app) valid(w http.ResponseWriter, r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" && o != a.scheme+"://"+r.Host {
		return false
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if r.ParseMultipartForm(3<<20) != nil {
			return false
		}
	} else if r.ParseForm() != nil {
		return false
	}
	return same(a.csrf(w, r), r.PostFormValue("csrf"))
}
func (a *app) session(r *http.Request) string { return digest(a.get(r, "session")) }
func (a *app) rotate(w http.ResponseWriter, r *http.Request, all bool) {
	s := token(32)
	age := a.sessionHours * 3600
	tx, e := a.db.Begin()
	check(e)
	defer tx.Rollback()
	_, e = tx.Exec("delete from sessions where hash=? or ?", a.session(r), all)
	check(e)
	_, e = tx.Exec("insert into sessions values(?,?,?,?)", digest(s), now(), now()+int64(age), clip(r.UserAgent(), 120))
	check(e)
	check(tx.Commit())
	a.set(w, "session", s, age)
}
func (a *app) audit(actor, action, resource, result string) {
	if _, e := a.db.Exec("insert into audit(ts,actor,action,resource,result) values(?,?,?,?,?)", now(), actor, action, resource, result); e != nil {
		a.errors.Add(1)
	}
}
func (a *app) login(w http.ResponseWriter, r *http.Request) {
	d := page{}
	if r.Method == "POST" {
		if !a.valid(w, r) {
			a.fail(w, 403, "Sesi formulir berakhir")
			return
		}
		if !a.allow("login"+a.ip(r).String(), 8) || !a.allow("login", 60) {
			a.fail(w, 429, "Coba lagi dalam satu menit")
			return
		}
		var name, pass, otp string
		check(a.db.QueryRow("select name,pass,otp from admin").Scan(&name, &pass, &otp))
		if match(pass, r.PostFormValue("password")) && same(name, r.PostFormValue("username")) && a.second(otp, strings.TrimSpace(r.PostFormValue("code"))) {
			a.rotate(w, r, false)
			a.audit(name, "login", "", "ok")
			http.Redirect(w, r, "/admin", 303)
			return
		}
		a.audit("anonymous", "login", "", "failed")
		d["Error"] = "Nama pengguna, kata sandi, atau kode tidak valid."
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(401)
	}
	d["OTP"] = a.count("select count(*) from admin where otp!=''") > 0
	a.render(w, r, "login", d)
}
func (a *app) authorized(r *http.Request) bool {
	return a.count("select count(*) from sessions where hash=? and expires>?", a.session(r), now()) == 1
}
func (a *app) grant(w http.ResponseWriter, k, scope string) {
	a.set(w, k, a.seal(fmt.Sprintf("%d|%s", now()+900, scope)), 900)
}
func (a *app) granted(r *http.Request, k, scope string) bool {
	t, s, _ := strings.Cut(a.unseal(a.get(r, k)), "|")
	return integer(t) > now() && same(s, scope)
}
