package components

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
)

func testProfileMember() *api.MemberInfo {
	return &api.MemberInfo{
		ID:       12345,
		Username: "gnakzz",
		Bio:      "写代码，也写点别的。",
		Website:  "https://example.com/blog",
		GitHub:   "github.com/gnakzz",
		URL:      "https://www.v2ex.com/member/gnakzz",
		Pro:      1,
		Created:  time.Date(2018, 5, 20, 0, 0, 0, 0, time.Local).Unix(),
	}
}

// TestTopicHeaderAvatarOpensProfileCard checks that clicking the author's
// avatar opens the member profile card, and that the card shows the fields
// the topic payload carries and closes from its button.
func TestTopicHeaderAvatarOpensProfileCard(t *testing.T) {
	member := testProfileMember()
	tw := &TopicWindow{
		topic: &api.TopicInfo{
			ID: 1, Title: "示例主题", Replies: 5, Stars: 1,
			Created: time.Date(2026, 12, 23, 23, 3, 0, 0, time.Local).Unix(),
			Member:  member,
		},
	}

	tt := ui.NewTester(tw.header, 460, 160)
	if err := tt.Click("查看 gnakzz 的资料"); err != nil {
		t.Fatalf("click avatar: %v", err)
	}
	if !tw.profileOpen || tw.profileMember != member {
		t.Fatalf("avatar click did not open the profile card: open=%v member=%v",
			tw.profileOpen, tw.profileMember)
	}

	card := ui.NewTester(func(c *ui.Context) {
		useAppTheme(c)
		th := c.Theme()
		ui.Column(c).Fill().Background(th.Surface).Children(func() {
			ui.Text(c, "背景").FontSize(14).TextColor(th.Text).Padding(24)
		})
		tw.profileCardModal(c)
	}, 720, 480)
	for _, want := range []string{
		"gnakzz", "PRO", "加入于 2018-05-20", "写代码，也写点别的。",
		"主页", "www.v2ex.com/member/gnakzz",
		"网站", "example.com/blog",
		"GitHub", "github.com/gnakzz",
	} {
		if !card.HasText(want) {
			t.Errorf("profile card is missing %q, got %q", want, card.Texts())
		}
	}
	if err := card.Click("关闭"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	if tw.profileOpen {
		t.Errorf("close button did not dismiss the profile card")
	}
}

// TestProfileCardAvatarOpensLightboxAboveCard checks that clicking the avatar
// inside the profile card opens it enlarged in the lightbox over the card,
// and that closing the preview returns to the card.
func TestProfileCardAvatarOpensLightboxAboveCard(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 90, G: 160, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode avatar: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()

	avatarURL := srv.URL + "/avatar.png"
	if src, err := loadPicture("", avatarURL, true, nil); err != nil || src == nil {
		t.Fatalf("preload avatar = (%v, %v)", src, err)
	}

	member := testProfileMember()
	member.AvatarLarge = avatarURL
	tw := &TopicWindow{profileOpen: true, profileMember: member}
	tt := ui.NewTester(func(c *ui.Context) {
		useAppTheme(c)
		th := c.Theme()
		ui.Column(c).Fill().Background(th.Surface).Children(func() {
			ui.Text(c, "背景").FontSize(14).TextColor(th.Text).Padding(24)
		})
		tw.profileCardModal(c)
		tw.pictureOverlay(c)
	}, 720, 480)

	if err := tt.Click("放大查看 gnakzz 的头像"); err != nil {
		t.Fatalf("click avatar in card: %v", err)
	}
	tt.Frame()
	if tw.lightbox == nil {
		t.Fatal("clicking the card avatar did not open the lightbox")
	}
	if !tw.profileOpen {
		t.Fatal("opening the avatar preview should keep the profile card open behind it")
	}
	if tw.lightbox.scale <= 1 {
		t.Errorf("lightbox scale = %v, want the 64px avatar enlarged", tw.lightbox.scale)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tw.lightbox != nil {
		t.Fatal("Escape should close the avatar preview")
	}
	if !tw.profileOpen {
		t.Fatal("closing the avatar preview should leave the profile card open")
	}
}

// TestProfileCardFallsBackWhenBioMissing checks the quiet placeholder and the
// profile link built from the username when the member left those fields out.
func TestProfileCardFallsBackWhenBioMissing(t *testing.T) {
	tw := &TopicWindow{
		profileOpen:   true,
		profileMember: &api.MemberInfo{Username: "plain"},
	}
	tt := ui.NewTester(tw.profileCardModal, 720, 480)
	for _, want := range []string{
		"plain", "这个账号还没有填写简介。",
		"主页", "www.v2ex.com/member/plain",
	} {
		if !tt.HasText(want) {
			t.Errorf("profile card is missing %q, got %q", want, tt.Texts())
		}
	}
	if tt.HasText("网站") || tt.HasText("GitHub") {
		t.Errorf("empty website and GitHub should not show link rows, got %q", tt.Texts())
	}
}

// TestProfileLinkFormatting checks that bare addresses get a scheme for the
// browser and show without one in the card.
func TestProfileLinkFormatting(t *testing.T) {
	if got := profileLinkHref("github.com/gnakzz"); got != "https://github.com/gnakzz" {
		t.Errorf("profileLinkHref = %q", got)
	}
	if got := profileLinkHref("https://example.com/blog"); got != "https://example.com/blog" {
		t.Errorf("profileLinkHref kept scheme = %q", got)
	}
	if got := profileLinkHref("  "); got != "" {
		t.Errorf("profileLinkHref blank = %q, want empty", got)
	}
	if got := profileLinkLabel("https://example.com/blog/"); got != "example.com/blog" {
		t.Errorf("profileLinkLabel = %q", got)
	}
	if got := profileLinkLabel("https://www.v2ex.com/member/gnakzz"); got != "www.v2ex.com/member/gnakzz" {
		t.Errorf("profileLinkLabel = %q", got)
	}
}
