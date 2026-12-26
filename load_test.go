package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func disk(path string) int64 {
	var n int64
	for _, s := range []string{"", "-wal", "-shm"} {
		if f, e := os.Stat(path + s); e == nil {
			n += f.Size()
		}
	}
	return n
}
func benchMicros() int64 {
	v, _ := os.ReadFile("/sys/fs/cgroup/cpu.stat")
	for _, line := range strings.Split(string(v), "\n") {
		if s, ok := strings.CutPrefix(line, "usage_usec "); ok {
			return integer(s)
		}
	}
	return 0
}
func TestLoad(t *testing.T) {
	if os.Getenv("NUNNO_LOAD") != "1" {
		t.Skip("opt-in localhost load test")
	}
	for _, name := range []string{"uncached", "cached", "analytics", "concurrent", "rules", "dashboard", "workers", "large"} {
		t.Run(name, func(t *testing.T) {
			a := fixture(t)
			l := link(t, a)
			a.analytics = name != "uncached" && name != "cached" && name != "concurrent" && name != "rules"
			if name == "uncached" {
				a.cacheSize = 0
			}
			if name == "rules" {
				l.Rules = []Rule{{Name: "desktop", Op: "AND", URL: "https://example.org/desktop", Conditions: []Condition{{Field: "device", Value: "Desktop"}}}}
				check(a.save(l, "", false, "bench"))
			}
			if name == "large" || name == "dashboard" {
				_, e := a.db.Exec("WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<10000) INSERT INTO links(alias,dest,title,folder,tags,fav,enabled,starts,ends,cap,opts,created,updated) SELECT 'seed'||i,'https://example.org','seed','','',0,1,0,0,0,'{\"Domain\":\"test.local\"}',unixepoch(),unixepoch() FROM seq")
				check(e)
				_, e = a.db.Exec("WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<100000) INSERT INTO events(link,ts,visitor,domain,kind,result,device,source) SELECT 1+i%10000,unixepoch()-i,'v'||(i%30000),'test.local','Human',302,'Desktop','Direct/Unknown' FROM seq")
				check(e)
			}
			ctx, stop := context.WithCancel(context.Background())
			if name == "workers" {
				a.db.Exec("update links set checked=?", now())
				a.workers(ctx)
			} else if a.analytics {
				a.wg.Go(func() { a.collect(ctx) })
			}
			server := httptest.NewServer(a)
			defer server.Close()
			transport := &http.Transport{MaxIdleConnsPerHost: 32}
			defer transport.CloseIdleConnections()
			client := http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			concurrency := 1
			if name == "concurrent" || name == "dashboard" || name == "workers" || name == "large" {
				concurrency = 16
			}
			before := disk(a.path)
			cpu := benchMicros()
			start := time.Now()
			deadline := start.Add(3 * time.Second)
			var bad, peak atomic.Int64
			var work sync.WaitGroup
			work.Go(func() {
				var m runtime.MemStats
				for time.Now().Before(deadline) {
					runtime.ReadMemStats(&m)
					peak.Store(max(peak.Load(), int64(m.Alloc)))
					time.Sleep(50 * time.Millisecond)
				}
			})
			if name == "dashboard" {
				work.Go(func() {
					for time.Now().Before(deadline) {
						a.report(url.Values{}, false)
						time.Sleep(100 * time.Millisecond)
					}
				})
			}
			var wg sync.WaitGroup
			durations := make([][]int64, concurrency)
			for i := range concurrency {
				wg.Go(func() {
					for time.Now().Before(deadline) {
						r, _ := http.NewRequest("GET", server.URL+"/demo", nil)
						r.Host = a.admin
						r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/131.0")
						t0 := time.Now()
						res, err := client.Do(r)
						if err != nil {
							bad.Add(1)
						} else {
							io.Copy(io.Discard, res.Body)
							res.Body.Close()
							if res.StatusCode != 302 {
								bad.Add(1)
							}
						}
						durations[i] = append(durations[i], time.Since(t0).Nanoseconds())
					}
				})
			}
			wg.Wait()
			elapsed := time.Since(start)
			cpu = benchMicros() - cpu
			stop()
			work.Wait()
			a.wg.Wait()
			var ds []int64
			for _, v := range durations {
				ds = append(ds, v...)
			}
			slices.Sort(ds)
			n := len(ds)
			var total int64
			for _, v := range ds {
				total += v
			}
			fmt.Printf("LOAD %s c=%d seconds=%.3f n=%d rps=%.1f avg=%.3f p50=%.3f p95=%.3f p99=%.3f max=%.3f errors=%d cpu=%.1f heapMiB=%.1f growthKiB=%d dropped=%d\n", name, concurrency, elapsed.Seconds(), n, float64(n)/elapsed.Seconds(), float64(total)/1e6/float64(n), float64(ds[n/2])/1e6, float64(ds[n*95/100])/1e6, float64(ds[n*99/100])/1e6, float64(ds[n-1])/1e6, bad.Load(), float64(cpu)/1e4/elapsed.Seconds(), float64(peak.Load())/(1<<20), (disk(a.path)-before)/1024, a.dropped.Load())
			if bad.Load() != 0 {
				t.Fail()
			}
		})
	}
}
