package heroimage

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
)

type fakeObjects struct {
	objects map[string][]byte
	err     error
}

func (f *fakeObjects) exists(_ context.Context, name string) (bool, error) {
	_, ok := f.objects[name]
	return ok, f.err
}

func (f *fakeObjects) put(_ context.Context, name, _ string, data []byte) error {
	if f.err != nil {
		return f.err
	}
	f.objects[name] = data
	return nil
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, 0, color.NRGBA{R: 200, A: 128})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// newTestStore は、TLS の手元サーバと、それに接続できる Store を作る。
func newTestStore(t *testing.T, h http.HandlerFunc) (*Store, *fakeObjects, string, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	transport := srv.Client().Transport.(*http.Transport).Clone()
	objects := &fakeObjects{objects: map[string][]byte{}}
	f := newFetcher(allowAll, transport)
	f.anyPort = true
	return newStore(objects, f, "test-bucket", nil), objects, srv.URL, &calls
}

func TestPrepare_StoresRerenderedImageOnce(t *testing.T) {
	src := pngBytes(t, 1280, 672)
	store, objects, base, calls := newTestStore(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(src) })
	ctx := t.Context()

	if u, _ := store.URL(ctx, base+"/a.png"); u != "" {
		t.Fatalf("取り込む前は空のはず: %q", u)
	}
	for range 2 {
		if err := store.Prepare(ctx, base+"/a.png"); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("取得は 1 回だけのはず: %d", calls.Load())
	}
	u, err := store.URL(ctx, " "+base+"/a.png ")
	name, _ := keys(base + "/a.png")
	if err != nil || u != "https://storage.googleapis.com/test-bucket/"+name {
		t.Fatalf("公開 URL = %q, %v", u, err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(objects.objects[name]))
	if err != nil || format != "jpeg" || cfg.Width != 1024 || cfg.Height != 537 {
		t.Errorf("長辺 1024 px の JPEG に描き直すはず: %s %dx%d %v", format, cfg.Width, cfg.Height, err)
	}
	if other, _ := keys(base + "/a.png?v=2"); other == name {
		t.Error("クエリが違えば、別のキーのはず")
	}
}

func TestPrepare_RejectsAndRemembers(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"画像でない", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) }, "PNG か JPEG"},
		{"404", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }, "status 404"},
		{"大きすぎる", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "20000000")
			w.WriteHeader(http.StatusOK)
		}, "大きすぎる"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, objects, base, calls := newTestStore(t, tt.handler)
			err := store.Prepare(t.Context(), base+"/x")
			if !errors.Is(err, errRejected) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
			_, rejectedName := keys(base + "/x")
			if _, ok := objects.objects[rejectedName]; !ok {
				t.Error("受け付けなかったことを記録するはず")
			}
			if err := store.Prepare(t.Context(), base+"/x"); err != nil || calls.Load() != 1 {
				t.Errorf("記録したら、取りに行かないはず: %v, %d 回", err, calls.Load())
			}
		})
	}
}

func TestPrepare_TemporaryFailureIsRetried(t *testing.T) {
	store, objects, base, calls := newTestStore(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	for range 2 {
		err := store.Prepare(t.Context(), base+"/x")
		if err == nil || errors.Is(err, errRejected) {
			t.Fatalf("一時的な失敗として返るはず: %v", err)
		}
	}
	if len(objects.objects) != 0 || calls.Load() != 2 {
		t.Errorf("記録せず、次はやり直すはず: %v, %d 回", objects.objects, calls.Load())
	}
}

func TestCheckSource(t *testing.T) {
	for _, raw := range []string{
		"http://example.com/a.png", "ftp://example.com/a.png", "https:///a.png",
		"https://user:pass@example.com/a.png", "https://example.com:8443/a.png", "javascript:alert(1)",
	} {
		if _, err := checkSource(raw, false); !errors.Is(err, errRejected) {
			t.Errorf("%q は受け付けないはず: %v", raw, err)
		}
	}
	if _, err := checkSource(" https://example.com/a.png?x=1 ", false); err != nil {
		t.Errorf("https の URL は受け付けるはず: %v", err)
	}
}

func TestIsPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8": true, "2001:4860:4860::8888": true,
		"127.0.0.1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false,
		"169.254.169.254": false, "100.64.0.1": false, "0.0.0.0": false, "::1": false,
		"fd00::1": false, "fe80::1": false, "::ffff:127.0.0.1": false, "::ffff:169.254.169.254": false,
	} {
		if got := isPublic(netip.MustParseAddr(addr)); got != want {
			t.Errorf("isPublic(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestFetch_RefusesPrivateAddresses(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { t.Error("接続してはいけない") }))
	t.Cleanup(srv.Close)
	f := newFetcher(isPublic, srv.Client().Transport.(*http.Transport).Clone())
	f.anyPort = true
	if _, err := f.fetch(t.Context(), srv.URL+"/a.png"); !errors.Is(err, errRejected) {
		t.Errorf("127.0.0.1 には接続しないはず: %v", err)
	}
}

func TestFetch_RefusesRedirectToHTTP(t *testing.T) {
	store, _, base, _ := newTestStore(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/a.png", http.StatusFound)
	})
	if err := store.Prepare(t.Context(), base+"/x"); !errors.Is(err, errRejected) {
		t.Errorf("http へのリダイレクトは受け付けないはず: %v", err)
	}
}

func TestRerender(t *testing.T) {
	var small bytes.Buffer
	_ = jpeg.Encode(&small, image.NewRGBA(image.Rect(0, 0, 300, 200)), nil)
	out, err := rerender(small.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if cfg, _, _ := image.DecodeConfig(bytes.NewReader(out)); cfg.Width != 300 || cfg.Height != 200 {
		t.Errorf("小さい画像は、大きさを変えないはず: %dx%d", cfg.Width, cfg.Height)
	}
	if cfg, _, _ := image.DecodeConfig(bytes.NewReader(must(rerender(pngBytes(t, 600, 2400))))); cfg.Width != 256 || cfg.Height != 1024 {
		t.Errorf("縦長は、高さを 1024 px にするはず: %dx%d", cfg.Width, cfg.Height)
	}
	if _, err := rerender([]byte("GIF89a")); !errors.Is(err, errRejected) {
		t.Errorf("PNG / JPEG 以外は受け付けないはず: %v", err)
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}
