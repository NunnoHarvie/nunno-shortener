package main

import (
	"archive/zip"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func verify(path string) error {
	db := database(path)
	defer db.Close()
	var s string
	var v int
	if db.QueryRow("pragma integrity_check").Scan(&s) != nil || s != "ok" || db.QueryRow("pragma user_version").Scan(&v) != nil || (v < 1 || v > schemaVersion) {
		return errors.New("invalid snapshot")
	}
	return nil
}
func pack(c config, path string, dbpath string) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	z := zip.NewWriter(f)
	h := hmac.New(sha256.New, []byte(c.key))
	add := func(name, src string) error {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		sum := sha256.New()
		_, err = io.Copy(io.MultiWriter(w, sum), in)
		fmt.Fprintf(h, "%s:%x\n", name, sum.Sum(nil))
		return err
	}
	if e = add("nunno.db", dbpath); e != nil {
		return e
	}
	entries, e := os.ReadDir(filepath.Join(c.dir, "uploads"))
	if e != nil {
		return e
	}
	for _, v := range entries {
		if assetRE.MatchString("/uploads/" + v.Name()) {
			if e = add("uploads/"+v.Name(), filepath.Join(c.dir, "uploads", v.Name())); e != nil {
				return e
			}
		}
	}
	w, e := z.Create("signature")
	if e != nil {
		return e
	}
	if _, e = io.WriteString(w, hex.EncodeToString(h.Sum(nil))); e != nil {
		return e
	}
	if e = z.Close(); e != nil {
		return e
	}
	return f.Sync()
}
func (a *app) snapshot(actor string) (name string, err error) {
	if !a.saving.CompareAndSwap(false, true) {
		return "", errors.New("backup running")
	}
	defer a.saving.Store(false)
	defer func() {
		if err != nil {
			a.notify("backup.failed", "database")
			a.audit(actor, "backup", "", "failed")
		}
	}()
	name = time.Now().UTC().Format("20060102T150405") + "-" + token(6) + ".zip"
	path := filepath.Join(a.dir, "backups", name)
	tmp := path + ".sqlite"
	defer os.Remove(tmp)
	defer os.Remove(path + ".part")
	if _, err = a.db.Exec("VACUUM INTO ?", tmp); err != nil {
		return
	}
	if err = verify(tmp); err != nil {
		return
	}
	if err = pack(a.config, path+".part", tmp); err != nil {
		return
	}
	if err = os.Rename(path+".part", path); err != nil {
		return
	}
	st, e := os.Stat(path)
	if e != nil {
		return "", e
	}
	_, err = a.db.Exec("insert into backups values(?,?,?)", name, now(), st.Size())
	if err != nil {
		return
	}
	for _, r := range a.query("select name from backups where ts<?", now()-int64(a.backupDays)*86400) {
		if filepath.IsLocal(r["name"]) {
			os.Remove(filepath.Join(a.dir, "backups", r["name"]))
			a.db.Exec("delete from backups where name=?", r["name"])
		}
	}
	a.audit(actor, "backup", name, "ok")
	a.notify("backup.completed", name)
	return
}
func unpack(c config, archive, tmp string) error {
	z, e := zip.OpenReader(archive)
	if e != nil {
		return e
	}
	defer z.Close()
	h := hmac.New(sha256.New, []byte(c.key))
	var signature string
	if e = os.Mkdir(filepath.Join(tmp, "uploads"), 0700); e != nil {
		return e
	}
	for _, f := range z.File {
		if f.Name != "signature" && f.Name != "nunno.db" && !assetRE.MatchString("/"+f.Name) {
			return errors.New("invalid member")
		}
		in, er := f.Open()
		if er != nil {
			return er
		}
		if f.Name == "signature" {
			b, er := io.ReadAll(io.LimitReader(in, 65))
			in.Close()
			if er != nil {
				return er
			}
			signature = string(b)
			continue
		}
		out, er := os.OpenFile(filepath.Join(tmp, f.Name), os.O_EXCL|os.O_WRONLY|os.O_CREATE, 0600)
		if er != nil {
			in.Close()
			return er
		}
		sum := sha256.New()
		_, er = io.Copy(io.MultiWriter(out, sum), in)
		in.Close()
		cl := out.Close()
		if er != nil {
			return er
		}
		if cl != nil {
			return cl
		}
		fmt.Fprintf(h, "%s:%x\n", f.Name, sum.Sum(nil))
	}
	if !same(signature, hex.EncodeToString(h.Sum(nil))) {
		return errors.New("signature mismatch")
	}
	return verify(filepath.Join(tmp, "nunno.db"))
}
func restore(c config) {
	if len(os.Args) != 4 || os.Args[3] != "--offline-confirm" {
		panic("stop the server, restore FILE --offline-confirm")
	}
	check(os.MkdirAll(c.dir, 0700))
	tmp, e := os.MkdirTemp(c.dir, "restore-")
	check(e)
	defer os.RemoveAll(tmp)
	check(unpack(c, os.Args[2], tmp))
	if _, e = os.Stat(c.path); e == nil {
		a := openApp(c)
		_, e = a.snapshot("cli")
		a.close()
		check(e)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, e = os.Stat(c.path + suffix); e == nil {
			panic("database still active")
		}
	}
	check(os.MkdirAll(filepath.Join(c.dir, "uploads"), 0700))
	entries, e := os.ReadDir(filepath.Join(tmp, "uploads"))
	check(e)
	for _, f := range entries {
		check(os.Rename(filepath.Join(tmp, "uploads", f.Name()), filepath.Join(c.dir, "uploads", f.Name())))
	}
	check(os.Rename(filepath.Join(tmp, "nunno.db"), c.path))
	a := openApp(c)
	defer a.close()
	_, e = a.db.Exec("delete from sessions;delete from deliveries where due>0;delete from backups")
	check(e)
	entries, e = os.ReadDir(filepath.Join(c.dir, "backups"))
	check(e)
	for _, f := range entries {
		if strings.HasSuffix(f.Name(), ".zip") {
			info, e := f.Info()
			check(e)
			_, e = a.db.Exec("insert into backups values(?,?,?)", f.Name(), info.ModTime().Unix(), info.Size())
			check(e)
		}
	}
	a.audit("cli", "restore", "database", "ok")
}
func (a *app) cli() {
	switch os.Args[1] {
	case "backup":
		s, e := a.snapshot("cli")
		check(e)
		fmt.Println(s)
	case "check":
		check(verify(a.path))
		fmt.Println("ok")
	case "recover":
		p := os.Getenv("NEW_ADMIN_PASSWORD")
		if len(p) < 12 || len(p) > 72 {
			panic("set NEW_ADMIN_PASSWORD (12-72 bytes)")
		}
		tx, e := a.db.Begin()
		check(e)
		defer tx.Rollback()
		_, e = tx.Exec("update admin set pass=?,otp='',last_step=0", hash(p))
		check(e)
		_, e = tx.Exec("delete from sessions;delete from recovery")
		check(e)
		check(tx.Commit())
		a.audit("cli", "recover", "admin", "ok")
	default:
		panic("unknown command")
	}
}
