package components

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

const (
	// minBase64Token is the shortest run worth offering to decode. Shorter
	// runs are usually ordinary words that happen to use the same alphabet.
	minBase64Token = 12
	// maxBase64Token bounds what one reply can decode in a frame. A huge
	// blob would otherwise cost more than the decoded text is worth.
	maxBase64Token = 8 << 10
)

// base64Token finds runs that could be base64. Whether a run decodes to text
// is checked after the match, as ordinary words share the alphabet.
var base64Token = regexp.MustCompile(fmt.Sprintf(`[A-Za-z0-9+/]{%d,}={0,2}`, minBase64Token))

// base64Block is one Base64 run in a reply and the text it decodes to.
type base64Block struct {
	encoded string
	decoded string
}

// findBase64Blocks returns the runs in content that decode to readable text.
// A run must stand apart from words and URLs, so a path segment or a longer
// token is not cut in half.
func findBase64Blocks(content string) []base64Block {
	var blocks []base64Block
	seen := map[string]bool{}
	for _, m := range base64Token.FindAllStringIndex(content, -1) {
		if m[1]-m[0] > maxBase64Token {
			continue
		}
		if !base64Boundary(content, m[0], m[1]) {
			continue
		}

		token := content[m[0]:m[1]]
		if seen[token] {
			continue
		}
		decoded, ok := decodeBase64Text(token)
		if !ok {
			continue
		}
		seen[token] = true
		blocks = append(blocks, base64Block{encoded: token, decoded: decoded})
	}
	return blocks
}

// base64Boundary reports whether the run at start:end stands on its own.
// Whitespace and punctuation separate it; URL characters and the Base64
// alphabet itself do not.
func base64Boundary(content string, start, end int) bool {
	if start > 0 {
		before, _ := utf8.DecodeLastRuneInString(content[:start])
		if !base64BoundaryRune(before) {
			return false
		}
	}
	if end < len(content) {
		after, _ := utf8.DecodeRuneInString(content[end:])
		if !base64BoundaryRune(after) {
			return false
		}
	}
	return true
}

func base64BoundaryRune(r rune) bool {
	if unicode.IsSpace(r) {
		return true
	}
	switch r {
	case '/', '+', '-', '_', '=', '\\':
		// Part of a URL, a path or a longer token.
		return false
	}
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

// decodeBase64Text decodes a run and keeps it only when it is readable text.
// Missing padding is accepted, as Base64 in the wild often omits it.
func decodeBase64Text(token string) (string, bool) {
	encoded := token
	if rem := len(encoded) % 4; rem != 0 {
		if rem == 1 {
			return "", false
		}
		encoded += strings.Repeat("=", 4-rem)
	}

	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) == 0 || !utf8.Valid(raw) {
		return "", false
	}

	text := string(raw)
	hasText := false
	for _, r := range text {
		switch r {
		case '\n', '\r', '\t':
			continue
		}
		if !unicode.IsPrint(r) {
			return "", false
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			hasText = true
		}
	}
	if !hasText {
		return "", false
	}
	return strings.TrimSpace(text), true
}

const (
	// base64CloseDelay lets the pointer cross the gap from a chip to its
	// card, or leave and come back, without the card flickering away.
	base64CloseDelay = 250 * time.Millisecond
	// base64CopiedFor is how long a card says its text was copied.
	base64CopiedFor = 1500 * time.Millisecond
)

// base64CardKey names one Base64 run of one reply.
type base64CardKey struct {
	replyID int
	block   int
}

// replyBase64 adds a quiet chip for each Base64 run in one reply. Hovering
// a chip shows what it decodes to in a card floating above it; clicking the
// chip, or the card's copy button, puts the decoded text on the clipboard.
// The original Base64 stays in the reply where the author wrote it.
func (t *TopicWindow) replyBase64(c *ui.Context, replyID int, blocks []base64Block) {
	for i, block := range blocks {
		t.base64Chip(c, base64CardKey{replyID: replyID, block: i}, block, len(blocks))
	}
}

// base64Chip draws one Base64 run's chip and, while the pointer is on it or
// on its card, the card itself.
func (t *TopicWindow) base64Chip(c *ui.Context, key base64CardKey, block base64Block, count int) {
	th := c.Theme()

	label := "Base64"
	if count > 1 {
		label = fmt.Sprintf("Base64 %d", key.block+1)
	}

	chip := ui.ButtonBase(c).Label(label).
		Description("悬停查看解码内容，点击复制").
		AlignSelf(ui.Start).
		Padding(2, 6).
		Gap(4).
		Radius(4).
		Cursor(ui.CursorPointer)
	if chip.Hovered() {
		chip.Background(th.Surface)
	}
	chip.Children(func() {
		ui.Icon(c, icons.Copy).FontSize(10).TextColor(th.TextMuted)
		ui.Text(c, label).FontSize(10).TextColor(th.TextMuted)
	}).OnClick(func() {
		t.base64Copy(c, key, block)
	})

	if chip.Hovered() {
		if !t.base64CardOpen || t.base64Card != key {
			t.base64Card = key
			t.base64CardOpen = true
			t.base64PanelHovered = false
		}
		t.base64LeaveAt = time.Time{}
	}
	if !t.base64CardOpen || t.base64Card != key {
		return
	}

	// The card may close only after the pointer has left both the chip and
	// the card, and the grace period has passed. Closing before building
	// the card keeps the final frame from painting it once more.
	if !chip.Hovered() && !t.base64PanelHovered {
		if t.base64LeaveAt.IsZero() {
			t.base64LeaveAt = c.Now().Add(base64CloseDelay)
			c.After(base64CloseDelay)
		} else if !c.Now().Before(t.base64LeaveAt) {
			t.base64CardOpen = false
			t.base64LeaveAt = time.Time{}
			return
		}
	}

	t.base64Preview(c, chip, key, block)
	switch {
	case chip.Hovered() || t.base64PanelHovered:
		t.base64LeaveAt = time.Time{}
	case t.base64LeaveAt.IsZero():
		// The pointer left the card during this build: the card was
		// hovered last frame, so the check above could not start the
		// grace period yet.
		t.base64LeaveAt = c.Now().Add(base64CloseDelay)
		c.After(base64CloseDelay)
	}
}

// base64Preview draws the decoded text in a card attached above the chip.
// The card takes the pointer, so its copy button can be clicked; its look
// is deliberately quieter than a dialog, as it only explains the chip.
func (t *TopicWindow) base64Preview(c *ui.Context, anchor ui.Element, key base64CardKey, block base64Block) {
	th := c.Theme()
	hovered := false

	ui.Overlay(c, func() {
		panel := ui.Box(c).Absolute().
			AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).
			Margin(0, 0, 6, 0).
			Role(ui.RolePopup).
			MaxWidth(320).
			Padding(10).
			Radius(8).
			Background(th.Surface).
			Border(1, th.Border.Alpha(0.5)).
			Shadow(0, 4, 16, 0, ui.RGBA(0, 0, 0, 0.18))
		panel.Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, "Base64 解码").FontSize(10).TextColor(th.TextMuted)
					ui.Spacer(c)
					t.base64CopyButton(c, key, block)
				})
				ui.Text(c, block.decoded).FontSize(12).
					TextColor(th.Text).MaxLines(10)
			})
		})
		if panel.Hovered() {
			hovered = true
		}
		if panel.OverlayShortcut(0, ui.KeyEscape) {
			t.base64CardOpen = false
			t.base64LeaveAt = time.Time{}
			hovered = false
		}
	})

	if t.base64CardOpen && t.base64Card == key {
		t.base64PanelHovered = hovered
	}
}

// base64CopyButton draws the card's copy action, which confirms the copy
// for a moment.
func (t *TopicWindow) base64CopyButton(c *ui.Context, key base64CardKey, block base64Block) {
	th := c.Theme()
	label := "复制"
	color := th.TextMuted
	if t.base64JustCopied(c, key) {
		label = "已复制"
		color = th.Accent
	}

	button := ui.ButtonBase(c).Label(label).
		Padding(2, 6).
		Radius(4).
		Background(th.Background).
		Border(1, th.Border.Alpha(0.35)).
		Cursor(ui.CursorPointer)
	if button.Hovered() {
		button.Background(th.Surface)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(color)
	}).OnClick(func() {
		t.base64Copy(c, key, block)
	})
}

// base64JustCopied reports whether this block was copied moments ago, so
// the card can say so instead of copying again silently.
func (t *TopicWindow) base64JustCopied(c *ui.Context, key base64CardKey) bool {
	return !t.base64CopiedAt.IsZero() && t.base64Copied == key &&
		c.Now().Sub(t.base64CopiedAt) < base64CopiedFor
}

// base64Copy puts a block's decoded text on the clipboard and asks for a
// frame to show the confirmation.
func (t *TopicWindow) base64Copy(c *ui.Context, key base64CardKey, block base64Block) {
	c.WriteClipboard(block.decoded)
	t.base64Copied = key
	t.base64CopiedAt = c.Now()
	c.After(base64CopiedFor)
	c.Announce("已复制 Base64 解码结果")
}
