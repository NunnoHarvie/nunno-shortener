package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	qr "github.com/skip2/go-qrcode"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (a *app) upload(r *http.Request, key, prev string) (string, error) {
	f, h, e := r.FormFile(key)
	if e == http.ErrMissingFile || e == http.ErrNotMultipart {
		return prev, nil
	}
	if e != nil {
		return "", e
	}
	defer f.Close()
	bad := errors.New("Pilih PNG/JPEG hingga 2 MB dan 4 megapiksel")
	if h.Size > 2<<20 {
		return "", bad
	}
	cfg, kind, e := image.DecodeConfig(f)
	if e != nil || kind != "png" && kind != "jpeg" || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 4000000 {
		return "", bad
	}
	f.Seek(0, 0)
	im, _, e := image.Decode(f)
	if e != nil {
		return "", bad
	}
	name := "/uploads/" + token(18) + ".png"
	out, e := os.OpenFile(filepath.Join(a.dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	defer out.Close()
	return name, png.Encode(out, im)
}
func tint(s string) color.RGBA {
	v, _ := strconv.ParseUint(s[1:], 16, 32)
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}
func light(c color.RGBA) int { return (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000 }
func (a *app) qr(w http.ResponseWriter, r *http.Request, l *Link) {
	q := r.URL.Query()
	domain := q.Get("domain")
	if domain != "" && !strings.EqualFold(domain, l.Domain) {
		apiError(w, 422, "Gunakan domain yang tersimpan pada tautan ini")
		return
	}
	domain = l.Domain
	size := int(integer(q.Get("size")))
	if size == 0 {
		size = 512
	}
	fg, bg := q.Get("fg"), q.Get("bg")
	if fg == "" {
		fg = "#111827"
	}
	if bg == "" {
		bg = "#ffffff"
	}
	if !a.allowed(domain) || size < 160 || size > 2048 || !colorRE.MatchString(fg) || !colorRE.MatchString(bg) || light(tint(bg))-light(tint(fg)) < 120 {
		apiError(w, 422, "Periksa domain, ukuran, atau kontras warna")
		return
	}
	level := map[string]qr.RecoveryLevel{"L": qr.Low, "M": qr.Medium, "Q": qr.High, "H": qr.Highest}[q.Get("level")]
	var logo []byte
	if q.Get("logo") != "" && a.brand.Load().Logo != "" {
		logo, _ = os.ReadFile(filepath.Join(a.dir, a.brand.Load().Logo))
		level = qr.Highest
	}
	code, e := qr.New(a.scheme+"://"+domain+"/"+l.Alias, level)
	if e != nil {
		apiError(w, 422, "invalid QR")
		return
	}
	code.ForegroundColor = tint(fg)
	code.BackgroundColor = tint(bg)
	ext := "png"
	if q.Get("format") == "svg" {
		ext = "svg"
	}
	if q.Get("download") != "" {
		w.Header().Set("Content-Disposition", "attachment; filename="+l.Alias+"."+ext)
	}
	if ext == "svg" {
		w.Header().Set("Content-Type", "image/svg+xml")
		m := code.Bitmap()
		n := len(m)
		fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill="%s"/><path fill="%s" d="`, size, size, n, n, bg, fg)
		for y, line := range m {
			for x, v := range line {
				if v {
					fmt.Fprintf(w, "M%d %dh1v1h-1z", x, y)
				}
			}
		}
		fmt.Fprint(w, `"/>`)
		if len(logo) > 0 {
			fmt.Fprintf(w, `<image x="43%%" y="43%%" width="14%%" height="14%%" href="data:image/png;base64,%s"/>`, base64.StdEncoding.EncodeToString(logo))
		}
		fmt.Fprint(w, "</svg>")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	im := code.Image(size)
	if len(logo) > 0 {
		src, e := png.Decode(bytes.NewReader(logo))
		if e == nil {
			out := image.NewRGBA(im.Bounds())
			draw.Draw(out, out.Bounds(), im, image.Point{}, draw.Src)
			n := size * 14 / 100
			for y := range n {
				for x := range n {
					out.Set((size-n)/2+x, (size-n)/2+y, src.At(x*src.Bounds().Dx()/n, y*src.Bounds().Dy()/n))
				}
			}
			im = out
		}
	}
	png.Encode(w, im)
}
