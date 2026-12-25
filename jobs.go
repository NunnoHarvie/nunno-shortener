package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var excluded = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range strings.Fields("0.0.0.0/8 100.64.0.0/10 192.0.0.0/24 192.0.2.0/24 192.88.99.0/24 198.18.0.0/15 198.51.100.0/24 203.0.113.0/24 240.0.0.0/4 168.63.129.16/32 2001::/23 2001:db8::/32 2002::/16 3fff::/20") {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

func external(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, p := range excluded {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
func safeDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(addr)
	if e != nil || port != "443" && port != "80" {
		return nil, fmt.Errorf("blocked port")
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil || len(ips) == 0 {
		return nil, fmt.Errorf("dns failure")
	}
	for _, ip := range ips {
		if !external(ip) {
			return nil, fmt.Errorf("blocked address")
		}
	}
	return (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(ips[0].String(), port))
}
func (a *app) outbound(ctx context.Context, target, payload string, headers map[string]string) (int, string) {
	if !a.destination(target) {
		return 0, "Blocked"
	}
	u, _ := url.Parse(target)
	if payload != "" && u.Scheme != "https" {
		return 0, "Blocked"
	}
	method := "HEAD"
	if payload != "" {
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, target, strings.NewReader(payload))
	if e != nil {
		return 0, "Invalid"
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := http.Client{Timeout: time.Duration(a.timeout) * time.Second, Transport: &http.Transport{DialContext: safeDial, DisableKeepAlives: true, MaxResponseHeaderBytes: 32768}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		if err, ok := e.(net.Error); ok && err.Timeout() {
			return 0, "Timeout"
		}
		return 0, "Unreachable"
	}
	res.Body.Close()
	switch {
	case res.StatusCode >= 400:
		return res.StatusCode, "Broken"
	case res.StatusCode >= 300:
		return res.StatusCode, "Redirected"
	default:
		return res.StatusCode, "Healthy"
	}
}
func (a *app) inspectLink(ctx context.Context, id int64) {
	l, e := a.byID(id)
	if e != nil || l.Deleted {
		return
	}
	code, status := a.outbound(ctx, l.Dest, "", nil)
	if ctx.Err() != nil {
		return
	}
	detail := status
	if code == 0 {
		status = "Unreachable"
	}
	m := a.stripe(l.Alias)
	m.Lock()
	defer m.Unlock()
	good := code >= 200 && code < 400
	res, e := a.db.Exec("update links set checked=?,status=?,healthy=case when ? then ? else healthy end,failures=case when ? then 0 else failures+1 end where id=? and updated=?", now(), status, good, now(), good, id, l.Updated)
	if e != nil {
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}
	a.invalidate(l.Alias)
	a.db.Exec("insert into history(link,ts,status,code) values(?,?,?,?)", id, now(), detail, code)
	if good && l.Failures >= 3 {
		a.notify("destination.recovered", l.Alias)
	} else if !good && l.Failures == 2 {
		a.notify("destination.broken", l.Alias)
	}
}
func (a *app) monitor(ctx context.Context) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-a.inspect:
			a.inspectLink(ctx, id)
		case <-tick.C:
			a.checkTick.Store(now())
			if !a.healthChecks {
				continue
			}
			var id int64
			if a.db.QueryRow("select id from links where deleted=0 and enabled=1 and cap!=1 and checked<? order by checked limit 1", now()-int64(a.interval)*60).Scan(&id) == nil {
				a.inspectLink(ctx, id)
			}
		}
	}
}

const topics = "link.created link.updated link.restored link.deleted link.expired link.limit destination.broken destination.recovered traffic.anomaly click.milestone backup.failed backup.completed"

type notice struct {
	Event, Resource string
	At, Hook        int64
}

func (a *app) notify(topic, resource string) {
	select {
	case a.jobs <- notice{topic, resource, now(), 0}:
	default:
		a.lostHooks.Add(1)
	}
}
func (a *app) dispatch(n notice) {
	for _, h := range a.query("select id,events from hooks where enabled=1") {
		if n.Hook != 0 && integer(h["id"]) != n.Hook || n.Hook == 0 && !strings.Contains(","+h["events"]+",", ","+n.Event+",") {
			continue
		}
		if a.count("select count(*) from deliveries where due>0") >= 1000 {
			a.lostHooks.Add(1)
			continue
		}
		_, e := a.db.Exec("insert into deliveries(id,hook,payload,due,ts) values(?,?,?,?,?)", token(18), h["id"], encode(n), now(), now())
		if e != nil {
			a.lostHooks.Add(1)
		}
	}
}
func (a *app) sendDue(ctx context.Context) {
	for _, d := range a.query("select d.id,h.url,h.secret,d.payload,d.attempt from deliveries d join hooks h on d.hook=h.id where h.enabled and due>0 and due<=? order by due limit 5", now()) {
		if ctx.Err() != nil {
			return
		}
		ts := str(now())
		key := a.unseal(d["secret"])
		if key == "" {
			a.db.Exec("update deliveries set due=0,status=? where id=?", "Invalid encryption key", d["id"])
			a.lostHooks.Add(1)
			continue
		}
		sig := mac(key, ts+"."+d["id"]+"."+d["payload"])
		code, msg := a.outbound(ctx, a.unseal(d["url"]), d["payload"], map[string]string{"Content-Type": "application/json", "X-Nunno-Id": d["id"], "X-Nunno-Timestamp": ts, "X-Nunno-Signature": sig})
		attempt := integer(d["attempt"]) + 1
		next := int64(0)
		if (code < 200 || code >= 300) && attempt < 5 {
			next = now() + (5 << attempt)
		}
		a.db.Exec("update deliveries set status=?,attempt=?,due=?,ts=? where id=?", fmt.Sprint(code, " ", msg), attempt, next, now(), d["id"])
	}
}
func (a *app) deliver(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			for len(a.jobs) > 0 {
				a.dispatch(<-a.jobs)
			}
			return
		case n := <-a.jobs:
			a.dispatch(n)
		case <-t.C:
			a.hookTick.Store(now())
			a.sendDue(ctx)
		}
	}
}
func (a *app) cleanup() {
	cutoff := now() - int64(a.retention)*86400
	for _, q := range []string{"delete from events where ts<?", "delete from history where ts<?", "delete from deliveries where due=0 and ts<?"} {
		a.db.Exec(q, cutoff)
	}
	a.db.Exec("delete from daily where day<?", time.Unix(cutoff, 0).In(a.loc).Format("2006-01-02"))
	a.db.Exec("delete from sessions where expires<?", now())
	a.db.Exec("delete from audit where ts<?", now()-int64(a.auditDays)*86400)
}
func (a *app) anomalies() {
	for _, r := range a.query("select alias,id from links where deleted=0 and ends>0 and ends<=? and expired_sent=0 limit 200", now()) {
		if _, e := a.db.Exec("update links set expired_sent=1 where id=? and ends<=?", r["id"], now()); e == nil {
			a.notify("link.expired", r["alias"])
		}
	}
	threshold := int64(a.threshold)
	for kind, v := range map[string]bool{
		"click spike":      a.count("select count(*) from events where ts>?", now()-60) >= threshold,
		"repeated":         a.count("select exists(select visitor from events where ts>? group by visitor having count(*)>=?)", now()-60, max(5, threshold/4)) > 0,
		"bot spike":        a.count("select count(*) from events where ts>? and kind!='Human'", now()-60) >= max(5, threshold/3),
		"webhook failures": a.count("select count(*) from deliveries where ts>? and status not like '2%' and attempt>0", now()-60) >= max(3, threshold/10),
		"backlog":          len(a.queue)*4 >= cap(a.queue)*3,
	} {
		if v {
			a.audit("system", "traffic.anomaly", kind, "suspected")
			a.notify("traffic.anomaly", kind)
		}
	}
}
func (a *app) maintain(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	n := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.maintenanceTick.Store(now())
			if n%60 == 0 {
				a.cleanup()
			}
			n++
			a.anomalies()
			if a.backup && a.count("select coalesce(max(ts),0) from backups") < now()-int64(a.backupHours)*3600 {
				a.snapshot("system")
			}
		}
	}
}
