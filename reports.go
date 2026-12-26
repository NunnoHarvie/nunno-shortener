package main

import (
	"encoding/csv"
	"fmt"
	"github.com/go-pdf/fpdf"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type row map[string]string
type rows []row

func (a *app) query(q string, args ...any) rows {
	rs, e := a.db.Query(q, args...)
	check(e)
	defer rs.Close()
	cols, e := rs.Columns()
	check(e)
	out := rows{}
	for rs.Next() {
		v := make([]any, len(cols))
		p := make([]any, len(cols))
		for i := range v {
			p[i] = &v[i]
		}
		check(rs.Scan(p...))
		m := row{}
		for i, s := range cols {
			if v[i] != nil {
				m[s] = fmt.Sprint(v[i])
			}
		}
		out = append(out, m)
	}
	check(rs.Err())
	return out
}

type report struct {
	From, To, Step                                             string
	Clicks, Unique, Returning, Humans, Previous, Previews, New int64
	Series, Top, Recent, Heat                                  rows
	Groups                                                     map[string]rows
}

func (a *app) date(t int64) string {
	if t == 0 {
		return "—"
	}
	if t > 1e12 {
		t /= 1000
	}
	return time.Unix(t, 0).In(a.loc).Format("02 Jan 2006 15:04")
}
func (a *app) parse(s string) int64 {
	for _, layout := range []string{"2006-01-02", "2006-01-02T15:04"} {
		if t, e := time.ParseInLocation(layout, s, a.loc); e == nil {
			return t.Unix()
		}
	}
	return 0
}
func (a *app) period(q url.Values) (int64, int64) {
	t := time.Now().In(a.loc)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, a.loc)
	from, to := a.parse(q.Get("from")), a.parse(q.Get("to"))
	if to == 0 {
		to = day.Unix()
	}
	end := time.Unix(to, 0).In(a.loc).AddDate(0, 0, 1).Unix()
	if from == 0 {
		n := integer(q.Get("days"))
		if n < 1 || n > 366 {
			n = 7
		}
		from = time.Unix(end, 0).In(a.loc).AddDate(0, 0, -int(n)).Unix()
	}
	return from, end
}
func (a *app) report(q url.Values, full bool) report {
	a.reports <- struct{}{}
	defer func() { <-a.reports }()
	from, to := a.period(q)
	format := func(t int64) string { return time.Unix(t, 0).In(a.loc).Format("2006-01-02") }
	rep := report{From: format(from), To: format(to - 1), Groups: map[string]rows{}}
	where := " FROM events e WHERE link IS NOT NULL AND ts>=? AND ts<?"
	args := []any{from, to}
	if ids := list(q.Get("link")); len(ids) > 0 {
		ids = ids[:min(50, len(ids))]
		where += " AND link IN (" + strings.Repeat("?,", len(ids)-1) + "?)"
		for _, s := range ids {
			args = append(args, integer(s))
		}
	}
	for _, k := range strings.Fields("country code device source campaign medium domain kind browser os variant rule") {
		if v := q.Get(k); v != "" {
			where += " AND " + k + "=?"
			args = append(args, v)
		}
	}
	if q.Get("human") != "" {
		where += " AND kind='Human'"
	}
	rep.Previews = a.count("select count(*)"+where+" AND result=200", args...)
	where += " AND result>=300"
	rep.Previous = a.count("select count(*)"+where, append([]any{from - (to - from), from}, args[2:]...)...)
	check(a.db.QueryRow("select coalesce(sum(n),0),count(*),coalesce(sum(n>1),0),coalesce(sum(h),0) from (select visitor,count(*) n,sum(kind='Human') h"+where+" group by visitor)", args...).Scan(&rep.Clicks, &rep.Unique, &rep.Returning, &rep.Humans))
	if full {
		rep.New = a.count("select count(*) from (select visitor"+where+" group by visitor) current where not exists (select 1 from events prior where prior.visitor=current.visitor and prior.link is not null and prior.result>=300 and prior.ts<?)", append(args, from)...)
	}
	_, offset := time.Unix(from, 0).In(a.loc).Zone()
	stamp := fmt.Sprintf("ts+(%d),'unixepoch'", offset)
	pattern := map[string]string{"hour": "%Y-%m-%d %H", "week": "%Y-W%W", "month": "%Y-%m"}[q.Get("step")]
	if pattern == "" {
		pattern = "%Y-%m-%d"
	}
	rep.Step = pattern
	rep.Series = a.query("select strftime('"+pattern+"',"+stamp+") label,count(*) n,count(distinct visitor) u"+where+" group by label order by label limit 2000", args...)
	if pattern == "%Y-%m-%d" && len(rep.Series) > 0 && to-from <= 366*86400 {
		lookup := map[string]row{}
		for _, v := range rep.Series {
			lookup[v["label"]] = v
		}
		rep.Series = nil
		for t := time.Unix(from, 0).In(a.loc); t.Unix() < to; t = t.AddDate(0, 0, 1) {
			key := format(t.Unix())
			v := lookup[key]
			if v == nil {
				v = row{"label": key, "n": "0", "u": "0"}
			}
			rep.Series = append(rep.Series, v)
		}
	}
	rep.Top = a.query("select (select domain||'/'||alias from links where id=e.link) label,link,count(*) n,count(distinct visitor) u"+where+" group by link order by n desc limit 12", args...)
	rep.Recent = a.query("select ts,(select alias from links where id=e.link) alias,country,city,device,browser,os,source,domain,kind,result"+where+" order by ts desc limit 30", args...)
	groups := "source kind device"
	if full {
		groups += " os browser country code region city continent domain rule variant target campaign medium utm language asn org isp model maker arch version osver content term cid"
		rep.Heat = a.query("select strftime('%w-%H',"+stamp+") label,count(*) n"+where+" group by label", args...)
		rep.Groups["hour"] = a.query("select strftime('%H',"+stamp+") label,count(*) n"+where+" group by label order by n desc", args...)
	}
	for _, k := range strings.Fields(groups) {
		rep.Groups[k] = a.query("select "+k+" label,count(*) n"+where+" and "+k+"!='' group by "+k+" order by n desc limit 250", args...)
	}
	return rep
}
func safeCSV(s string) string {
	if len(s) > 0 && strings.ContainsRune("=+-@\t\r\n", rune(s[0])) {
		return "'" + s
	}
	return s
}
func export(w http.ResponseWriter, data rows, fields string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=nunno.csv")
	out := csv.NewWriter(w)
	cols := strings.Fields(fields)
	check(out.Write(cols))
	for _, r := range data {
		v := make([]string, len(cols))
		for i, k := range cols {
			v[i] = safeCSV(r[k])
		}
		check(out.Write(v))
	}
	out.Flush()
}
func (a *app) exportReport(w http.ResponseWriter, r *http.Request) {
	if !a.reporting.CompareAndSwap(false, true) {
		a.fail(w, 429, "Ekspor lain masih berjalan")
		return
	}
	defer a.reporting.Store(false)
	q := r.URL.Query()
	rep := a.report(q, true)
	if q.Get("format") != "pdf" {
		var out rows
		for k, items := range rep.Groups {
			for _, v := range items {
				v["dimension"] = k
				out = append(out, v)
			}
		}
		for k, items := range map[string]rows{"link": rep.Top, "time": rep.Series} {
			for _, v := range items {
				v["dimension"] = k
				out = append(out, v)
			}
		}
		export(w, out, "dimension label n u")
		return
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Helvetica", "B", 19)
	pdf.CellFormat(190, 14, a.brand.Load().Name, "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 11)
	pdf.CellFormat(190, 10, rep.From+"  /  "+rep.To+"     "+a.loc.String()+"     "+a.date(now()), "", 1, "L", false, 0, "")
	pdf.CellFormat(190, 10, fmt.Sprintf("%d klik  |  %d estimasi unik  |  %d manusia", rep.Clicks, rep.Unique, rep.Humans), "", 1, "L", false, 0, "")
	pdf.SetFillColor(72, 86, 220)
	var peak int64 = 1
	for _, v := range rep.Series {
		peak = max(peak, integer(v["n"]))
	}
	for i, v := range rep.Series {
		h := 40 * float64(integer(v["n"])) / float64(peak)
		width := 185 / float64(len(rep.Series))
		pdf.Rect(10+float64(i)*width, 95-h, width*.8, h, "F")
	}
	pdf.SetY(100)
	pdf.SetFont("Helvetica", "", 10)
	for _, g := range []string{"Tautan", "source", "device", "campaign"} {
		pdf.CellFormat(190, 9, g, "B", 1, "L", false, 0, "")
		items := rep.Groups[g]
		if g == "Tautan" {
			items = rep.Top
		}
		for _, v := range items[:min(5, len(items))] {
			pdf.CellFormat(140, 7, clip(v["label"], 55), "", 0, "L", false, 0, "")
			pdf.CellFormat(40, 7, v["n"], "", 1, "R", false, 0, "")
		}
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment; filename=nunno.pdf")
	check(pdf.Output(w))
}
func pageNum(q url.Values) int { return int(min(100000, max(1, integer(q.Get("page"))))) }
func (a *app) listing(q url.Values) ([]*Link, int64) {
	where := " WHERE deleted=?"
	args := []any{q.Get("view") == "deleted"}
	switch q.Get("view") {
	case "fav":
		where += " AND fav"
	case "archive":
		where += " AND NOT enabled"
	case "active":
		where += " AND enabled AND starts<=unixepoch() AND (ends=0 OR ends>unixepoch()) AND (cap=0 OR cap>used)"
	}
	if v := q.Get("q"); v != "" {
		where += " AND instr(lower(domain||'/'||alias||' '||title||' '||dest||' '||tags||' '||folder),lower(?))>0"
		args = append(args, v)
	}
	if v := q.Get("folder"); v != "" {
		where += " AND folder=?"
		args = append(args, v)
	}
	if v := q.Get("tag"); v != "" {
		where += " AND instr(','||replace(tags,' ','')||',',?)>0"
		args = append(args, ","+strings.ReplaceAll(v, " ", "")+",")
	}
	order := map[string]string{"clicks": "clicks DESC", "title": "title", "last": "last DESC", "old": "id", "updated": "updated DESC"}[q.Get("sort")]
	if order == "" {
		order = "id DESC"
	}
	n := a.count("select count(*) from links"+where, args...)
	items := []*Link{}
	rs, e := a.db.Query(selectLink+where+" ORDER BY "+order+" LIMIT 25 OFFSET ?", append(args, (pageNum(q)-1)*25)...)
	check(e)
	for rs.Next() {
		l, err := readLink(rs)
		check(err)
		items = append(items, l)
	}
	check(rs.Err())
	rs.Close()
	for _, l := range items {
		l.Unique = a.count("select count(distinct visitor) from events where link=? and result>=300", l.ID)
	}
	return items, n
}
func str(n int64) string { return strconv.FormatInt(n, 10) }
