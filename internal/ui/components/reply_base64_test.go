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

// TestReplyBase64ButtonShowsDecodedText checks that the control is in the
// reply and that it reveals the decoded text on click and hides it again.
func TestReplyBase64ButtonShowsDecodedText(t *testing.T) {
	blocks := findBase64Blocks("MTI5ODM1ODA0NnR5YWlsLmNvbQ==")
	if len(blocks) != 1 {
		t.Fatalf("found %d blocks, want 1", len(blocks))
	}

	tw := &TopicWindow{}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Children(func() {
			tw.replyBase64(c, 1, blocks)
		})
	}, 480, 300)

	if _, ok := tt.Find("解析 Base64"); !ok {
		t.Fatal("the reply should offer the Base64 control")
	}
	if tt.HasText("1298358046tyail.com") {
		t.Fatal("the decoded text should stay hidden until the control is clicked")
	}

	if err := tt.Click("解析 Base64"); err != nil {
		t.Fatalf("click the Base64 control: %v", err)
	}
	if !tt.HasText("1298358046tyail.com") {
		t.Fatalf("the decoded text did not show: %q", tt.Texts())
	}
	if _, ok := tt.Find("收起 Base64"); !ok {
		t.Error("the control should offer to hide the decoded text")
	}

	if err := tt.Click("收起 Base64"); err != nil {
		t.Fatalf("click the control again: %v", err)
	}
	if tt.HasText("1298358046tyail.com") {
		t.Error("the decoded text should hide again")
	}
}
