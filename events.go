package main

import (
	"context"
	"fmt"
	mm "github.com/oschwald/maxminddb-golang/v2"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type event struct {
	Link, TS                                                             int64
	IP                                                                   netip.Addr
	Result                                                               int
	UA, Language, Ref, Query, Domain, Kind, Target, Rule, Variant, Bio   string
	Country, Code, Continent, Region, City, ASN, Org, ISP                string
	Lat, Lon                                                             float64
	Device, OS, Browser, Version, OSVer, Maker, Model, Arch, App, Source string
	UTM, Medium, Campaign, Term, Content, CID                            string
}

func clip(v string, n int) string {
	if len(v) > n {
		v = v[:n]
		for len(v) > 0 && !utf8.ValidString(v) {
			v = v[:len(v)-1]
		}
	}
	return v
}
func geoOpen(path string) *mm.Reader {
	db, e := mm.Open(path)
	if e != nil {
		slog.Warn("GeoIP unavailable", "file", path)
		return nil
	}
	return db
}
func geoInfo(db *mm.Reader) string {
	if db == nil {
		return "Tidak tersedia"
	}
	return fmt.Sprint(db.Metadata.DatabaseType, " • ", time.Unix(int64(db.Metadata.BuildEpoch), 0).UTC().Format("2006-01-02"))
}

type place struct {
	Names map[string]string `maxminddb:"names"`
	Code  string            `maxminddb:"iso_code"`
}
type geo struct {
	Country   place   `maxminddb:"country"`
	City      place   `maxminddb:"city"`
	Continent place   `maxminddb:"continent"`
	Regions   []place `maxminddb:"subdivisions"`
	Location  struct {
		Lat float64 `maxminddb:"latitude"`
		Lon float64 `maxminddb:"longitude"`
	} `maxminddb:"location"`
	Number uint   `maxminddb:"autonomous_system_number"`
	Org    string `maxminddb:"autonomous_system_organization"`
	ISP    string `maxminddb:"isp"`
}

func anyIn(s string, terms ...string) bool {
	for _, v := range terms {
		if strings.Contains(s, v) {
			return true
		}
	}
	return false
}
func classify(ua string) string {
	s := strings.ToLower(ua)
	switch {
	case anyIn(s, "facebookexternalhit", "twitterbot", "slackbot", "whatsapp/", "telegrambot", "discordbot", "linkedinbot", "preview", "unfurl", "skypeuripreview"):
		return "Preview"
	case anyIn(s, "googlebot", "bingbot", "crawler", "spider", "yandexbot", "baiduspider"):
		return "Crawler"
	case anyIn(s, "bot", "curl/", "wget/", "python-requests", "go-http-client", "headless", "monitor", "scanner"):
		return "Bot"
	default:
		return "Human"
	}
}

var osPattern = regexp.MustCompile("(?i)(windows nt |android |os |mac os x )([0-9._]+)")
var androidPattern = regexp.MustCompile("Android [^;)]*; ([^;)]+)")
var browsers = []struct{ mark, name string }{{"samsungbrowser/", "Samsung Internet"}, {"edg/", "Microsoft Edge"}, {"edga/", "Microsoft Edge"}, {"opr/", "Opera"}, {"firefox/", "Firefox"}, {"fxios/", "Firefox"}, {"chrome/", "Google Chrome"}, {"crios/", "Google Chrome"}, {"version/", "Safari"}}
var sources = []struct{ name, host, mark string }{
	{"Instagram", "instagram.com", "instagram"}, {"WhatsApp", "whatsapp.com", "whatsapp"}, {"TikTok", "tiktok.com", "musical_ly"}, {"Messenger", "messenger.com", "messenger"}, {"Facebook", "facebook.com", "fbav"}, {"Telegram", "t.me", "telegram"}, {"Discord", "discord.com", "discord"}, {"X/Twitter", "t.co", "twitter"}, {"X/Twitter", "x.com", "twitterbot"}, {"X/Twitter", "twitter.com", "twitter "}, {"Threads", "threads.net", "threads"}, {"Reddit", "reddit.com", "reddit"}, {"LinkedIn", "linkedin.com", "linkedin"}, {"YouTube", "youtube.com", "youtube"}, {"YouTube", "youtu.be", "youtube/"}, {"Google Search", "google.com", "gsa/"}, {"Bing", "bing.com", "bingbot"}, {"Other search", "duckduckgo.com", "duckduckgo/"}, {"Other search", "yahoo.com", "yahoo!"}}

func (a *app) enrich(e *event) {
	a.clientSignals(e)
	a.locate(e)
}
func (a *app) clientSignals(e *event) {
	if e.Kind != "" {
		return
	}
	e.Kind = classify(e.UA)
	s := strings.ToLower(e.UA)
	e.Device = "Unknown"
	e.OS = "Unknown"
	e.Browser = "Unknown"
	e.Country = "Unknown"
	if s != "" {
		e.Device = "Other"
		e.OS = "Other"
		e.Browser = "Other"
	}
	switch {
	case anyIn(s, "ipad", "tablet") || strings.Contains(s, "android") && !strings.Contains(s, "mobile"):
		e.Device = "Tablet"
	case anyIn(s, "mobile", "iphone", "ipod"):
		e.Device = "Mobile"
	case anyIn(s, "windows", "macintosh", "linux", "cros"):
		e.Device = "Desktop"
	}
	for _, x := range [][2]string{{"ipad", "iPadOS"}, {"iphone", "iOS"}, {"android", "Android"}, {"windows", "Windows"}, {"mac os", "macOS"}, {"cros", "ChromeOS"}, {"linux", "Linux"}} {
		if strings.Contains(s, x[0]) {
			e.OS = x[1]
			break
		}
	}
	if m := osPattern.FindStringSubmatch(s); len(m) > 1 {
		e.OSVer = strings.ReplaceAll(m[2], "_", ".")
	}
	if e.Model == "" {
		if m := androidPattern.FindStringSubmatch(e.UA); len(m) > 1 {
			e.Model = clip(strings.Split(m[1], " Build/")[0], 60)
		}
	}
	if anyIn(s, "iphone", "ipad", "macintosh") {
		e.Maker = "Apple"
	} else if strings.Contains(s, "samsung") || strings.HasPrefix(e.Model, "SM-") {
		e.Maker = "Samsung"
	}
	if e.Arch == "" {
		for _, x := range []string{"x86_64", "arm64", "aarch64", "x64", "i686"} {
			if strings.Contains(s, x) {
				e.Arch = x
				break
			}
		}
	}
	for _, x := range browsers {
		if _, v, ok := strings.Cut(s, x.mark); ok {
			e.Browser = x.name
			e.Version = clip(strings.Split(v, " ")[0], 24)
			break
		}
	}
	ref, _ := url.Parse(e.Ref)
	host := ""
	if ref != nil {
		host = strings.ToLower(ref.Hostname())
	}
	e.Source = "Direct/Unknown"
	if host != "" {
		e.Source = "Other websites"
	}
	for _, x := range sources {
		if host == x.host || strings.HasSuffix(host, "."+x.host) {
			e.Source = x.name
			break
		}
	}
	for _, x := range sources {
		if strings.Contains(s, x.mark) {
			e.App = x.name
			if e.Source == "Direct/Unknown" {
				e.Source = x.name
			}
			break
		}
	}
	if e.App != "" && e.Kind == "Human" {
		e.Browser = "In-app · " + e.App
	}
	q, _ := url.ParseQuery(e.Query)
	if e.Target != "" {
		if u, err := url.Parse(e.Target); err == nil {
			for k, v := range u.Query() {
				if !q.Has(k) {
					q[k] = v
				}
			}
		}
	}
	for k, p := range map[string]*string{"source": &e.UTM, "medium": &e.Medium, "campaign": &e.Campaign, "content": &e.Content, "term": &e.Term, "id": &e.CID} {
		*p = clip(q.Get("utm_"+k), 100)
	}
	if e.UTM != "" {
		e.Source = e.UTM
	}
}
func (a *app) locate(e *event) {
	a.geoMu.RLock()
	defer a.geoMu.RUnlock()
	var g geo
	if a.city != nil && a.city.Lookup(e.IP).Decode(&g) == nil && g.Country.Code != "" {
		e.Country = g.Country.Names["en"]
		e.Code = g.Country.Code
		e.City = g.City.Names["en"]
		e.Continent = g.Continent.Names["en"]
		if len(g.Regions) > 0 {
			e.Region = g.Regions[0].Names["en"]
		}
		e.Lat = g.Location.Lat
		e.Lon = g.Location.Lon
	}
	if a.asn != nil && a.asn.Lookup(e.IP).Decode(&g) == nil && g.Number != 0 {
		e.ASN = fmt.Sprint(g.Number)
		e.Org = g.Org
		e.ISP = g.ISP
	}
}
func (a *app) event(r *http.Request, id int64, code int, target, rule, variant string) event {
	return event{TS: now(), Link: id, Result: code, Target: target, Rule: rule, Variant: variant, Domain: strings.ToLower(r.Host), IP: a.ip(r), UA: clip(r.UserAgent(), 512), Language: clip(strings.Split(r.Header.Get("Accept-Language"), ",")[0], 24), Ref: clip(r.Referer(), 512), Query: clip(r.URL.RawQuery, 2048), Model: clip(strings.Trim(r.Header.Get("Sec-CH-UA-Model"), "\""), 64), Arch: clip(r.Header.Get("Sec-CH-UA-Arch"), 32)}
}
func (a *app) record(r *http.Request, id int64, code int, bio string) {
	if r.Method == "HEAD" {
		return
	}
	e := a.event(r, id, code, "", "", "")
	e.Bio = bio
	a.enqueue(e)
}
func (a *app) enqueue(e event) {
	if !a.analytics {
		return
	}
	select {
	case a.queue <- e:
	default:
		a.dropped.Add(1)
	}
}
func (a *app) collect(ctx context.Context) {
	tick := time.NewTicker(350 * time.Millisecond)
	defer tick.Stop()
	b := make([]event, 0, 128)
	flush := func() {
		if len(b) > 0 {
			if err := a.batch(b); err != nil {
				slog.Error("analytics batch failed", "count", len(b))
				a.dropped.Add(int64(len(b)))
			}
			clear(b)
			b = b[:0]
		}
		a.workerTick.Store(now())
	}
	for {
		select {
		case e := <-a.queue:
			b = append(b, e)
			if len(b) == cap(b) {
				flush()
			}
		case <-tick.C:
			flush()
		case <-ctx.Done():
			for len(a.queue) > 0 {
				b = append(b, <-a.queue)
				if len(b) == cap(b) {
					flush()
				}
			}
			flush()
			return
		}
	}
}
func (a *app) batch(b []event) error {
	for i := range b {
		a.enrich(&b[i])
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare("INSERT INTO events(link,ts,visitor,domain,kind,result,rule,variant,target,country,code,continent,region,city,lat,lon,asn,org,isp,device,os,browser,language,model,maker,arch,osver,version,source,medium,campaign,utm,content,term,cid,bio) VALUES(" + strings.Repeat("?,", 35) + "?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	counts := map[int64]int64{}
	days := map[struct {
		day string
		id  int64
	}]int{}
	for _, e := range b {
		var id any
		if e.Link > 0 {
			id = e.Link
		}
		target := ""
		if u, er := url.Parse(e.Target); er == nil {
			target = u.Hostname()
		}
		_, err = stmt.Exec(id, e.TS, mac(a.salt, e.IP.String()+"|"+e.UA)[:32], e.Domain, e.Kind, e.Result, e.Rule, e.Variant, target, e.Country, e.Code, e.Continent, e.Region, e.City, e.Lat, e.Lon, e.ASN, e.Org, e.ISP, e.Device, e.OS, e.Browser, e.Language, e.Model, e.Maker, e.Arch, e.OSVer, e.Version, e.Source, e.Medium, e.Campaign, e.UTM, e.Content, e.Term, e.CID, e.Bio)
		if err != nil {
			if strings.Contains(err.Error(), "FOREIGN KEY") {
				a.dropped.Add(1)
				continue
			}
			return err
		}
		if e.Link > 0 && e.Result >= 300 {
			counts[e.Link]++
			days[struct {
				day string
				id  int64
			}{time.Unix(e.TS, 0).In(a.loc).Format("2006-01-02"), e.Link}]++
		}
	}
	for k, n := range days {
		if _, err = tx.Exec("insert into daily values(?,?,?) on conflict(day,link) do update set hits=hits+excluded.hits", k.day, k.id, n); err != nil {
			return err
		}
	}
	var milestones []string
	for id, n := range counts {
		var total int64
		var alias string
		if err = tx.QueryRow("update links set clicks=clicks+?,last=? where id=? returning clicks,alias", n, now(), id).Scan(&total, &alias); err != nil {
			return err
		}
		if total/int64(a.milestone) > (total-n)/int64(a.milestone) {
			milestones = append(milestones, alias)
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for _, alias := range milestones {
		a.notify("click.milestone", alias)
	}
	a.batches.Add(1)
	return nil
}
