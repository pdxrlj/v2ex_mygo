package components

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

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
var base64Token = regexp.MustCompile(`[A-Za-z0-9+/]{12,}={0,2}`)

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

// replyBase64 adds the decode control to one reply. The decoded text opens
// under the button, so the original Base64 stays where the author wrote it.
func (t *TopicWindow) replyBase64(c *ui.Context, replyID int, blocks []base64Block) {
	th := c.Theme()
	open := t.base64Open[replyID]

	label := "解析 Base64"
	if open {
		label = "收起 Base64"
	}
	if len(blocks) > 1 {
		label += fmt.Sprintf(" (%d)", len(blocks))
	}

	button := ui.ButtonBase(c).Label(label).
		Padding(3, 8).
		Radius(6).
		Background(th.Background).
		Border(1, th.Border.Alpha(0.4)).
		Cursor(ui.CursorPointer)
	if button.Hovered() {
		button.Background(th.Surface)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(th.TextMuted)
	}).OnClick(func() {
		if t.base64Open == nil {
			t.base64Open = map[int]bool{}
		}
		t.base64Open[replyID] = !t.base64Open[replyID]
		t.invalidate()
	})

	if !open {
		return
	}

	ui.Column(c).FillWidth().Gap(4).Children(func() {
		for i, block := range blocks {
			if len(blocks) > 1 {
				ui.Text(c, fmt.Sprintf("解析结果 %d", i+1)).
					FontSize(10).TextColor(th.TextMuted)
			}
			ui.Box(c).FillWidth().Padding(8).Radius(6).
				Background(th.Background).
				Border(1, th.Border.Alpha(0.3)).
				Children(func() {
					ui.Text(c, block.decoded).FontSize(12).
						TextColor(th.Text).MaxLines(8)
				})
		}
	})
}
