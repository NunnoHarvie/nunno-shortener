package main

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	mm "github.com/oschwald/maxminddb-golang/v2"
	"html/template"
	"log/slog"
	_ "modernc.org/sqlite"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	_ "time/tzdata"
)

//go:embed web/* migrations/* docs/openapi.yaml
var files embed.FS

const version = "0.2.0"
const schemaVersion = 3

func env(k, d string) string {
	if s := os.Getenv(k); s != "" {
		return s
	}
	return d
}
func num(k string, d int) int {
	n, e := strconv.Atoi(env(k, strconv.Itoa(d)))
	if e != nil || n < 1 || n > 1000000 {
		panic("Invalid " + k)
	}
	return n
}
func flag(k string, d bool) bool {
	v, e := strconv.ParseBool(env(k, strconv.FormatBool(d)))
	if e != nil {
		panic("Invalid " + k)
	}
	return v
}
func integer(s string) int64 { i, _ := strconv.ParseInt(s, 10, 64); return i }
func now() int64             { return time.Now().Unix() }
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func list(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(c rune) bool { return c == ',' || c == ' ' || c == '\n' || c == '\r' })
}

type config struct {
	dbip, coolifyProxy                                                                                                        bool
	base, scheme, admin, path, dir, key, secret, salt, port                                                                   string
	hosts, blocked                                                                                                            []string
	proxies                                                                                                                   []netip.Prefix
	loc                                                                                                                       *time.Location
	secure, maintenance, analytics, backup, healthChecks                                                                      bool
	retention, auditDays, backupDays, backupHours, aliasLen, cacheSize, interval, timeout, threshold, milestone, sessionHours int
}
type stats struct{ requests, errors, redirects, nanos, dropped, hits, lostHooks, batches, workerTick atomic.Int64 }
type app struct {
	config
	geoMu     sync.RWMutex
	proxyIP   atomic.Pointer[netip.Addr]
	db        *sql.DB
	lookup    *sql.Stmt
	cacheMu   sync.RWMutex
	cache     map[string]*Link
	stripes   [128]sync.RWMutex
	changes   sync.Mutex
	limits    sync.Mutex
	buckets   map[string]bucket
	queue     chan event
	jobs      chan notice
	inspect   chan int64
	city, asn *mm.Reader
	started   time.Time
	stats
	brand                                atomic.Pointer[Brand]
	tpl                                  *template.Template
	saving, reporting                    atomic.Bool
	reports                              chan struct{}
	cpuBase                              int64
	checkTick, hookTick, maintenanceTick atomic.Int64
	wg                                   sync.WaitGroup
}
type Brand struct{ Name, Logo, Icon, Color, Title, Image string }

func loadConfig() config {
	c := config{base: strings.TrimSuffix(os.Getenv("APP_BASE_URL"), "/"), hosts: list(os.Getenv("APP_ALLOWED_HOSTS")), path: env("DATABASE_PATH", "data/nunno.db"), port: env("APP_PORT", "8080"), secret: os.Getenv("SESSION_SECRET"), key: os.Getenv("ENCRYPTION_KEY"), salt: os.Getenv("ANALYTICS_HASH_SECRET"), blocked: list(os.Getenv("BLOCKED_DOMAINS")), analytics: flag("ANALYTICS_ENABLED", true), backup: flag("BACKUP_ENABLED", true), healthChecks: flag("HEALTH_ENABLED", true), maintenance: flag("MAINTENANCE", false), retention: num("ANALYTICS_RETENTION_DAYS", 90), auditDays: num("AUDIT_RETENTION_DAYS", 180), backupDays: num("BACKUP_RETENTION_DAYS", 7), backupHours: num("BACKUP_INTERVAL_HOURS", 24), aliasLen: num("ALIAS_LENGTH", 7), cacheSize: num("CACHE_SIZE", 4096), interval: num("HEALTH_INTERVAL_MIN", 60), timeout: num("OUTBOUND_TIMEOUT_SEC", 8), threshold: num("ANOMALY_THRESHOLD", 100), milestone: num("CLICK_MILESTONE", 1000), sessionHours: num("SESSION_HOURS", 12)}
	c.dbip = flag("GEOIP_DBIP_LITE", false)
	c.coolifyProxy = flag("TRUSTED_COOLIFY_PROXY", false)
	u, e := url.Parse(c.base)
	check(e)
	c.scheme = u.Scheme
	c.secure = u.Scheme == "https"
	c.admin = strings.ToLower(env("ADMIN_HOST", u.Host))
	if (!c.secure && (env("APP_ENV", "production") != "development" || u.Scheme != "http")) || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !c.allowed(u.Host) || !c.allowed(c.admin) || c.aliasLen > 64 || integer(c.port) < 1 || integer(c.port) > 65535 {
		panic("Invalid base URL, hosts, port or alias length")
	}
	for _, h := range c.hosts {
		v, e := url.Parse("https://" + h)
		if e != nil || v.Host != h || v.Hostname() == "" || strings.Contains(h, "*") {
			panic("Invalid host")
		}
	}
	if c.timeout > 60 || c.sessionHours > 720 || c.cacheSize > 100000 || num("QUEUE_SIZE", 4096) > 32768 {
		panic("Timeout, session, cache or queue exceeds bounds")
	}
	for _, s := range []string{c.key, c.salt, c.secret} {
		if strings.TrimSpace(s) == "" || strings.Count(s, s[:1]) == len(s) {
			panic("Use independently generated secrets")
		}
	}
	if len(c.key) < 32 || len(c.secret) < 32 || len(c.salt) < 32 || c.key == c.secret || c.secret == c.salt || c.key == c.salt {
		panic("Set three distinct secrets of at least 32 bytes")
	}
	c.loc, e = time.LoadLocation(env("APP_TIMEZONE", "Asia/Jakarta"))
	check(e)
	for _, s := range list(os.Getenv("TRUSTED_PROXY_CIDRS")) {
		p, e := netip.ParsePrefix(s)
		check(e)
		if p.Bits() == 0 {
			panic("Unbounded proxy")
		}
		c.proxies = append(c.proxies, p)
	}
	c.path, e = filepath.Abs(c.path)
	check(e)
	c.dir = filepath.Dir(c.path)
	return c
}
func (c config) allowed(h string) bool {
	for _, s := range c.hosts {
		if strings.EqualFold(h, s) {
			return true
		}
	}
	return false
}
func database(path string) *sql.DB {
	db, e := sql.Open("sqlite", filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate")
	check(e)
	db.SetMaxOpenConns(6)
	return db
}
func migrate(db *sql.DB, version int64) (err error) {
	script, err := files.ReadFile(fmt.Sprintf("migrations/%03d.sql", version))
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if version == 3 {
		// DROP TABLE links would otherwise cascade to clicks, shares and history.
		if _, err = conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
			return err
		}
		defer func() {
			_, enableErr := conn.ExecContext(ctx, "PRAGMA foreign_keys=ON")
			if err == nil {
				err = enableErr
			}
		}()
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if version == 3 {
		var enabled int
		if err = tx.QueryRow("PRAGMA foreign_keys").Scan(&enabled); err != nil {
			return err
		}
		if enabled != 0 {
			return fmt.Errorf("cannot safely rebuild links with cascade actions enabled")
		}
	}
	if _, err = tx.Exec(string(script)); err != nil {
		return err
	}
	if version == 3 {
		var broken int
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_foreign_key_check)").Scan(&broken); err != nil {
			return err
		}
		if broken != 0 {
			return fmt.Errorf("link migration would leave invalid references")
		}
	}
	return tx.Commit()
}

func openApp(c config) *app {
	for _, d := range []string{"uploads", "backups", "geoip"} {
		check(os.MkdirAll(filepath.Join(c.dir, d), 0700))
	}
	a := &app{config: c, reports: make(chan struct{}, 2), cpuBase: cpuMicros(), db: database(c.path), started: time.Now(), buckets: map[string]bucket{}, cache: map[string]*Link{}, queue: make(chan event, num("QUEUE_SIZE", 4096)), jobs: make(chan notice, 256), inspect: make(chan int64, 128)}
	var mode string
	check(a.db.QueryRow("pragma journal_mode=WAL").Scan(&mode))
	if mode != "wal" {
		panic("WAL required")
	}
	schema := a.count("pragma user_version")
	if schema > schemaVersion {
		panic("Unsupported schema")
	}
	if schema > 0 && schema < 3 {
		_, err := a.snapshot("pre-migration-v3")
		check(err)
	}
	for version := schema + 1; version <= schemaVersion; version++ {
		check(migrate(a.db, version))
	}
	if a.count("select count(*) from admin") == 0 {
		name, pass := os.Getenv("ADMIN_USERNAME"), os.Getenv("ADMIN_INITIAL_PASSWORD")
		if name == "" || len(pass) < 12 || len(pass) > 72 {
			panic("Set ADMIN_USERNAME and ADMIN_INITIAL_PASSWORD (12–72 bytes)")
		}
		_, e := a.db.Exec("insert into admin(id,name,pass) values(1,?,?)", name, hash(pass))
		check(e)
	}
	var e error
	a.lookup, e = a.db.Prepare(selectLink + " WHERE alias=? AND (domain=? OR legacy_shared=1)")
	check(e)
	b := Brand{Name: env("APP_NAME", "Nunno Shortener"), Color: "#4856dc"}
	var raw string
	if a.db.QueryRow("select v from settings where k='brand'").Scan(&raw) == nil {
		check(decode(raw, &b))
	}
	a.brand.Store(&b)
	a.tpl = a.templates()
	a.city = geoOpen(a.geoPath("City"))
	a.asn = geoOpen(a.geoPath("ASN"))
	return a
}
func (a *app) count(q string, args ...any) int64 {
	var i int64
	check(a.db.QueryRow(q, args...).Scan(&i))
	return i
}
func (a *app) close() {
	a.lookup.Close()
	a.db.Close()
	for _, db := range []*mm.Reader{a.city, a.asn} {
		if db != nil {
			db.Close()
		}
	}
}
func (a *app) workers(ctx context.Context) {
	if a.coolifyProxy {
		a.refreshProxy(ctx)
		a.wg.Go(func() { periodic(ctx, time.Minute, a.refreshProxy) })
	}
	if a.dbip {
		a.wg.Go(func() {
			a.refreshGeo(ctx)
			periodic(ctx, 12*time.Hour, a.refreshGeo)
		})
	}
	for _, f := range []func(context.Context){a.collect, a.deliver, a.maintain, a.monitor} {
		a.wg.Go(func() {
			for ctx.Err() == nil {
				func() {
					defer func() {
						if recover() != nil {
							a.errors.Add(1)
							slog.Error("background worker failed")
						}
					}()
					f(ctx)
				}()
				if ctx.Err() == nil {
					time.Sleep(2 * time.Second)
				}
			}
		})
	}
}
func initialize() {
	f, e := os.OpenFile(".env", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	check(e)
	defer f.Close()
	fmt.Fprintf(f, "APP_ENV=development\nAPP_BASE_URL=http://localhost:8080\nAPP_ALLOWED_HOSTS=localhost:8080,127.0.0.1:8080\nADMIN_USERNAME=admin\nADMIN_INITIAL_PASSWORD=%s\nSESSION_SECRET=%s\nENCRYPTION_KEY=%s\nANALYTICS_HASH_SECRET=%s\n", token(18), token(32), token(32), token(32))
	fmt.Println("Kredensial lokal tersimpan di .env")
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "init" {
		initialize()
		return
	}
	if data, e := os.ReadFile(".env"); e == nil {
		for _, s := range strings.Split(string(data), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(s), "=")
			if _, set := os.LookupEnv(k); ok && !set && !strings.HasPrefix(k, "#") {
				check(os.Setenv(k, v))
			}
		}
	}
	var level slog.Level
	check(level.UnmarshalText([]byte(env("LOG_LEVEL", "info"))))
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})))
	c := loadConfig()
	if len(os.Args) > 1 && os.Args[1] == "restore" {
		restore(c)
		return
	}
	a := openApp(c)
	defer a.close()
	if len(os.Args) > 1 {
		a.cli()
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	bg, cancel := context.WithCancel(context.Background())
	a.workers(bg)
	srv := &http.Server{Addr: "0.0.0.0:" + c.port, Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: time.Duration(num("READ_TIMEOUT_SEC", 15)) * time.Second, WriteTimeout: time.Duration(num("WRITE_TIMEOUT_SEC", 30)) * time.Second, IdleTimeout: time.Duration(num("IDLE_TIMEOUT_SEC", 60)) * time.Second, MaxHeaderBytes: 32768}
	go func() {
		slog.Info("listening", "addr", srv.Addr)
		if e := srv.ListenAndServe(); e != http.ErrServerClosed {
			slog.Error("server", "err", e)
			stop()
		}
	}()
	<-ctx.Done()
	deadline, done := context.WithTimeout(context.Background(), 20*time.Second)
	defer done()
	if srv.Shutdown(deadline) != nil {
		srv.Close()
	}
	cancel()
	a.wg.Wait()
}
