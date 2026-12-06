package components

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // looksLikeEmoticon decodes the pictures it classifies
	_ "image/jpeg" // looksLikeEmoticon decodes the pictures it classifies
	_ "image/png"  // looksLikeEmoticon decodes the pictures it classifies
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// maxAvatarCache caps the decoded pictures kept in memory: a long
	// session scrolling nodes and replies must not grow the cache without
	// end. The oldest go first and are downloaded again if a later frame
	// shows them.
	maxAvatarCache = 240
	// maxImageDownloads bounds how many pictures download at once. A topic
	// can show hundreds of avatars and reply pictures, and firing them all
	// at the proxy would starve the API requests that load the next page.
	maxImageDownloads = 6
	// imageRequestTimeout is how long one picture download may take. Large
	// pictures through a slow proxy can need several seconds, so the limit
	// is well above an avatar's usual time.
	imageRequestTimeout = 20 * time.Second
	// imageDownloadAttempts is how many times a picture is requested before
	// it is reported as failed. A proxy can drop a TLS handshake once and
	// answer the next request normally.
	imageDownloadAttempts = 2
	// imageRetryBackoff pauses between two attempts at the same picture.
	imageRetryBackoff = 500 * time.Millisecond
	// imageFailureTTL is how long a failed picture stays failed in the
	// cache. After it, a redraw starts a new download, so a transient
	// failure does not leave the picture broken for the whole session.
	imageFailureTTL = 30 * time.Second
)

// imageUserAgent is a browser's user agent. Picture hosts such as imgur
// answer Go's default one with 429, so the downloads ask as a browser does.
const imageUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) " +
	"AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

// cachedPicture is one picture's download: done closes once img and err are
// set. Entries are shared by avatars, reply pictures and Markdown images, so
// the same URL is fetched once no matter how many views show it.
type cachedPicture struct {
	done     chan struct{}
	img      ui.ImageSource
	err      error
	failedAt time.Time
}

// avatars caches decoded pictures by URL. Decoding happens off the UI thread,
// so a row draws its fallback icon until the picture is ready; a failed load
// is cached too, which keeps a broken URL from being retried every frame.
var avatars = struct {
	sync.Mutex
	entries map[string]*cachedPicture
	order   []string
	// emoticons names the pictures that look like emojis or stickers, which
	// a reply shows at the size of its words rather than across the pane.
	emoticons map[string]bool
}{entries: map[string]*cachedPicture{}, emoticons: map[string]bool{}}

// imageSlots limits concurrent picture downloads. Every fetch goes through
// it, including Markdown's own loaders.
var imageSlots = make(chan struct{}, maxImageDownloads)

// avatarClients caches one HTTP client per proxy. Downloads do not reuse the
// API client: it carries the V2EX bearer token and the CDN is another host.
var avatarClients = struct {
	sync.Mutex
	byProxy map[string]*http.Client
}{byProxy: map[string]*http.Client{}}

// avatarClient returns the client used for proxy, building it once and
// keeping the defaults of http.DefaultTransport (HTTP/2, timeouts, dial
// behavior) apart from the proxy.
func avatarClient(proxy string) *http.Client {
	avatarClients.Lock()
	defer avatarClients.Unlock()

	if client, ok := avatarClients.byProxy[proxy]; ok {
		return client
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if proxy != "" {
		if parsed, err := url.Parse(proxy); err == nil {
			transport.Proxy = http.ProxyURL(parsed)
		}
	}

	client := &http.Client{Timeout: imageRequestTimeout, Transport: transport}
	avatarClients.byProxy[proxy] = client
	return client
}

// nodeAvatar returns the decoded avatar at url, or nil while it is still
// downloading or when it cannot be loaded. The download starts in the
// background on first use, and the view redraws once it finishes.
func (v *View) nodeAvatar(proxyURL string, url string) ui.ImageSource {
	return avatarImage(proxyURL, url, v.invalidateSoon)
}

// nodeAvatarBitmap returns the avatar as a bitmap, as widgets like
// ui.Avatar take one; SVG pictures and pending or failed loads return nil.
func (v *View) nodeAvatarBitmap(proxyURL string, url string) *ui.Bitmap {
	return avatarBitmap(proxyURL, url, v.invalidateSoon)
}

// avatarImage is the shared loader: invalidate, when set, redraws the
// window that shows the avatar once it is ready.
func avatarImage(proxyURL string, url string, invalidate func()) ui.ImageSource {
	img, _ := loadPicture(proxyURL, url, false, invalidate)
	return img
}

// emoticonPicture reports whether the picture at url looks like an emoji or
// a sticker, which replies draw small beside the text.
func emoticonPicture(url string) bool {
	avatars.Lock()
	defer avatars.Unlock()
	return avatars.emoticons[url]
}

// avatarBitmap loads the avatar and keeps it only if it is a bitmap.
func avatarBitmap(proxyURL string, url string, invalidate func()) *ui.Bitmap {
	source, _ := loadPicture(proxyURL, url, false, invalidate)
	img, _ := source.(*ui.Bitmap)
	return img
}

// loadPicture returns the picture at url from the shared cache, starting a
// download when it is not there. With wait true it waits for that download,
// as Markdown's LoadImage does; without it, the caller keeps drawing and is
// redrawn through invalidate when the picture arrives.
func loadPicture(proxyURL, url string, wait bool, invalidate func()) (ui.ImageSource, error) {
	if url == "" {
		return nil, fmt.Errorf("empty image URL")
	}

	avatars.Lock()
	if entry, ok := avatars.entries[url]; ok {
		select {
		case <-entry.done:
			// A failed picture is retried after a pause, so one timeout or
			// dropped handshake does not break it for the whole session.
			if entry.err == nil || time.Since(entry.failedAt) < imageFailureTTL {
				avatars.Unlock()
				return entry.img, entry.err
			}
			delete(avatars.entries, url)
			removeAvatarOrder(url)
		default:
			avatars.Unlock()
			if wait {
				<-entry.done
				return entry.img, entry.err
			}
			return nil, nil
		}
	}

	entry := &cachedPicture{done: make(chan struct{})}
	avatars.entries[url] = entry
	avatars.Unlock()

	if wait {
		img, err, emoticon := fetchPicture(proxyURL, url)
		finishPicture(url, entry, img, err, emoticon)
		return img, err
	}

	go func() {
		img, err, emoticon := fetchPicture(proxyURL, url)
		finishPicture(url, entry, img, err, emoticon)
		if invalidate == nil {
			return
		}
		if img != nil {
			invalidate()
			return
		}
		// Ask for a redraw once the failure is old enough to retry; the
		// frame then starts a fresh download through loadPicture.
		time.AfterFunc(imageFailureTTL+100*time.Millisecond, invalidate)
	}()

	return nil, nil
}

// finishPicture publishes a download's result and closes its done channel,
// so the callers waiting in loadPicture can read it.
func finishPicture(url string, entry *cachedPicture, img ui.ImageSource, err error, emoticon bool) {
	avatars.Lock()
	entry.img, entry.err = img, err
	if err != nil {
		entry.failedAt = time.Now()
	}
	if emoticon {
		avatars.emoticons[url] = true
	}
	// A retried picture must not appear twice in the eviction order: the
	// older entry would later evict the fresh one.
	removeAvatarOrder(url)
	avatars.order = append(avatars.order, url)
	for len(avatars.order) > maxAvatarCache {
		oldest := avatars.order[0]
		avatars.order = avatars.order[1:]
		delete(avatars.entries, oldest)
		delete(avatars.emoticons, oldest)
	}
	avatars.Unlock()
	close(entry.done)
}

// removeAvatarOrder drops url from the eviction order. The caller holds
// avatars's lock.
func removeAvatarOrder(url string) {
	kept := avatars.order[:0]
	for _, value := range avatars.order {
		if value != url {
			kept = append(kept, value)
		}
	}
	avatars.order = kept
}

// fetchPicture downloads and decodes one picture, turning a failed load into
// an error for Markdown's LoadImage.
func fetchPicture(proxyURL, url string) (ui.ImageSource, error, bool) {
	img, emoticon := downloadAvatar(proxyURL, url)
	if img == nil {
		return nil, fmt.Errorf("cannot load image %q", url), false
	}
	return img, nil, emoticon
}

// downloadAvatar fetches and decodes one picture, trying again after a
// transient failure. It returns nil when every attempt fails. The second
// result reports whether the picture looks like an emoji or sticker.
func downloadAvatar(proxyURL string, url string) (ui.ImageSource, bool) {
	imageSlots <- struct{}{}
	defer func() { <-imageSlots }()

	for attempt := 1; attempt <= imageDownloadAttempts; attempt++ {
		img, emoticon, retry := downloadAvatarOnce(proxyURL, url)
		if img != nil {
			return img, emoticon
		}
		if !retry || attempt == imageDownloadAttempts {
			break
		}
		time.Sleep(imageRetryBackoff)
	}
	return nil, false
}

// downloadAvatarOnce makes one attempt at a picture's download. retry says
// whether another attempt may help: a timeout, a dropped connection or a
// server error is transient, while a missing picture or a decode failure is
// not.
func downloadAvatarOnce(proxyURL string, url string) (ui.ImageSource, bool, bool) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, false, false
	}
	req.Header.Set("User-Agent", imageUserAgent)
	req.Header.Set("Accept", "image/*,*/*;q=0.8")

	resp, err := avatarClient(proxyURL).Do(req)
	if err != nil {
		return nil, false, true
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		retry := resp.StatusCode >= http.StatusInternalServerError ||
			resp.StatusCode == http.StatusTooManyRequests
		return nil, false, retry
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, false, true
	}

	img, err := ui.DecodeImage(body)
	if err != nil {
		return nil, false, false
	}
	return img, looksLikeEmoticon(body), false
}

// maxEmoticonSide is the largest side a picture may have and still count as
// an emoticon; a screenshot is usually wider.
const maxEmoticonSide = 1024

// maxEmoticonBytes bounds what looksLikeEmoticon decodes, so a large
// picture costs its header only. The limit also keeps a sticker's likely
// size in mind: an emoji file is small.
const maxEmoticonBytes = 2 << 20

// looksLikeEmoticon reports whether a picture is probably an emoji or a
// sticker: a transparent edge, as those have and screenshots do not, on a
// picture small enough to be one. Only the header is read for a picture too
// large to be an emoticon.
func looksLikeEmoticon(body []byte) bool {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return false
	}
	if cfg.Width < 16 || cfg.Height < 16 ||
		cfg.Width > maxEmoticonSide || cfg.Height > maxEmoticonSide ||
		len(body) > maxEmoticonBytes {
		return false
	}
	// Emojis are square, or near it; a wide picture with transparency is
	// more likely a logo or a diagram.
	if ratio := float64(cfg.Width) / float64(cfg.Height); ratio < 0.7 || ratio > 1.4 {
		return false
	}

	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return false
	}

	// An emoji's round shape leaves its corners and the middle of its top
	// and bottom edges clear; a screenshot paints every one of them.
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	points := [][2]int{
		{0, 0}, {w - 1, 0}, {0, h - 1}, {w - 1, h - 1},
		{w / 2, 0}, {w / 2, h - 1}, {0, h / 2}, {w - 1, h / 2},
	}
	for _, p := range points {
		if _, _, _, alpha := img.At(b.Min.X+p[0], b.Min.Y+p[1]).RGBA(); alpha < 0xffff {
			return true
		}
	}
	return false
}

// resolveImageURL makes a picture address in Markdown absolute against the
// site, for the addresses that come without a scheme.
func resolveImageURL(raw string) string {
	link := strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(link, "//"):
		return "https:" + link
	case strings.HasPrefix(link, "http://"), strings.HasPrefix(link, "https://"):
		return link
	}
	if !strings.HasPrefix(link, "/") {
		link = "/" + link
	}
	return "https://www.v2ex.com" + link
}

// markdownImages is a markdown.Options LoadImage that fetches through the
// app's proxy, so pictures in a topic's body and its replies show as
// pictures instead of their descriptions. It shares the avatar cache, so a
// sticker used in many replies is downloaded once.
func markdownImages(proxyURL string) func(string) (ui.ImageSource, error) {
	return func(raw string) (ui.ImageSource, error) {
		link := resolveImageURL(raw)
		return loadPicture(proxyURL, link, true, nil)
	}
}
