package heroimage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // PNG を読めるようにする(書き出しは JPEG だけ)
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"golang.org/x/image/draw"
)

// 取り込む画像の制限。LINE の画像の上限(1024×1024 px、1 MB 以下を推奨)に収める。
const (
	maxDownloadBytes = 10 << 20 // 取得する画像の大きさの上限
	maxSourcePixels  = 40_000_000
	maxSide          = 1024
	maxOutputBytes   = 1 << 20
	fetchTimeout     = 15 * time.Second
	maxRedirects     = 3
)

// errRejected は、画像として受け付けない(何度取り直しても同じ結果になる)失敗。
// これに当たる URL は記録し、次からは取りに行かない。
var errRejected = errors.New("画像として受け付けない")

func reject(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errRejected, fmt.Sprintf(format, args...))
}

// blockedPrefixes は、グローバルでない(内部の、または特別な用途の)アドレス。
// Cloud Run の中から、メタデータサーバ(169.254.169.254)や内部の宛先を取りに行かないようにする(SSRF の対策)。
var blockedPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
		"::/128", "::1/128", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16",
		"fc00::/7", "fe80::/10", "ff00::/8",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// isPublic は、取りに行ってよい(インターネット上の)アドレスかを返す。
func isPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// checkSource は、取り込む前に URL の形を検査する。
func checkSource(raw string, anyPort bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, reject("URL として読めない")
	}
	switch {
	case u.Scheme != "https":
		return nil, reject("https の URL だけを受け付ける: %q", u.Scheme)
	case u.Hostname() == "":
		return nil, reject("ホスト名がない")
	case u.User != nil:
		return nil, reject("ユーザー名やパスワードを含む URL は受け付けない")
	case !anyPort && u.Port() != "" && u.Port() != "443":
		return nil, reject("443 以外のポートは受け付けない")
	}
	return u, nil
}

// fetcher は、外部の画像を、安全に取得する。
type fetcher struct {
	client *http.Client
	// anyPort は、443 以外のポートも許す(テストの手元サーバのためだけ)。
	anyPort bool
}

// newFetcher は fetcher を作る。allow は、接続してよいアドレスかを判定する(テストで差し替える)。
func newFetcher(allow func(netip.Addr) bool, transport *http.Transport) *fetcher {
	if transport == nil {
		transport = &http.Transport{}
	}
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		// 名前解決のあと、実際に接続するアドレスで判定する(DNS で内部のアドレスに向けられても防ぐ)
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !allow(ap.Addr()) {
				return reject("インターネット上でないアドレスには接続しない: %s", address)
			}
			return nil
		},
	}
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext
	f := &fetcher{}
	f.client = &http.Client{
		Transport: transport,
		Timeout:   fetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return reject("リダイレクトが多すぎる")
			}
			_, err := checkSource(req.URL.String(), f.anyPort)
			return err
		},
	}
	return f
}

// fetch は、画像を取得し、作り直した JPEG を返す。
// 元の画像は、そのまま保存しない。読めた画素だけを描き直すため、画像以外のデータや、埋め込まれた情報は残らない。
func (f *fetcher) fetch(ctx context.Context, raw string) ([]byte, error) {
	u, err := checkSource(raw, f.anyPort)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, reject("リクエストを作れない")
	}
	req.Header.Set("Accept", "image/png, image/jpeg")
	req.Header.Set("User-Agent", "kototech-line-notification")
	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, errRejected) {
			return nil, err
		}
		return nil, fmt.Errorf("画像の取得: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("画像の取得: status %d", resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return nil, reject("画像を取得できない: status %d", resp.StatusCode)
	case resp.ContentLength > maxDownloadBytes:
		return nil, reject("画像が大きすぎる: %d バイト", resp.ContentLength)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("画像の取得: %w", err)
	}
	if len(body) > maxDownloadBytes {
		return nil, reject("画像が大きすぎる: %d バイトを超える", maxDownloadBytes)
	}
	return rerender(body)
}

// rerender は、PNG / JPEG を読み、長辺 1024 px 以下・1 MB 以下の JPEG に描き直す。
func rerender(data []byte) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") {
		return nil, reject("PNG か JPEG の画像として読めない")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxSourcePixels {
		return nil, reject("画素数が多すぎる: %d×%d", cfg.Width, cfg.Height)
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, reject("画像として読めない")
	}

	w, h := cfg.Width, cfg.Height
	if w > maxSide || h > maxSide {
		if w >= h {
			w, h = maxSide, max(1, h*maxSide/w)
		} else {
			w, h = max(1, w*maxSide/h), maxSide
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// 透明な部分は、白にする(JPEG は透明を持てない)
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)

	for _, q := range []int{85, 70, 55} {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: q}); err != nil {
			return nil, fmt.Errorf("JPEG への書き出し: %w", err)
		}
		if buf.Len() <= maxOutputBytes {
			return buf.Bytes(), nil
		}
	}
	return nil, reject("描き直しても 1 MB に収まらない")
}
