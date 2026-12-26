package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type Condition struct{ Field, Value string }
type Rule struct {
	Name, URL, Op string
	Disabled      bool
	Conditions    []Condition
}
type Variant struct {
	Name, URL string
	Weight    int
	Disabled  bool
}
type Options struct {
	Redirect                                           int
	Notes, Fallback, Forward, Allow, Collision, Domain string
	AutoFallback, Sticky, Preview                      bool
	PreviewTitle, Description, Image                   string
	ExperimentStart, ExperimentEnd                     int64
	Rules                                              []Rule
	Variants                                           []Variant
}
type Link struct {
	ID                                                                                          int64
	Alias, Dest, Title, Folder, Tags                                                            string
	Fav, Enabled, Deleted                                                                       bool
	Starts, Ends, Cap, Used, Created, Updated, Clicks, Last, Checked, Healthy, Failures, Unique int64
	Status                                                                                      string
	Protected                                                                                   bool
	pass                                                                                        string
	Options
}

const selectLink = "SELECT id,alias,dest,title,folder,tags,fav,enabled,deleted,starts,ends,cap,used,pass,opts,created,updated,clicks,last,checked,healthy,failures,status FROM links"

type scanner interface{ Scan(...any) error }

func readLink(row scanner) (*Link, error) {
	l := new(Link)
	var raw string
	e := row.Scan(&l.ID, &l.Alias, &l.Dest, &l.Title, &l.Folder, &l.Tags, &l.Fav, &l.Enabled, &l.Deleted, &l.Starts, &l.Ends, &l.Cap, &l.Used, &l.pass, &raw, &l.Created, &l.Updated, &l.Clicks, &l.Last, &l.Checked, &l.Healthy, &l.Failures, &l.Status)
	if e == nil {
		e = decode(raw, &l.Options)
	}
	l.Protected = l.pass != ""
	return l, e
}
func encode(v any) string          { b, e := json.Marshal(v); check(e); return string(b) }
func decode(s string, v any) error { return json.Unmarshal([]byte(s), v) }
func (a *app) byID(id int64) (*Link, error) {
	return readLink(a.db.QueryRow(selectLink+" WHERE id=?", id))
}
func (a *app) stripe(s string) *sync.RWMutex {
	var i byte
	for j := range len(s) {
		i = i*31 + s[j]
	}
	return &a.stripes[i%128]
}
func (a *app) invalidate(alias string) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	// A write can retire a shared route cached under any allowed host.
	for _, host := range a.hosts {
		delete(a.cache, strings.ToLower(host)+"/"+alias)
	}
}

// Caller holds the alias stripe until the redirect decision is committed.
func (a *app) resolve(host, alias string) (*Link, error) {
	host = strings.ToLower(host)
	s := host + "/" + alias
	a.cacheMu.RLock()
	l := a.cache[s]
	a.cacheMu.RUnlock()
	if l != nil {
		a.hits.Add(1)
		return l, nil
	}
	l, e := readLink(a.lookup.QueryRow(alias, host))
	if e != nil {
		return nil, e
	}
	// Reapply domain policy after a configuration change, before caching.
	if !a.destination(l.Dest) {
		l.Enabled = false
	}
	for _, rule := range l.Rules {
		if !a.destination(rule.URL) {
			l.Enabled = false
		}
	}
	for _, v := range l.Variants {
		if !a.destination(v.URL) {
			l.Enabled = false
		}
	}
	if l.Fallback != "" && !a.destination(l.Fallback) {
		l.Fallback = ""
	}
	if a.cacheSize > 0 {
		a.cacheMu.Lock()
		if len(a.cache) >= a.cacheSize {
			for k := range a.cache {
				delete(a.cache, k)
				break
			}
		}
		a.cache[s] = l
		a.cacheMu.Unlock()
	}
	return l, nil
}

var digits = regexp.MustCompile("^[0-9]{1,16}$")
var aliasRE = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")
var domainRE = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")
var colorRE = regexp.MustCompile("^#[a-fA-F0-9]{6}$")
var assetRE = regexp.MustCompile("^/uploads/[a-zA-Z0-9_-]{24}\\.png$")

func validAlias(s string) bool {
	return aliasRE.MatchString(s) && !slices.Contains(strings.Fields("admin api assets uploads login logout healthz readyz metrics bio share privacy qr favicon robots"), strings.ToLower(s))
}
func randomAlias(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		v, e := rand.Int(rand.Reader, big.NewInt(62))
		check(e)
		b[i] = alphabet[v.Int64()]
	}
	return string(b)
}
func (a *app) destination(s string) bool {
	if len(s) > 4096 || strings.ContainsAny(s, " \t\n\r\\") {
		return false
	}
	u, e := url.Parse(s)
	if e != nil || u.User != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if p := u.Port(); p != "" && (integer(p) < 1 || integer(p) > 65535) {
		return false
	}
	if _, e = url.ParseQuery(u.RawQuery); e != nil {
		return false
	}
	h := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if len(h) > 253 {
		return false
	}
	if ip, e := netip.ParseAddr(h); e != nil {
		for _, l := range strings.Split(h, ".") {
			if !domainRE.MatchString(l) {
				return false
			}
		}
	} else if ip.Zone() != "" {
		return false
	}
	for _, v := range a.hosts {
		b, _ := url.Parse("https://" + v)
		if strings.EqualFold(b.Hostname(), h) {
			return false
		}
	}
	for _, v := range a.blocked {
		if h == v || strings.HasSuffix(h, "."+v) {
			return false
		}
	}
	return true
}
func (a *app) validate(l *Link) error {
	if !validAlias(l.Alias) {
		return errors.New("Alias tidak valid atau dicadangkan")
	}
	if l.Domain == "" {
		u, _ := url.Parse(a.base)
		l.Domain = u.Host
	}
	l.Domain = strings.ToLower(l.Domain)
	if !a.allowed(l.Domain) || !a.destination(l.Dest) || l.Fallback != "" && !a.destination(l.Fallback) {
		return errors.New("Periksa URL, domain, dan daftar blokir")
	}
	if l.Cap < 0 || l.Starts < 0 || l.Ends < 0 || l.Ends > 0 && l.Ends <= l.Starts || l.ExperimentEnd > 0 && l.ExperimentEnd <= l.ExperimentStart {
		return errors.New("Rentang waktu atau batas klik tidak valid")
	}
	if l.Redirect == 0 {
		l.Redirect = 302
	}
	if !slices.Contains([]int{301, 302, 307, 308}, l.Redirect) || !slices.Contains([]string{"", "off", "all", "allow"}, l.Forward) || !slices.Contains([]string{"", "preserve", "replace", "append"}, l.Collision) {
		return errors.New("Opsi redirect tidak valid")
	}
	if l.Image != "" && !assetRE.MatchString(l.Image) || len(l.Title) > 240 || len(l.Folder) > 128 || len(l.Tags) > 500 || len(encode(l.Options)) > 65536 || len(l.Rules) > 32 || len(l.Variants) > 20 {
		return errors.New("Data terlalu panjang atau gambar tidak valid")
	}
	seen := map[string]bool{}
	for _, r := range l.Rules {
		if !a.destination(r.URL) || r.Name == "" || seen[r.Name] || len(r.Conditions) == 0 || len(r.Conditions) > 16 || r.Op != "AND" && r.Op != "OR" {
			return errors.New("Aturan tidak valid")
		}
		seen[r.Name] = true
		for _, c := range r.Conditions {
			if (!slices.Contains(strings.Fields("country region device os browser language app source time day date domain"), c.Field) && !strings.HasPrefix(c.Field, "query.") && !strings.HasPrefix(c.Field, "utm_")) || c.Value == "" {
				return fmt.Errorf("Kondisi tidak valid %s", c.Field)
			}
			if c.Field == "time" || c.Field == "date" {
				x, y, _ := strings.Cut(c.Value, "/")
				layout := "15:04"
				if c.Field == "date" {
					layout = "2006-01-02"
				}
				_, e := time.Parse(layout, x)
				_, f := time.Parse(layout, y)
				if e != nil || f != nil {
					return errors.New("Gunakan awal/akhir untuk waktu atau tanggal")
				}
			}
		}
	}
	sum := 0
	seen = map[string]bool{}
	for _, v := range l.Variants {
		if !a.destination(v.URL) || v.Name == "" || seen[v.Name] || v.Weight < 1 || v.Weight > 100 {
			return errors.New("Varian tidak valid")
		}
		seen[v.Name] = true
		if !v.Disabled {
			sum += v.Weight
		}
	}
	if len(l.Variants) > 0 && sum != 100 {
		return errors.New("Jumlah bobot aktif harus 100")
	}
	return nil
}
func (a *app) save(l *Link, password string, clear bool, actor string) error {
	if l.Alias == "" && l.ID == 0 {
		l.Alias = randomAlias(a.aliasLen)
	}
	if e := a.validate(l); e != nil {
		return e
	}
	if password != "" {
		if len(password) > 72 || len(password) < 6 {
			return errors.New("Kata sandi tautan harus 6–72 byte")
		}
		l.pass = hash(password)
	} else if clear {
		l.pass = ""
	}
	a.changes.Lock()
	defer a.changes.Unlock()
	var old *Link
	var e error
	if l.ID > 0 {
		old, e = a.byID(l.ID)
		if e != nil {
			return e
		}
		if l.Updated != old.Updated {
			return errors.New("Data berubah, muat ulang")
		}
		if password == "" && !clear {
			l.pass = old.pass
		}
	}
	m := a.stripe(l.Alias)
	m.Lock()
	defer m.Unlock()
	if old != nil {
		n := a.stripe(old.Alias)
		if n != m {
			n.Lock()
			defer n.Unlock()
		}
		defer a.invalidate(old.Alias)
	}
	defer a.invalidate(l.Alias)
	t := max(time.Now().UnixMilli(), l.Updated+1)
	args := []any{l.Alias, l.Dest, l.Title, l.Folder, l.Tags, l.Fav, l.Enabled, l.Deleted, l.Starts, l.Ends, l.Cap, l.pass, encode(l.Options), t}
	action := "link.updated"
	if old == nil {
		action = "link.created"
		var res sql.Result
		res, e = a.db.Exec("insert into links(alias,dest,title,folder,tags,fav,enabled,deleted,starts,ends,cap,pass,opts,updated,created) values(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", append(args, now())...)
		if e == nil {
			l.ID, _ = res.LastInsertId()
		}
	} else {
		if old.Deleted != l.Deleted {
			action = "link.restored"
			if l.Deleted {
				action = "link.deleted"
			}
		}
		_, e = a.db.Exec("update links set alias=?,dest=?,title=?,folder=?,tags=?,fav=?,enabled=?,deleted=?,starts=?,ends=?,cap=?,pass=?,opts=?,updated=?,checked=case when dest!=? then 0 else checked end,healthy=case when dest!=? then 0 else healthy end,failures=case when dest!=? then 0 else failures end,status=case when dest!=? then 'Unknown' else status end,expired_sent=case when ends!=? then 0 else expired_sent end where id=?", append(args, l.Dest, l.Dest, l.Dest, l.Dest, l.Ends, l.ID)...)
	}
	if e != nil {
		if strings.Contains(e.Error(), "UNIQUE constraint failed: links.alias, links.domain") {
			return fmt.Errorf("Alias /%s sudah dipakai di %s. Periksa juga Sampah.", l.Alias, l.Domain)
		}
		return errors.New("Penyimpanan tautan gagal")
	}
	l.Updated = t
	l.Protected = l.pass != ""
	a.audit(actor, action, l.Alias, "ok")
	a.notify(action, l.Alias)
	return nil
}
func (a *app) purge(l *Link, actor string) error {
	a.changes.Lock()
	defer a.changes.Unlock()
	m := a.stripe(l.Alias)
	m.Lock()
	defer m.Unlock()
	defer a.invalidate(l.Alias)
	res, e := a.db.Exec("delete from links where id=? and alias=? and deleted=1", l.ID, l.Alias)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("Pindahkan ke sampah terlebih dahulu")
	}
	a.audit(actor, "link.purged", l.Alias, "ok")
	return nil
}
func (l Link) State() string {
	switch {
	case l.Deleted:
		return "Dihapus"
	case !l.Enabled:
		return "Nonaktif"
	case l.Starts > now():
		return "Terjadwal"
	case l.Ends > 0 && l.Ends <= now():
		return "Kedaluwarsa"
	case l.Cap > 0 && l.Used >= l.Cap:
		return "Batas tercapai"
	}
	return "Aktif"
}
func (l Link) Remaining() int64     { return max(0, l.Cap-l.Used) }
func (a *app) short(l *Link) string { return a.scheme + "://" + l.Domain + "/" + l.Alias }
