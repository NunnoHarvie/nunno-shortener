package main

import (
	"encoding/json"
	"io"
	"net/http"

	"strings"
)

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
func apiError(w http.ResponseWriter, status int, s string) {
	respond(w, status, map[string]any{"error": s, "status": status})
}
func (a *app) api(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Host, a.admin) {
		apiError(w, 403, "admin host required")
		return
	}
	auth, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	var scopes string
	var id int64
	if !a.allow("a"+a.ip(r).String(), 240) {
		apiError(w, 429, "rate limited")
		return
	}
	if !ok || a.db.QueryRow("select id,scopes from keys where hash=? and (expires=0 or expires>?)", digest(auth), now()).Scan(&id, &scopes) != nil {
		apiError(w, 401, "invalid key")
		return
	}
	actor := "api-" + str(id)
	if !a.allow(actor, 120) {
		apiError(w, 429, "rate limited")
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/"), "/")
	scope := "read"
	if r.Method != "GET" {
		scope = "write"
	}
	if parts[0] == "analytics" || len(parts) == 3 && parts[2] == "analytics" {
		scope = "analytics"
	}
	if !strings.Contains(","+scopes+",", ","+scope+",") {
		apiError(w, 403, "scope required")
		return
	}
	q := r.URL.Query()
	if parts[0] == "analytics" && r.Method == "GET" {
		respond(w, 200, a.report(q, true))
		return
	}
	if len(parts) == 1 && parts[0] == "import" && r.Method == "POST" {
		var items []Link
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if dec.Decode(&items) != nil || len(items) == 0 || len(items) > 100 || dec.Decode(&struct{}{}) != io.EOF {
			apiError(w, 400, "expected 1-100 links")
			return
		}
		result := []map[string]any{}
		for i, l := range items {
			l.ID = 0
			l.Deleted = false
			l.Updated = 0
			l.Enabled = true
			item := map[string]any{"index": i}
			if err := a.save(&l, "", false, actor); err != nil {
				item["error"] = err.Error()
			} else {
				item["id"] = l.ID
				item["url"] = a.short(&l)
			}
			result = append(result, item)
		}
		respond(w, 200, result)
		return
	}
	if len(parts) == 1 && parts[0] == "export" && r.Method == "GET" {
		export(w, a.query("select alias,dest,title,folder,tags,clicks,domain from links where deleted=0 order by id"), "alias dest title folder tags clicks domain")
		return
	}
	if parts[0] != "links" || len(parts) > 3 {
		apiError(w, 404, "unknown route")
		return
	}
	if len(parts) == 1 && r.Method == "GET" {
		items, total := a.listing(q)
		respond(w, 200, map[string]any{"items": items, "total": total, "page": pageNum(q)})
		return
	}
	l := &Link{Enabled: true}
	var e error
	if len(parts) > 1 {
		l, e = a.byID(integer(parts[1]))
		if e != nil {
			apiError(w, 404, "not found")
			return
		}
	}
	if len(parts) == 3 {
		switch parts[2] {
		case "analytics":
			if r.Method == "GET" {
				q.Set("link", parts[1])
				respond(w, 200, a.report(q, true))
				return
			}
		case "qr":
			if r.Method == "GET" {
				a.qr(w, r, l)
				return
			}
		case "rules":
			if r.Method == "GET" {
				respond(w, 200, l.Rules)
				return
			}
			if r.Method == "PUT" {
				e = json.NewDecoder(r.Body).Decode(&l.Rules)
				if e == nil {
					e = a.save(l, "", false, actor)
				}
				if e != nil {
					apiError(w, 422, "invalid rules")
					return
				}
				respond(w, 200, l)
				return
			}
		case "enable", "disable", "restore":
			if r.Method == "POST" {
				if parts[2] == "restore" {
					l.Deleted = false
				} else {
					l.Enabled = parts[2] == "enable"
				}
				if e = a.save(l, "", false, actor); e != nil {
					apiError(w, 409, e.Error())
					return
				}
				respond(w, 200, l)
				return
			}
		}
		apiError(w, 405, "unsupported")
		return
	}
	switch {
	case r.Method == "GET":
		l.Unique = a.count("select count(distinct visitor) from events where link=? and result>=300", l.ID)
		respond(w, 200, l)
		return
	case r.Method == "DELETE" && l.ID > 0:
		l.Deleted = true
		e = a.save(l, "", false, actor)
	case r.Method == "POST" && l.ID == 0 || r.Method == "PATCH" && l.ID > 0:
		input := struct {
			*Link
			Password      string
			ClearPassword bool
		}{Link: l}
		old := *l
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if dec.Decode(&input) != nil || dec.Decode(&struct{}{}) != io.EOF {
			apiError(w, 400, "invalid JSON")
			return
		}
		l.ID = old.ID
		l.Updated = old.Updated
		l.Deleted = old.Deleted
		e = a.save(l, input.Password, input.ClearPassword, actor)
	default:
		apiError(w, 405, "unsupported")
		return
	}
	if e != nil {
		apiError(w, 422, e.Error())
		return
	}
	l, e = a.byID(l.ID)
	check(e)
	status := 200
	if r.Method == "POST" {
		status = 201
	}
	respond(w, status, l)
}
