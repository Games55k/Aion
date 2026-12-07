package frontend

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"aion/backend/model"
	"aion/backend/store"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxFaviconCacheEntries = 64
	maxFaviconDiskEntries  = 256
	faviconRetryDelay      = 5 * time.Minute
	maxFaviconInFlight     = 4
	maxFaviconFileBytes    = 512 << 10
	maxFaviconHTMLBytes    = 128 << 10
	maxFaviconSide         = 64
	maxFaviconPixels       = 4 << 20
	faviconUA              = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
)

var (
	faviconDiskMu      sync.Mutex
	faviconHTTPClient  = &http.Client{Timeout: 4 * time.Second}
	errInvalidFavicon  = errors.New("invalid or unsupported favicon")
	pngMagicHeader     = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	linkTagRe          = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	metaTagRe          = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	htmlAttrRe         = regexp.MustCompile(`(?is)([a-zA-Z0-9_-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)
	embeddedIconJSONRe = regexp.MustCompile(`(?i)"(?:browser_label_img_url|favicon_url|faviconUrl|favicon|site_icon|siteIcon|web_icon)"\s*:\s*"([^"]+)"`)
)

func isFaviconCacheName(name string) bool {
	if len(name) != 36 || name[32:] != ".png" || name[:32] != strings.ToLower(name[:32]) {
		return false
	}
	_, err := hex.DecodeString(name[:32])
	return err == nil
}

type faviconEntry struct {
	bitmap     *ui.Bitmap
	retryAfter time.Time
}

func touchLRU(order *[]string, key string) {
	if n := len(*order); n == 0 || (*order)[n-1] != key {
		*order = append(slices.DeleteFunc(*order, func(s string) bool { return s == key }), key)
	}
}

func companyInitial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		if !unicode.IsSpace(r) {
			return string(unicode.ToUpper(r))
		}
	}
	return "?"
}

func faviconHostKey(rawURL string) (string, string, bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", "", false
	}
	if s := strings.ToLower(u.Scheme); (s == "http" || s == "https") && strings.TrimSpace(u.Hostname()) != "" {
		return s + "://" + u.Host, strings.ToLower(u.Host), true
	}
	return "", "", false
}

func (w *Workbench) cachedFaviconHostKey(rawURL string) (string, bool) {
	if hk, ok := w.faviconURLKeys[rawURL]; ok {
		return hk, hk != ""
	}
	_, hk, ok := faviconHostKey(rawURL)
	if w.faviconURLKeys == nil || len(w.faviconURLKeys) >= 128 {
		w.faviconURLKeys = make(map[string]string, 16)
	}
	w.faviconURLKeys[rawURL] = hk
	return hk, ok
}

func (w *Workbench) FaviconBitmap(rawURL string) *ui.Bitmap {
	if w.IsRestoring() {
		return nil
	}
	hk, ok := w.cachedFaviconHostKey(rawURL)
	if !ok {
		return nil
	}
	if e, exists := w.faviconCache[hk]; exists && (e.bitmap != nil || w.now().Before(e.retryAfter)) {
		touchLRU(&w.faviconOrder, hk)
		return e.bitmap
	}
	loader := w.host.LoadFavicon
	if w.faviconLoading[hk] || loader == nil || len(w.faviconLoading) >= maxFaviconInFlight {
		return nil
	}
	epoch := w.currentDataEpoch()
	apply := func(bmp *ui.Bitmap, err error) {
		delete(w.faviconLoading, hk)
		if w.IsRestoring() || epoch != w.currentDataEpoch() {
			return
		}
		if err != nil {
			bmp = nil
		}
		w.cacheFavicon(hk, bmp)
	}
	w.faviconLoading[hk] = true
	if dispatch := w.host.Dispatch; dispatch != nil {
		w.taskWG.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			bmp, err := loader(ctx, rawURL)
			dispatch(func() { apply(bmp, err) })
		})
		return nil
	}
	apply(loader(context.Background(), rawURL))
	return w.faviconCache[hk].bitmap
}

func (w *Workbench) cacheFavicon(hk string, bmp *ui.Bitmap) {
	e := faviconEntry{bitmap: bmp}
	if bmp == nil {
		e.retryAfter = w.now().Add(faviconRetryDelay)
	}
	w.faviconCache[hk] = e
	touchLRU(&w.faviconOrder, hk)
	if len(w.faviconCache) > maxFaviconCacheEntries {
		delete(w.faviconCache, w.faviconOrder[0])
		w.faviconOrder = w.faviconOrder[1:]
	}
}

func (w *Workbench) renderJobAvatar(c *ui.Context, tk *uiTokens, app model.JobApplication, size float32) {
	var bmp *ui.Bitmap
	if strings.TrimSpace(app.ApplicationURL) != "" {
		bmp = w.FaviconBitmap(app.ApplicationURL)
	}
	box := ui.Box(c.Key("job-avatar-"+app.ID)).Size(size, size).Radius(8).Clip().Center().Shrink(0).Background(tk.FillTertiary)
	if bmp != nil {
		side := max(size-8, 16)
		box.Label("网站图标 " + app.CompanyName).Children(func() { ui.Image(c, bmp).Size(side, side).Fit(ui.Contain) })
		return
	}
	box.Label("首字图标 " + app.CompanyName).Children(func() {
		ui.Text(c, companyInitial(app.CompanyName)).FontSize(pick(size >= 32, float32(14), 13)).FontWeight(600).TextColor(tk.Text).SingleLine()
	})
}

func DefaultFaviconLoader(ctx context.Context, rawURL string) (*ui.Bitmap, error) {
	_, hk, ok := faviconHostKey(rawURL)
	if !ok {
		return nil, errInvalidFavicon
	}
	cf := faviconDiskCachePath(hk)
	if cf != "" {
		if img, err := loadFaviconDiskCache(cf, time.Now()); err == nil {
			return ui.NewBitmap(img), nil
		}
	}
	img, err := fetchFaviconImage(ctx, faviconHTTPClient, rawURL, true)
	if err != nil {
		return nil, err
	}
	if cf != "" {
		saveFaviconDiskCache(cf, img, time.Now())
	}
	return ui.NewBitmap(img), nil
}

func faviconDiskCachePath(hostKey string) string {
	dir, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(hostKey))
	return filepath.Join(dir, "Aion", "favicons", hex.EncodeToString(sum[:16])+".png")
}

func loadFaviconDiskCache(path string, now time.Time) (image.Image, error) {
	faviconDiskMu.Lock()
	defer faviconDiskMu.Unlock()
	if err := pruneFaviconDiskCache(filepath.Dir(path), maxFaviconDiskEntries); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxFaviconFileBytes+1))
	if err != nil {
		return nil, err
	}
	img, err := decodeFaviconBytes(raw)
	if err == nil {
		_ = os.Chtimes(path, now, now)
	}
	return img, err
}

func saveFaviconDiskCache(path string, img image.Image, now time.Time) {
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return
	}
	faviconDiskMu.Lock()
	defer faviconDiskMu.Unlock()
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0o755) != nil || pruneFaviconDiskCache(dir, maxFaviconDiskEntries-1) != nil {
		return
	}
	if store.AtomicWriteFile(dir, ".favicon-*.tmp", path, buf.Bytes()) == nil {
		_ = os.Chtimes(path, now, now)
	}
}

func pruneFaviconDiskCache(dir string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	keep = max(keep, 0)
	if len(entries) <= keep {
		return nil
	}
	type item struct {
		name string
		mod  time.Time
	}
	var files []item
	for _, e := range entries {
		if !isFaviconCacheName(e.Name()) || e.Type()&os.ModeSymlink != 0 || e.IsDir() {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
			files = append(files, item{e.Name(), info.ModTime()})
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if len(files) <= keep {
		return nil
	}
	slices.SortFunc(files, func(a, b item) int { return cmp.Or(a.mod.Compare(b.mod), strings.Compare(a.name, b.name)) })
	for _, f := range files[:len(files)-keep] {
		if err := os.Remove(filepath.Join(dir, f.name)); err != nil {
			return err
		}
	}
	return nil
}

func httpFetchBounded(ctx context.Context, client *http.Client, targetURL, accept string, limit int64) ([]byte, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", faviconUA)
	req.Header.Set("Accept", accept)
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, errInvalidFavicon
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) == 0 || int64(len(raw)) > limit {
		return nil, nil, errInvalidFavicon
	}
	return raw, resp.Request.URL, nil
}

func fetchFaviconImage(ctx context.Context, client *http.Client, rawURL string, allowExternal bool) (image.Image, error) {
	origin, _, ok := faviconHostKey(rawURL)
	if !ok {
		return nil, errInvalidFavicon
	}
	tryFetch := func(target string) (image.Image, error) {
		raw, _, err := httpFetchBounded(ctx, client, target, "image/png,image/jpeg,image/gif,image/x-icon,image/*,*/*;q=0.5", maxFaviconFileBytes)
		if err != nil {
			return nil, err
		}
		return decodeFaviconBytes(raw)
	}
	seen := map[string]bool{}
	for _, target := range []string{origin + "/apple-touch-icon.png", origin + "/favicon.ico", origin + "/favicon.png"} {
		seen[target] = true
		if img, err := tryFetch(target); err == nil {
			return img, nil
		}
	}
	htmlTargets := []string{rawURL}
	if strings.TrimRight(rawURL, "/") != origin {
		htmlTargets = append(htmlTargets, origin+"/")
	}
	for _, pageURL := range htmlTargets {
		body, finalURL, err := httpFetchBounded(ctx, client, pageURL, "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5", maxFaviconHTMLBytes)
		if err != nil {
			continue
		}
		for _, target := range extractHTMLIconLinks(finalURL, string(body)) {
			if !seen[target] {
				seen[target] = true
				if img, err := tryFetch(target); err == nil {
					return img, nil
				}
			}
		}
	}
	if allowExternal {
		if u, err := url.Parse(rawURL); err == nil {
			host := strings.ToLower(strings.TrimSpace(u.Hostname()))
			if host != "" && host != "localhost" && net.ParseIP(host) == nil && strings.Contains(host, ".") {
				if img, err := tryFetch("https://www.google.com/s2/favicons?domain=" + url.QueryEscape(host) + "&sz=64"); err == nil {
					return img, nil
				}
			}
		}
	}
	return nil, errInvalidFavicon
}

func parseHTMLAttrs(tag string) map[string]string {
	attrs := map[string]string{}
	for _, m := range htmlAttrRe.FindAllStringSubmatch(tag, -1) {
		attrs[strings.ToLower(m[1])] = strings.TrimSpace(cmp.Or(m[2], m[3], m[4]))
	}
	return attrs
}

func extractHTMLIconLinks(base *url.URL, htmlText string) []string {
	if base == nil {
		return nil
	}
	var high, normal, embedded []string
	resolve := func(rawHref, typ string) (string, bool) {
		href := strings.TrimSpace(strings.ReplaceAll(rawHref, `\/`, `/`))
		lower := strings.ToLower(href)
		if href == "" || strings.Contains(typ, "svg") || strings.HasSuffix(lower, ".svg") || strings.HasPrefix(lower, "data:") {
			return "", false
		}
		ref, err := url.Parse(href)
		if err != nil {
			return "", false
		}
		res := base.ResolveReference(ref)
		if (res.Scheme != "http" && res.Scheme != "https") || res.Hostname() == "" {
			return "", false
		}
		return res.String(), true
	}
	for _, tag := range linkTagRe.FindAllString(htmlText, 48) {
		a := parseHTMLAttrs(tag)
		if rel := strings.ToLower(a["rel"]); strings.Contains(rel, "icon") && !strings.Contains(rel, "mask-icon") {
			if u, ok := resolve(a["href"], strings.ToLower(a["type"])); ok {
				dst := pick(strings.Contains(rel, "apple-touch-icon"), &high, &normal)
				*dst = append(*dst, u)
			}
		}
	}
	for _, tag := range metaTagRe.FindAllString(htmlText, 48) {
		if a := parseHTMLAttrs(tag); strings.EqualFold(cmp.Or(a["name"], a["property"]), "msapplication-tileimage") {
			if u, ok := resolve(a["content"], ""); ok {
				normal = append(normal, u)
			}
		}
	}
	for _, m := range embeddedIconJSONRe.FindAllStringSubmatch(htmlText, 16) {
		if u, ok := resolve(m[1], ""); ok {
			embedded = append(embedded, u)
		}
	}
	return append(append(high, normal...), embedded...)
}

func decodeFaviconBytes(raw []byte) (image.Image, error) {
	if len(raw) == 0 || len(raw) > maxFaviconFileBytes {
		return nil, errInvalidFavicon
	}
	var img image.Image
	var err error
	if len(raw) >= 6 && raw[0] == 0 && raw[1] == 0 && raw[2] == 1 && raw[3] == 0 {
		img, err = decodeICO(raw)
	} else if cfg, _, cerr := image.DecodeConfig(bytes.NewReader(raw)); cerr != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxFaviconPixels {
		return nil, errInvalidFavicon
	} else {
		img, _, err = image.Decode(bytes.NewReader(raw))
	}
	if err != nil {
		return nil, err
	}
	return scaleFavicon(img), nil
}

func scaleFavicon(img image.Image) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return img
	}
	if largest := max(w, h); largest <= maxFaviconSide {
		switch img.(type) {
		case *image.RGBA, *image.NRGBA:
			return img
		}
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Copy(dst, image.Point{}, img, b, draw.Src, nil)
		return dst
	} else {
		w, h = max(1, w*maxFaviconSide/largest), max(1, h*maxFaviconSide/largest)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

func decodeICO(raw []byte) (image.Image, error) {
	le, count := binary.LittleEndian, int(binary.LittleEndian.Uint16(raw[4:6]))
	if count <= 0 || count > 64 || len(raw) < 6+count*16 {
		return nil, errInvalidFavicon
	}
	type icoEntry struct{ w, h, bpp, offset, size int }
	entries := make([]icoEntry, 0, count)
	for i := range count {
		off := 6 + i*16
		w, h := cmp.Or(int(raw[off]), 256), cmp.Or(int(raw[off+1]), 256)
		size, dataOff := int(le.Uint32(raw[off+8:off+12])), int(le.Uint32(raw[off+12:off+16]))
		if size > 0 && dataOff >= 6+count*16 && dataOff+size <= len(raw) {
			entries = append(entries, icoEntry{w, h, int(le.Uint16(raw[off+6 : off+8])), dataOff, size})
		}
	}
	slices.SortFunc(entries, func(a, b icoEntry) int { return cmp.Or(cmp.Compare(b.w*b.h, a.w*a.h), cmp.Compare(b.bpp, a.bpp)) })
	for _, e := range entries {
		p := raw[e.offset : e.offset+e.size]
		if bytes.HasPrefix(p, pngMagicHeader) {
			if cfg, err := png.DecodeConfig(bytes.NewReader(p)); err == nil && cfg.Width > 0 && cfg.Height > 0 && int64(cfg.Width)*int64(cfg.Height) <= maxFaviconPixels {
				if img, err := png.Decode(bytes.NewReader(p)); err == nil {
					return img, nil
				}
			}
			continue
		}
		if img, err := decodeICODIB(p, e.w, e.h); err == nil {
			return img, nil
		}
	}
	return nil, errInvalidFavicon
}

func decodeICODIB(data []byte, fbW, fbH int) (image.Image, error) {
	if len(data) < 40 {
		return nil, errInvalidFavicon
	}
	le := binary.LittleEndian
	hdr, bpp, comp := int(le.Uint32(data[0:4])), int(le.Uint16(data[14:16])), le.Uint32(data[16:20])
	w, h := cmp.Or(int(int32(le.Uint32(data[4:8]))), fbW), cmp.Or(int(int32(le.Uint32(data[8:12])))/2, fbH)
	if hdr < 40 || hdr > len(data) || comp != 0 || (bpp != 32 && bpp != 24) || w <= 0 || h <= 0 || int64(w)*int64(h) > maxFaviconPixels {
		return nil, errInvalidFavicon
	}
	bpx, rowStride := bpp/8, ((w*(bpp/8)+3)/4)*4
	xorSize := rowStride * h
	if hdr+xorSize > len(data) {
		return nil, errInvalidFavicon
	}
	xorData, maskStride := data[hdr:hdr+xorSize], ((w+31)/32)*4
	var maskData []byte
	if hdr+xorSize+maskStride*h <= len(data) {
		maskData = data[hdr+xorSize : hdr+xorSize+maskStride*h]
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		row := xorData[(h-1-y)*rowStride:]
		for x := range w {
			px, a := x*bpx, uint8(255)
			if bpp == 32 {
				a = row[px+3]
			} else if maskData != nil && maskData[(h-1-y)*maskStride+x/8]&(0x80>>uint(x%8)) != 0 {
				a = 0
			}
			out.SetNRGBA(x, y, color.NRGBA{R: row[px+2], G: row[px+1], B: row[px], A: a})
		}
	}
	return out, nil
}
