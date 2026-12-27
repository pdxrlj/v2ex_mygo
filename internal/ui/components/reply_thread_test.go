package components

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// TestFlattenRepliesGroupsTwoLevels checks the reference conversation
// layout: every answer anywhere under a root sits at depth 1 with the root's
// floor, and connector state marks roots, branch continuations and group ends.
func TestFlattenRepliesGroupsTwoLevels(t *testing.T) {
	replies := []api.ReplyInfo{
		{ID: 1, Content: "root one", Member: &api.MemberInfo{Username: "pine_lynx"}},
		{ID: 2, Content: "@pine_lynx answer", Member: &api.MemberInfo{Username: "maple_otter"}},
		{ID: 3, Content: "root two", Member: &api.MemberInfo{Username: "harbor_newt"}},
		{ID: 4, Content: "@harbor_newt answer", Member: &api.MemberInfo{Username: "maple_otter"}},
		{ID: 5, Content: "@maple_otter follow up", Member: &api.MemberInfo{Username: "harbor_newt"}},
		{ID: 6, Content: "root three", Member: &api.MemberInfo{Username: "quiet_heron"}},
	}

	nodes := threadReplies(replies)
	rows := flattenReplies(nodes)
	if len(rows) != len(replies) {
		t.Fatalf("rows = %d, want %d", len(rows), len(replies))
	}

	// Display order: 1, 2, 3, 4, 5, 6 with all children at depth 1.
	wantDepth := []int{0, 1, 0, 1, 1, 0}
	wantRootFloor := []int{1, 1, 3, 3, 3, 6}
	for i, d := range rows {
		if d.depth != wantDepth[i] {
			t.Errorf("row %d depth = %d, want %d", i, d.depth, wantDepth[i])
		}
		if d.rootFloor != wantRootFloor[i] {
			t.Errorf("row %d rootFloor = %d, want %d", i, d.rootFloor, wantRootFloor[i])
		}
	}

	// Flags driving the vertical trunk segments and dividers.
	if !rows[0].hasKids || rows[2].hasKids != true || rows[5].hasKids {
		t.Errorf("hasKids flags wrong: %+v", rows)
	}
	if !rows[1].groupEnd || rows[4].groupEnd != true || rows[5].groupEnd {
		t.Errorf("groupEnd flags wrong: %+v", rows)
	}
	if rows[0].rootStart || !rows[2].rootStart || !rows[5].rootStart {
		t.Errorf("rootStart flags wrong: %+v", rows)
	}

	// Row 4 answers #4 (maple_otter), not its conversation root #3: the
	// header shows → #4 for it and none for rows that answer their root.
	if rows[4].rootFloor != 3 || nodes[rows[4].nodeIndex].replyFor != 4 {
		t.Errorf("follow-up should carry replyFor=4 under rootFloor=3: %+v", rows[4])
	}
}

// TestReplyMentionBodyPrefixes checks the blue @user #floor prefix and that
// picture link offsets move with it on a copy.
func TestReplyMentionBodyPrefixes(t *testing.T) {
	node := replyNode{
		reply:    api.ReplyInfo{Content: "@pine_lynx 墙上那一路"},
		content:  "墙上那一路 https://example.com/a.png 灯带",
		replyTo:  "pine_lynx",
		replyFor: 1,
		pictures: []pictureLink{{url: "https://example.com/a.png", start: len("墙上那一路 "), end: len("墙上那一路 https://example.com/a.png")}},
	}
	origStart, origEnd := node.pictures[0].start, node.pictures[0].end

	content, links := replyMentionBody(node)
	if content[:len("[@pine_lynx #1]")] != "[@pine_lynx #1]" {
		t.Errorf("prefix missing: %q", content)
	}
	if len(links) != 1 || content[links[0].start:links[0].end] != "https://example.com/a.png" {
		t.Errorf("shifted picture span wrong: %+v in %q", links, content)
	}
	if node.pictures[0].start != origStart || node.pictures[0].end != origEnd {
		t.Errorf("cached node picture offsets were mutated: %+v", node.pictures)
	}

	// Mention-only body must not repeat the mention twice.
	onlyMention := replyMentionBodyForTest("@gamma", "@gamma", "gamma", 3)
	if onlyMention != "[@gamma #3](https://www.v2ex.com/member/gamma)" {
		t.Errorf("mention-only prefix = %q", onlyMention)
	}

	// Unknown target floor: no #0 in the prefix.
	orphan := replyMentionBodyForTest("你好", "你好", "ghost", 0)
	if orphan != "[@ghost](https://www.v2ex.com/member/ghost) 你好" {
		t.Errorf("orphan mention prefix = %q", orphan)
	}
}

func replyMentionBodyForTest(rawContent, content, replyTo string, replyFor int) string {
	out, _ := replyMentionBody(replyNode{
		reply:    api.ReplyInfo{Content: rawContent},
		content:  content,
		replyTo:  replyTo,
		replyFor: replyFor,
	})
	return out
}

func TestReplyFloorURLPages(t *testing.T) {
	if got := replyFloorURL(nil, 123, 100, 8); got != "https://www.v2ex.com/t/123#reply8" {
		t.Errorf("first page url = %q", got)
	}
	if got := replyFloorURL(nil, 123, 100, 105); got != "https://www.v2ex.com/t/123?p=2#reply105" {
		t.Errorf("second page url = %q", got)
	}
}

// TestRenderThreadedReplyLayoutPreview renders the reference conversation
// through the real virtualized reply list so its layout, connector curves,
// prefixes and meta lines can be compared side by side with the design.
func TestRenderThreadedReplyLayoutPreview(t *testing.T) {
	now := time.Now()
	specs := []struct {
		user    string
		ago     time.Duration
		content string
	}{
		{"pine_lynx", 2 * time.Hour, "灯光分两路这个思路很好，我家只有一盏顶灯，晚上确实刺眼。"},
		{"maple_otter", 2 * time.Hour, "@pine_lynx 墙上那一路用最便宜的灯带就行，关键是别直接照到眼睛。"},
		{"harbor_newt", time.Hour, "夏天会不会很晒？我一直担心书会褪色。"},
		{"maple_otter", time.Hour, "@harbor_newt 装了一层遮光帘，中午拉上。书架放在侧面，基本晒不到。"},
		{"harbor_newt", time.Hour, "@maple_otter 明白了，周末就去量尺寸。"},
		{"quiet_heron", time.Hour, "四平米能放下书架真不容易，求一个书架的尺寸。"},
		{"ember_finch", time.Hour, "桌子深 60 厘米的话，屏幕最好用支架，能多出不少空间。"},
	}

	tw := &TopicWindow{
		topic:     &api.TopicInfo{ID: 1, Title: "出租屋灯光与书架", Replies: len(specs)},
		repliesMD: map[int]*markdown.Options{},
	}
	for i, s := range specs {
		tw.replies = append(tw.replies, api.ReplyInfo{
			ID:      i + 1,
			Content: s.content,
			Created: now.Add(-s.ago).Unix(),
			Member:  &api.MemberInfo{Username: s.user},
		})
	}
	tw.replyRev = 1

	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		out := ui.Render(func(c *ui.Context) {
			if dark {
				c.SetTheme(ui.DarkTheme())
			} else {
				c.SetTheme(ui.LightTheme())
			}
			th := c.Theme()
			ui.Column(c).Fill().Background(th.Surface).Children(func() {
				tw.repliesList(c)
			})
		}, 960, 680, 2)

		path := filepath.Join("..", "..", "..", ".screenshots", "reply-thread-preview-"+name+".png")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		file, err := os.Create(path)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := png.Encode(file, out); err != nil {
			file.Close()
			t.Fatalf("encode: %v", err)
		}
		file.Close()
		t.Logf("wrote %s", path)
	}
}
