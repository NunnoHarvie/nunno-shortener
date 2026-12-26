package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	qr "github.com/skip2/go-qrcode"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type page map[string]any

var titles = map[string]string{"": "Ringkasan", "links": "Tautan", "edit": "Editor tautan", "analytics": "Analitik", "live": "Aktivitas langsung", "tools": "UTM & CSV", "bio": "Halaman bio", "monitor": "Kesehatan tautan", "integrations": "Integrasi", "security": "Keamanan", "settings": "Pengaturan", "system": "Status sistem", "backups": "Cadangan", "audit": "Log audit", "qr": "Kode QR"}

func (a *app) templates() *template.Template {
	return template.Must(template.New("").Funcs(template.FuncMap{
		"asint": func(s string) int { return int(integer(s)) }, "nav": nav, "metric": metric, "json": encode, "date": a.date, "str": str, "short": a.short, "num": integer, "split": strings.Fields, "has": strings.Contains,
		"plus": func(x, y int) int { return x + y }, "minus": func(x, y int64) int64 { return x - y },
		"pct": func(x string, y int64) int64 {
			if y == 0 {
				return 0
			}
			return integer(x) * 100 / y
		},
		"color": func(s string) template.CSS {
			if colorRE.MatchString(s) {
				return template.CSS(s)
			}
			return "#4856dc"
		},
		"local": func(i int64) string {
			if i <= 0 {
				return ""
			}
			return time.Unix(i, 0).In(a.loc).Format("2006-01-02T15:04")
		},
		"stamp": func(i string) string { return a.date(integer(i)) },
		"fmt":   func(v any) string { return fmt.Sprint(v) },
		"otpimg": func(s string) template.URL {
			b, e := qr.Encode(s, qr.Medium, 240)
			check(e)
			return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(b))
		},
		"param": func(q url.Values, k, v string) string {
			p, _ := url.ParseQuery(q.Encode())
			p.Set(k, v)
			return "?" + p.Encode()
		},
	}).ParseFS(files, "web/*.html"))
}
func (a *app) render(w http.ResponseWriter, r *http.Request, name string, d page) {
	if r != nil {
		d["CSRF"] = a.csrf(w, r)
		d["Q"] = r.URL.Query()
		d["Retention"] = a.retention
		d["Enabled"] = a.analytics
		d["Origin"] = a.scheme + "://" + r.Host
	}
	d["Brand"] = a.brand.Load()
	d["DBIP"] = a.dbip
	d["Base"] = a.base
	d["Hosts"] = a.hosts
	d["TZ"] = a.loc.String()
	d["Scheme"] = a.scheme
	var buf bytes.Buffer
	if e := a.tpl.ExecuteTemplate(&buf, name, d); e != nil {
		fmt.Println("template error", name, e)
		http.Error(w, "Halaman tidak dapat dimuat", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(buf.Bytes())
}
func (a *app) fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	a.render(w, nil, "failure", page{"Code": code, "Message": msg})
}
func (a *app) dashboard(w http.ResponseWriter, r *http.Request) {
	tab := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/admin"), "/")
	q := r.URL.Query()
	id := integer(q.Get("id"))
	var user string
	check(a.db.QueryRow("select name from admin").Scan(&user))
	d := page{"Tab": tab, "Title": titles[tab], "User": user, "Page": pageNum(q), "Today": time.Now().In(a.loc).Format("02 Jan 2006"), "Session": a.session(r)}
	if r.Method == "POST" {
		if !a.allow("action"+a.session(r), 90) {
			a.fail(w, 429, "Tunggu satu menit")
			return
		}
		next, e := a.action(w, r, d, user)
		if e != nil {
			a.fail(w, 422, e.Error())
			return
		}
		if next == "issued" {
			return
		}
		if next != "" {
			if next != "/login" {
				sep := "?"
				if strings.Contains(next, "?") {
					sep = "&"
				}
				next += sep + "ok=1"
			}
			http.Redirect(w, r, next, 303)
			return
		}
	}
	switch tab {
	case "":
		d["Total"] = a.count("select count(*) from links where deleted=0")
		d["Active"] = a.count("select count(*) from links where deleted=0 AND enabled AND starts<=unixepoch() AND (ends=0 OR ends>unixepoch()) AND (cap=0 OR cap>used)")
		d["Clicks"] = a.count("select coalesce(sum(clicks),0) from links where deleted=0")
		d["R"] = a.report(q, false)
		d["Daily"] = a.dailyStats()
	case "links":
		items, n := a.listing(q)
		d["Items"] = items
		d["Total"] = n
		d["More"] = int64(pageNum(q)*25) < n
		d["Folders"] = a.query("select distinct folder from links where folder!='' order by folder limit 100")
	case "edit", "qr":
		l := &Link{Enabled: true, Options: Options{Redirect: 302}}
		if id > 0 {
			var e error
			l, e = a.byID(id)
			if e != nil {
				a.fail(w, 404, "Tautan tidak ditemukan")
				return
			}
			d["Share"] = a.query("select expires from shares where link=?", id)
			d["History"] = a.query("select ts,status,code from history where link=? order by id desc limit 20", id)
		}
		if tab == "qr" && id > 0 && q.Get("image") != "" {
			a.qr(w, r, l)
			return
		}
		if tab == "qr" && id == 0 {
			d["Choices"] = a.query("select id,domain,alias from links where deleted=0 order by id desc limit 500")
		}
		if draft, ok := d["Draft"]; ok {
			l = draft.(*Link)
		}
		d["L"] = l
	case "analytics":
		d["R"] = a.report(q, true)
		d["Choices"] = a.query("select id,domain,alias from links order by id desc limit 300")
	case "live":
		d["Recent"] = a.query("select ts,alias,country,city,device,browser,os,source,e.domain,kind,result from events e join links l on l.id=e.link order by ts desc limit 40")
	case "report":
		a.exportReport(w, r)
		return
	case "csv":
		export(w, a.query("select alias,dest,title,folder,tags,clicks,domain from links where deleted=0 order by id"), "alias dest title folder tags clicks domain")
		return
	case "tools":
		d["Presets"] = a.query("select substr(k,8) name,v from settings where k like 'preset:%'")
	case "bio":
		d["Pages"] = a.query("select alias,published,(select count(*) from events where bio=alias and result=200) views from bio")
		var b Bio
		var raw string
		if a.db.QueryRow("select config from bio where alias=?", q.Get("alias")).Scan(&raw) == nil {
			check(decode(raw, &b))
			d["BioHits"] = a.query("select substr(bio,instr(bio,'#')+1) target,count(*) n from events where substr(bio,1,instr(bio,'#')-1)=? and result=302 group by bio", b.Alias)
		} else {
			b.Accent = "#4856dc"
			b.Background = "#f4f5fb"
		}
		d["B"] = b
	case "monitor":
		d["Items"], _ = a.listing(q)
		d["More"] = a.count("select count(*) from links where deleted=0") > int64(pageNum(q)*25)
		d["Interval"] = a.interval
		d["Health"] = a.healthChecks
	case "openapi":
		b, _ := files.ReadFile("docs/openapi.yaml")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(b)
		return
	case "integrations":
		d["Keys"] = a.query("select id,name,scopes,expires from keys")
		d["Hooks"] = a.query("select id,events,enabled from hooks")
		d["Topics"] = strings.Fields(topics)
		d["Delivery"] = a.query("select id,hook,status,ts,attempt from deliveries order by ts desc limit 40")
	case "security":
		d["Sessions"] = a.query("select hash,agent,created,expires from sessions where expires>?", now())
		d["OTP"] = a.count("select count(*) from admin where otp!=''") > 0
	case "settings":
		d["Admin"] = a.admin
		d["Blocked"] = a.blocked
		d["Retention"] = a.retention
		d["Analytics"] = a.analytics
		d["City"], d["ASN"] = a.geoStatus()
	case "audit":
		where := " where instr(lower(action||' '||actor||' '||resource),lower(?))>0 and (?='' or result=?)"
		args := []any{q.Get("q"), q.Get("result"), q.Get("result")}
		d["Audit"] = a.query("select * from audit"+where+" order by id desc limit 40 offset ?", append(args, (pageNum(q)-1)*40)...)
		d["More"] = a.count("select count(*) from audit"+where, args...) > int64(pageNum(q)*40)
	case "system":
		stats := a.metrics()
		if a.coolifyProxy {
			stats["Proxy Coolify"] = a.proxyStatus(r)
		}
		d["Stats"] = stats
		d["Alerts"] = a.query("select ts,resource from audit where action='traffic.anomaly' order by id desc limit 10")
	case "backups":
		if s := q.Get("download"); s != "" && filepath.IsLocal(s) && a.count("select count(*) from backups where name=?", s) == 1 {
			w.Header().Set("Content-Disposition", "attachment")
			http.ServeFile(w, r, filepath.Join(a.dir, "backups", s))
			return
		}
		d["Backups"] = a.query("select * from backups order by ts desc")
		d["Schedule"] = a.backup
		d["Hours"] = a.backupHours
		d["Days"] = a.backupDays
	default:
		a.fail(w, 404, "Halaman tidak ditemukan")
		return
	}
	a.render(w, r, "dashboard", d)
}
func (a *app) metrics() map[string]any {
	city, asn := a.geoStatus()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	up := time.Since(a.started)
	var size int64
	filepath.WalkDir(a.dir, func(_ string, f fs.DirEntry, e error) error {
		if e == nil && !f.IsDir() {
			if s, e := f.Info(); e == nil {
				size += s.Size()
			}
		}
		return nil
	})
	st, _ := os.Stat(a.path)
	return map[string]any{"Versi": version, "Go": runtime.Version(), "Uptime": up.Round(time.Second), "Heap MiB": m.Alloc >> 20, "CPU cgroup": a.cpuLoad(), "RSS": rss(), "Worker webhook": a.date(a.hookTick.Load()), "Worker monitor": a.date(a.checkTick.Load()), "Worker perawatan": a.date(a.maintenanceTick.Load()), "Error internal (%)": fmt.Sprintf("%.3f", 100*float64(a.errors.Load())/float64(max(1, a.requests.Load()))), "Goroutine": runtime.NumGoroutine(), "Penyimpanan MiB": size >> 20, "SQLite KiB": st.Size() >> 10, "Tautan": a.count("select count(*) from links"), "Event": a.count("select count(*) from events"), "Request/detik": fmt.Sprintf("%.2f", float64(a.requests.Load())/up.Seconds()), "Redirect rata-rata µs": a.nanos.Load() / max(1, a.redirects.Load()) / 1000, "Cache hit": a.hits.Load(), "Error internal": a.errors.Load(), "Antrean analitik": len(a.queue), "Event hilang": a.dropped.Load(), "Batch": a.batches.Load(), "Worker analitik": a.date(a.workerTick.Load()), "Webhook pending": a.count("select count(*) from deliveries where due>0") + int64(len(a.jobs)), "Webhook hilang": a.lostHooks.Load(), "Backup": a.date(a.count("select coalesce(max(ts),0) from backups")), "Pemeriksaan": a.date(a.count("select coalesce(max(checked),0) from links")), "City": city, "ASN": asn}
}

func nav(key, tab string) page {
	icon := key
	if key == "home" {
		key = ""
	}
	return page{"Key": key, "Icon": icon, "Active": key == tab || tab == "edit" && key == "links", "Label": titles[key]}
}
func metric(icon, label string, value any) page {
	return page{"Icon": icon, "Label": label, "Value": value}
}
func cpuMicros() int64 {
	v, _ := os.ReadFile("/sys/fs/cgroup/cpu.stat")
	for _, line := range strings.Split(string(v), "\n") {
		if s, ok := strings.CutPrefix(line, "usage_usec "); ok {
			return integer(s)
		}
	}
	return 0
}
func (a *app) cpuLoad() string {
	if a.cpuBase <= 0 {
		return "N/A"
	}
	return fmt.Sprintf("%.1f%%", float64(cpuMicros()-a.cpuBase)/1e4/time.Since(a.started).Seconds())
}
func rss() string {
	v, _ := os.ReadFile("/proc/self/status")
	for _, line := range strings.Split(string(v), "\n") {
		if s, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			return strings.TrimSpace(s)
		}
	}
	return "N/A"
}
func (a *app) dailyStats() row {
	t := time.Now().In(a.loc)
	date := func(n int) string { return t.AddDate(0, 0, -n).Format("2006-01-02") }
	return a.query("select coalesce(sum(hits*(day=?)),0) today,coalesce(sum(hits*(day=?)),0) yesterday,coalesce(sum(hits*(day>=?)),0) week,coalesce(sum(hits),0) month from daily where day>=?", date(0), date(1), date(6), date(29))[0]
}
