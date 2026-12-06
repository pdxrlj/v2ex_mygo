package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestFindBase64Blocks checks that readable Base64 is found while ordinary
// words, URLs and binary payloads are left alone.
func TestFindBase64Blocks(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{
			name:    "a standalone token",
			content: "下一届美国总统是谁\nMTI5ODM1ODA0NnR5YWlsLmNvbQ==",
			want:    []string{"1298358046tyail.com"},
		},
		{
			name:    "unpadded Base64",
			content: "答案：aGVsbG8gd29ybGQ",
			want:    []string{"hello world"},
		},
		{
			name:    "Chinese text",
			content: "5L2g5aW977yM5LiW55WM",
			want:    []string{"你好，世界"},
		},
		{
			name:    "ordinary words",
			content: "this is a normal reply",
		},
		{
			name:    "a URL path",
			content: "https://example.com/MTI5ODM1ODA0NnR5YWlsLmNvbQ==",
		},
		{
			name:    "binary bytes",
			content: "AAECAwQFBgcICQ==",
		},
		{
			name:    "duplicates show once",
			content: "MTI5ODM1ODA0NnR5YWlsLmNvbQ== 和 MTI5ODM1ODA0NnR5YWlsLmNvbQ==",
			want:    []string{"1298358046tyail.com"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := findBase64Blocks(tt.content)
			if len(blocks) != len(tt.want) {
				t.Fatalf("found %d blocks, want %d: %+v", len(blocks), len(tt.want), blocks)
			}
			for i, want := range tt.want {
				if blocks[i].decoded != want {
					t.Errorf("block %d = %q, want %q", i, blocks[i].decoded, want)
				}
			}
		})
	}
}

// TestReplyBase64HoverShowsAndCopies checks that the quiet chip in a reply
// reveals the decoded text while hovered, copies it on a click, and lets the
// card go once the pointer leaves it.
func TestReplyBase64HoverShowsAndCopies(t *testing.T) {
	blocks := findBase64Blocks("MTI5ODM1ODA0NnR5YWlsLmNvbQ==")
	if len(blocks) != 1 {
		t.Fatalf("found %d blocks, want 1", len(blocks))
	}
	const decoded = "1298358046tyail.com"

	tw := &TopicWindow{}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Children(func() {
			tw.replyBase64(c, 1, blocks)
		})
	}, 480, 300)

	chip, ok := tt.Find("Base64")
	if !ok {
		t.Fatal("the reply should offer the Base64 chip")
	}
	if tt.HasText(decoded) {
		t.Fatal("the decoded text should stay hidden until the chip is hovered")
	}

	// The chip hugs its label; the rest of the reply row is not a trigger.
	tt.Move(400, chip.Y+chip.H/2)
	if tt.HasText(decoded) {
		t.Fatal("hovering past the chip opened its card")
	}

	tt.Move(chip.X+chip.W/2, chip.Y+chip.H/2)
	if !tt.HasText(decoded) {
		t.Fatalf("hovering the chip did not show the decoded text: %q", tt.Texts())
	}

	if err := tt.Click("复制"); err != nil {
		t.Fatalf("click the copy action: %v", err)
	}
	if got := tt.Clipboard(); got != decoded {
		t.Errorf("clipboard = %q, want %q", got, decoded)
	}
	if !tt.HasText("已复制") {
		t.Errorf("the card did not confirm the copy: %q", tt.Texts())
	}

	tt.Move(470, 290)
	tt.Advance(2 * base64CloseDelay)
	if tt.HasText(decoded) {
		t.Errorf("the decoded text should hide after the pointer leaves: %q", tt.Texts())
	}
}
