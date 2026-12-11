package components

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// TestThreadRepliesBuildsConversations checks that a reply joins the comment
// it answers and that the untouched replies stay at the top level.
func TestThreadRepliesBuildsConversations(t *testing.T) {
	replies := []api.ReplyInfo{
		{ID: 1, Content: "first", Member: &api.MemberInfo{Username: "alpha"}},
		{ID: 2, Content: "@alpha thanks", Member: &api.MemberInfo{Username: "beta"}},
		{ID: 3, Content: "on its own", Member: &api.MemberInfo{Username: "gamma"}},
		{ID: 4, Content: "@beta hi", Member: &api.MemberInfo{Username: "alpha"}},
		// A self-mention is no reply target: it must keep the text as written.
		{ID: 5, Content: "@alpha adding a note", Member: &api.MemberInfo{Username: "alpha"}},
		// A reply that is only a mention keeps its words rather than an
		// empty body.
		{ID: 6, Content: "@gamma", Member: &api.MemberInfo{Username: "beta"}},
	}

	nodes := threadReplies(replies)
	if len(nodes) != len(replies) {
		t.Fatalf("got %d nodes, want %d", len(nodes), len(replies))
	}

	if nodes[0].parent != -1 {
		t.Errorf("first reply should start a conversation, parent = %d", nodes[0].parent)
	}
	if nodes[1].parent != 0 || nodes[1].replyFor != 1 {
		t.Errorf("reply 2 should answer reply 1: parent = %d, replyFor = %d",
			nodes[1].parent, nodes[1].replyFor)
	}
	if nodes[1].content != "thanks" {
		t.Errorf("mention should be split off, content = %q", nodes[1].content)
	}
	if nodes[2].parent != -1 {
		t.Errorf("reply 3 has no answer target, parent = %d", nodes[2].parent)
	}
	if nodes[3].parent != 1 || nodes[3].replyFor != 2 {
		t.Errorf("reply 4 should answer reply 2: parent = %d, replyFor = %d",
			nodes[3].parent, nodes[3].replyFor)
	}

	if len(nodes[0].children) != 1 || nodes[0].children[0] != 1 {
		t.Errorf("reply 1 children = %v, want [1]", nodes[0].children)
	}
	if len(nodes[1].children) != 1 || nodes[1].children[0] != 3 {
		t.Errorf("reply 2 children = %v, want [3]", nodes[1].children)
	}

	var roots []int
	for i := range nodes {
		if nodes[i].parent < 0 {
			roots = append(roots, i)
		}
	}
	if len(roots) != 3 || roots[0] != 0 || roots[1] != 2 || roots[2] != 4 {
		t.Errorf("roots = %v, want [0 2 4]", roots)
	}

	if nodes[4].replyTo != "" || nodes[4].content != "@alpha adding a note" {
		t.Errorf("self-mention should keep text and no target: replyTo = %q, content = %q",
			nodes[4].replyTo, nodes[4].content)
	}
	if nodes[5].replyTo != "gamma" || nodes[5].content != "@gamma" || nodes[5].parent != 2 {
		t.Errorf("mention-only reply should keep its words and thread: replyTo = %q, content = %q, parent = %d",
			nodes[5].replyTo, nodes[5].content, nodes[5].parent)
	}
}

// TestThreadRepliesScansPictures checks that a reply's picture links are
// found once, when the conversation is built, rather than on every frame.
func TestThreadRepliesScansPictures(t *testing.T) {
	content := "look https://example.com/a.png and https://example.com/not-a-picture"
	nodes := threadReplies([]api.ReplyInfo{{
		ID:      1,
		Content: content,
		Member:  &api.MemberInfo{Username: "alpha"},
	}})

	if len(nodes[0].pictures) != 1 {
		t.Fatalf("pictures = %+v, want one picture link", nodes[0].pictures)
	}
	link := nodes[0].pictures[0]
	if link.url != "https://example.com/a.png" {
		t.Errorf("picture URL = %q", link.url)
	}
	if got := content[link.start:link.end]; got != link.url {
		t.Errorf("picture span = %q, want %q", got, link.url)
	}
}

// TestReplyEmojiInsertsAtCaret clicks an emoji with the caret in the middle
// of the draft and checks that it lands there and that the text area keeps
// the focus for typing on.
func TestReplyEmojiInsertsAtCaret(t *testing.T) {
	tw := &TopicWindow{}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
			area := ui.TextArea(c, &tw.replyDraft).
				Height(64).
				Label("回复内容")
			tw.insertPendingEmoji(area)
			if tw.focusReplyDraft {
				area.Focus(ui.FocusOptions{PreventScroll: true})
				tw.focusReplyDraft = false
			}
			tw.replyEmojiPanel(c)
		})
	}, 480, 720)

	if err := tt.Click("回复内容"); err != nil {
		t.Fatalf("click reply box: %v", err)
	}
	tt.Type("ab")
	tt.Key(0, ui.KeyLeft)
	if err := tt.Click("插入表情 😀"); err != nil {
		t.Fatalf("click emoji: %v", err)
	}

	if tw.replyDraft != "a😀b" {
		t.Errorf("draft = %q, want %q", tw.replyDraft, "a😀b")
	}
	if tw.pendingEmoji != "" {
		t.Errorf("pendingEmoji = %q, want it consumed", tw.pendingEmoji)
	}
	if !tt.Focused("回复内容") {
		t.Error("the text area should keep the focus after inserting an emoji")
	}
	if _, ok := tt.Find("图片表情"); !ok {
		t.Error("the panel should offer the picture emoji tab")
	}
}

// TestReplyEmojisAreDistinct checks that the picker does not show the same
// emoji twice.
func TestReplyEmojisAreDistinct(t *testing.T) {
	seen := make(map[string]bool, len(replyEmojis))
	for _, emoji := range replyEmojis {
		if emoji == "" {
			t.Error("replyEmojis holds an empty entry")
		}
		if seen[emoji] {
			t.Errorf("replyEmojis repeats %q", emoji)
		}
		seen[emoji] = true
	}
}

// TestReplyPictureEmojisAreImgurLinks checks that every picture emoji is a
// bare Imgur address, one of the hosts V2EX embeds without Markdown, and
// that the text it inserts sets the address apart from the words around it.
func TestReplyPictureEmojisAreImgurLinks(t *testing.T) {
	if len(replyPictureEmojis) == 0 {
		t.Fatal("replyPictureEmojis is empty")
	}
	seen := make(map[string]bool, len(replyPictureEmojis))
	for _, emoji := range replyPictureEmojis {
		if emoji.name == "" {
			t.Error("a picture emoji has no name")
		}
		if seen[emoji.name] {
			t.Errorf("replyPictureEmojis repeats %q", emoji.name)
		}
		seen[emoji.name] = true

		u, err := url.Parse(emoji.url)
		if err != nil {
			t.Errorf("%s: parse %q: %v", emoji.name, emoji.url, err)
			continue
		}
		if u.Scheme != "https" || u.Host != "i.imgur.com" ||
			!strings.HasSuffix(u.Path, ".png") {
			t.Errorf("%s: %q is not an https imgur PNG", emoji.name, emoji.url)
		}
		if preview, err := url.Parse(emoji.preview); err != nil ||
			preview.Host != "i.imgur.com" || !strings.HasSuffix(preview.Path, ".png") {
			t.Errorf("%s: preview %q is not an imgur PNG", emoji.name, emoji.preview)
		}
		if text := replyPictureEmojiText(emoji.url); text != " "+emoji.url+" " {
			t.Errorf("%s: inserted text = %q, want the address in spaces",
				emoji.name, text)
		}
	}
}

// TestFailReloadKeepsNewerRefresh checks that a slow reload which fails
// after a newer one started cannot clear the newer one's loading state and
// show its own error over it.
func TestFailReloadKeepsNewerRefresh(t *testing.T) {
	tw := &TopicWindow{generation: 4}
	tw.mu.Lock()
	tw.loading = true
	tw.mu.Unlock()

	tw.failReload(3, errors.New("stale failure"))

	tw.mu.Lock()
	loading, errText := tw.loading, tw.replyErr
	tw.mu.Unlock()
	if !loading || errText != "" {
		t.Errorf("loading = %v, replyErr = %q; want the newer refresh untouched",
			loading, errText)
	}
}

// TestReplyMarkdownToolbarWrapsTyping checks that a Markdown button leaves
// the caret inside its markers, so the word typed next is already bold, and
// that the text area keeps the focus for it.
func TestReplyMarkdownToolbarWrapsTyping(t *testing.T) {
	owner := &View{webCookie: "cookie"}
	tw := &TopicWindow{owner: owner, topic: &api.TopicInfo{ID: 1, Title: "话题"}}
	tt := ui.NewTester(func(c *ui.Context) {
		tw.replyComposer(c)
	}, 560, 320)

	if err := tt.Click("回复内容"); err != nil {
		t.Fatalf("click reply box: %v", err)
	}
	tt.Type("ab")
	if err := tt.Click("加粗 **文字**"); err != nil {
		t.Fatalf("click bold: %v", err)
	}
	if tw.replyDraft != "ab****" {
		t.Fatalf("draft after bold = %q, want %q", tw.replyDraft, "ab****")
	}
	tt.Type("cd")
	if tw.replyDraft != "ab**cd**" {
		t.Errorf("draft = %q, want %q", tw.replyDraft, "ab**cd**")
	}
	if tw.pendingInsert != (replyInsert{}) {
		t.Errorf("pendingInsert = %+v, want it consumed", tw.pendingInsert)
	}
	if !tt.Focused("回复内容") {
		t.Error("the text area should keep the focus after the insert")
	}
}

// TestReplyPreviewSwitchesTheBody checks that the preview replaces the
// editor rather than sitting beside it, and that the draft survives the
// switch both ways.
func TestReplyPreviewSwitchesTheBody(t *testing.T) {
	owner := &View{webCookie: "cookie"}
	tw := &TopicWindow{
		owner:      owner,
		topic:      &api.TopicInfo{ID: 1, Title: "话题"},
		replyDraft: "# 标题\n\n**粗体**",
	}
	tt := ui.NewTester(func(c *ui.Context) {
		tw.replyComposer(c)
	}, 560, 320)

	if _, ok := tt.Find("回复内容"); !ok {
		t.Fatal("the editor should be there while writing")
	}
	if err := tt.Click("预览"); err != nil {
		t.Fatalf("click preview: %v", err)
	}
	if _, ok := tt.Find("回复内容"); ok {
		t.Error("the editor should give way to the preview")
	}
	if tw.replyDraft != "# 标题\n\n**粗体**" {
		t.Errorf("draft = %q, want it kept", tw.replyDraft)
	}
	if err := tt.Click("编写"); err != nil {
		t.Fatalf("click write: %v", err)
	}
	if _, ok := tt.Find("回复内容"); !ok {
		t.Error("the editor should come back from the preview")
	}
}

// TestReplyButtonAimsComposer checks the 回复 on a reply: one click names
// that author in a chip over the box, leaves the draft to the words of the
// answer, and the mention goes back on only when it is posted.
func TestReplyButtonAimsComposer(t *testing.T) {
	owner := &View{webCookie: "cookie"}
	tw := &TopicWindow{
		owner:     owner,
		topic:     &api.TopicInfo{ID: 1, Title: "话题"},
		repliesMD: map[int]*markdown.Options{},
	}
	node := replyNode{
		reply: api.ReplyInfo{
			ID:      7,
			Content: "原回复的正文",
			Created: 1700000000,
			Member:  &api.MemberInfo{Username: "EgbertW"},
		},
		floor:  7,
		parent: -1,
	}

	tt := ui.NewTester(func(c *ui.Context) {
		tw.replyRow(c, node, true)
		tw.replyComposer(c)
	}, 560, 420)

	if err := tt.Click("回复 EgbertW"); err != nil {
		t.Fatalf("click reply: %v", err)
	}
	if tw.replyTo != "EgbertW" {
		t.Errorf("replyTo = %q, want EgbertW", tw.replyTo)
	}
	if tw.replyDraft != "" {
		t.Errorf("draft = %q, want the words alone, the mention in the chip", tw.replyDraft)
	}
	if !tt.Focused("回复内容") {
		t.Error("the composer should take the focus")
	}
	tt.Type("收到")
	if got := replyPost(tw.replyTo, tw.replyDraft); got != "@EgbertW 收到" {
		t.Errorf("posted = %q, want the mention on when posted", got)
	}
}

// TestReplyButtonKeepsWhatIsWritten checks the edges of the same click at
// posting time: a draft already opening with the mention is not mentioned
// twice, one holding other words gets the mention in front of them, and one
// answering somebody else has its target swapped rather than doubled.
func TestReplyButtonKeepsWhatIsWritten(t *testing.T) {
	owner := &View{webCookie: "cookie"}

	newWindow := func(draft string) *TopicWindow {
		tw := &TopicWindow{
			owner:      owner,
			topic:      &api.TopicInfo{ID: 1, Title: "话题"},
			repliesMD:  map[int]*markdown.Options{},
			replyDraft: draft,
		}
		node := replyNode{
			reply: api.ReplyInfo{
				ID:      7,
				Content: "原回复",
				Member:  &api.MemberInfo{Username: "EgbertW"},
			},
			floor:  7,
			parent: -1,
		}
		tt := ui.NewTester(func(c *ui.Context) {
			tw.replyRow(c, node, true)
			tw.replyComposer(c)
		}, 560, 420)
		if err := tt.Click("回复 EgbertW"); err != nil {
			t.Fatalf("click reply: %v", err)
		}
		return tw
	}

	same := newWindow("@EgbertW 之前的回复")
	if got := replyPost(same.replyTo, same.replyDraft); got != "@EgbertW 之前的回复" {
		t.Errorf("posted = %q, want the mention it already had", got)
	}
	plain := newWindow("先写了一半")
	if got := replyPost(plain.replyTo, plain.replyDraft); got != "@EgbertW 先写了一半" {
		t.Errorf("posted = %q, want the mention leading what was written", got)
	}
	other := newWindow("@daishankeke 先写了一半")
	if got := replyPost(other.replyTo, other.replyDraft); got != "@EgbertW 先写了一半" {
		t.Errorf("posted = %q, want the old target swapped", got)
	}
}

// TestPostedMentionLandsInThread closes the loop the reply button opens: a
// reply posted with the mention leading is read back as an answer to that
// floor, so the thread the window redraws shows the branch it just made.
func TestPostedMentionLandsInThread(t *testing.T) {
	replies := []api.ReplyInfo{
		{ID: 1, Content: "我先说一句", Member: &api.MemberInfo{Username: "EgbertW"}},
		{ID: 2, Content: "@EgbertW 这是我的回答", Member: &api.MemberInfo{Username: "vsitebon"}},
		{ID: 3, Content: "@daishankeke 另一支", Member: &api.MemberInfo{Username: "other"}},
	}

	nodes := threadReplies(replies)
	if got := nodes[1].replyTo; got != "EgbertW" {
		t.Errorf("replyTo = %q, want EgbertW", got)
	}
	if got := nodes[1].parent; got != 0 {
		t.Errorf("parent = %d, want the floor it answers", got)
	}
	if got := nodes[1].content; got != "这是我的回答" {
		t.Errorf("content = %q, want the mention taken off", got)
	}
	if got := nodes[1].replyFor; got != 1 {
		t.Errorf("replyFor = %d, want floor 1", got)
	}
	if got := nodes[2].parent; got != -1 {
		t.Errorf("parent = %d, want a mention nobody said hanging at the root", got)
	}
}

// TestTopicMarkdownResolvesMentions checks that @name in a reply becomes one
// link to that member, so the mention reads as a unit and opens their page,
// and that a team mention, which V2EX has no page for, stays text.
func TestTopicMarkdownResolvesMentions(t *testing.T) {
	tw := &TopicWindow{}
	o := tw.topicMarkdown(&markdown.Options{})

	dest, ok := o.Resolve(parser.Inline{Kind: parser.Mention, Text: "@lvye"})
	if !ok || dest != "https://www.v2ex.com/member/lvye" {
		t.Errorf("resolved %q, %v; want the member page", dest, ok)
	}

	if _, ok := o.Resolve(parser.Inline{Kind: parser.Mention, Text: "@github/docs"}); ok {
		t.Error("a team mention should stay text")
	}
	if _, ok := o.Resolve(parser.Inline{Kind: parser.Text, Text: "lvye"}); ok {
		t.Error("plain text is not a mention")
	}
}

// TestReplyComposerFixesFullWidthAt checks the IME case: a full-width ＠
// typed in Chinese mode turns into the ASCII @ the site reads, so the name
// follows it without a gap instead of mentioning nobody.
func TestReplyComposerFixesFullWidthAt(t *testing.T) {
	owner := &View{webCookie: "cookie"}
	tw := &TopicWindow{
		owner:     owner,
		topic:     &api.TopicInfo{ID: 1, Title: "话题"},
		repliesMD: map[int]*markdown.Options{},
	}

	tt := ui.NewTester(func(c *ui.Context) {
		tw.replyComposer(c)
	}, 560, 320)

	if err := tt.Click("回复内容"); err != nil {
		t.Fatalf("click reply box: %v", err)
	}
	// Typed the way a Chinese IME leaves it; one build folds it to ASCII.
	tt.Type("＠lvye")
	if got := tw.replyDraft; got != "@lvye" {
		t.Fatalf("draft = %q, want the ASCII mention", got)
	}
	tt.Type(" x")
	if got := tw.replyDraft; got != "@lvye x" {
		t.Errorf("draft = %q, want the typing to follow the mention", got)
	}
}
