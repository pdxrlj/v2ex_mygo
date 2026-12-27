package components

import (
	"errors"
	"fmt"
	"log"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"mygo_demo/assets/img"
	"mygo_demo/internal/api"
	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// topicWindow is the single topic window the app keeps open. Opening a
// topic while one is shown closes it first, so the detail never stacks
// windows. The reference also keeps the open window alive. The background
// subscription check invalidates it, so topicWindowMu guards the pointer.
var (
	topicWindowMu sync.Mutex
	topicWindow   *mygo.Window
)

// memberURL is where a mention opens: the member's page on the site.
const memberURL = "https://www.v2ex.com/member/"

// topicMarkdown fills the options a body, a reply or the preview renders
// with: pictures through the app's proxy and the window's lightbox, and
// mentions as member links. A mention then reads as one unit, the way the
// site draws it, and opens that member's page instead of sitting in the
// text as an @ and a word that can break across lines.
func (t *TopicWindow) topicMarkdown(o *markdown.Options) *markdown.Options {
	o.LoadImage = markdownImages(t.proxy)
	o.Block = t.markdownPictureBlock
	o.Resolve = func(in parser.Inline) (string, bool) {
		if in.Kind != parser.Mention {
			return "", false
		}
		name := in.Login()
		// A team mention such as @org/team names nobody V2EX knows.
		if name == "" || strings.Contains(name, "/") {
			return "", false
		}
		return memberURL + name, true
	}
	return o
}

// openTopicWindow opens a window showing one topic: its body on top, fixed,
// and every reply below it, scrolling in the space left.
func OpenTopicWindow(v *View, topic api.TopicInfo) {
	topicWindowMu.Lock()
	old := topicWindow
	topicWindow = nil
	topicWindowMu.Unlock()
	if old != nil {
		old.Close()
	}

	tw := &TopicWindow{
		client:       v._client,
		proxy:        v.ProxyURL,
		owner:        v,
		topicID:      topic.ID,
		repliesMD:    map[int]*markdown.Options{},
		splitPercent: loadTopicSplit(v.SettingsRepo),
	}
	// The body's pictures load through the app's proxy too, and open in
	// the window's lightbox; its mentions are the member links below.
	tw.topicMarkdown(&tw.body)

	tw.win = mygo.NewWindow(mygo.WindowOptions{
		Title:  topic.Title,
		Width:  980,
		Height: 760,

		MinWidth:          820,
		MinHeight:         520,
		BackgroundColor:   "light-dark(#f5f6f8, #16181c)",
		Content:           ui.View(tw.Draw),
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
	})
	topicWindowMu.Lock()
	topicWindow = tw.win
	topicWindowMu.Unlock()
	// Closing the window by hand drops the reference, so the next topic
	// opens a fresh one. The check keeps a replaced window's close event
	// from clearing its successor.
	tw.win.OnClosed(func() {
		tw.stopInvalidate()
		tw.cancelAISummary()
		topicWindowMu.Lock()
		if topicWindow == tw.win {
			topicWindow = nil
		}
		topicWindowMu.Unlock()
		if tw.splitDirty {
			tw.saveSplit()
		}
	})
	if err := tw.win.SetIcon(img.LogoPNG); err != nil {
		log.Printf("topic window icon: %v", err)
	}
}

// TopicWindow is the state of one topic window: the topic, the replies
// loaded so far and where the reads stand.
type TopicWindow struct {
	client  *api.Client
	proxy   string
	topicID int
	// owner is the view whose subscription controls the window shows.
	owner *View

	win *mygo.Window

	topic  *api.TopicInfo
	err    error
	loaded bool
	// visitedID is the topic already written to browsing history, so a
	// cached snapshot followed by a fresh fetch does not visit twice.
	visitedID int

	// mu guards replies, replyIDs, the paging state and the flags a
	// background reader fills while the window draws.
	mu       sync.Mutex
	replies  []api.ReplyInfo
	replyIDs map[int]struct{} // ids already in replies, to drop page overlaps
	page     int              // last reply page loaded, 0 until the first
	pages    int              // pages the first reply response reported
	perPage  int              // replies per page reported by pagination
	loading  bool
	replyErr string
	// replyRev changes whenever replies change; the UI thread rebuilds the
	// conversation thread when it differs from threadRev.
	replyRev int
	// generation invalidates a background first-page load when a post has
	// reloaded the replies meanwhile.
	generation int

	// thread is the reply list folded into conversations, rebuilt only when
	// replies change rather than on every frame.
	thread    []replyNode
	threadRev int
	// replyRows is the flattened conversation list drawn by the virtual
	// reply list, rebuilt together with thread; replyListState keeps the
	// list's scroll and row state between frames.
	replyRows      []replyDisplay
	replyListState ui.ListState

	// body holds the topic's Markdown; repliesMD holds one Options per
	// reply id, so each keeps its parse between frames. bodyPictures is the
	// body's scanned picture links, kept from the previous frames.
	body         markdown.Options
	bodyPictures []pictureLink
	repliesMD    map[int]*markdown.Options
	// base64Card is the reply and block whose decoded text shows over its
	// chip while base64CardOpen; base64PanelHovered and base64LeaveAt track
	// the pointer's stay on the card. base64Copied marks the block copied
	// last, so its card can confirm for a moment. The UI thread owns them.
	base64Card         base64CardKey
	base64CardOpen     bool
	base64PanelHovered bool
	base64LeaveAt      time.Time
	base64Copied       base64CardKey
	base64CopiedAt     time.Time

	// lightbox is the picture shown over the window, or nil when none is.
	lightbox *lightbox

	// profileOpen shows the member profile card over the window, and
	// profileMember is whose card it is. The UI thread owns both.
	profileOpen   bool
	profileMember *api.MemberInfo

	// aiOpen shows the AI summary dialog over the window. The UI thread owns
	// aiOpen, aiLoading, aiText, aiErr, aiModel, aiReplyCount, aiSummary,
	// aiFallback, aiCommenters, aiCommentsCollapsed and the dialog's dragged
	// position (aiPosSet, aiPosX, aiPosY); aiModel is only sent to the model
	// and never shown in the UI. aiMu guards the request's cancel and epoch
	// and the outcome the background request leaves for the UI thread.
	// aiEpoch drops an outcome after the dialog closes, a request is replaced
	// or the window closes.
	aiOpen              bool
	aiLoading           bool
	aiText              string
	aiErr               string
	aiModel             string
	aiReplyCount        int
	aiSummary           *aiSummaryResult
	aiFallback          string
	aiCommenters        map[string]string
	aiCommentsCollapsed bool
	aiPosSet            bool
	aiPosX, aiPosY      float32
	aiMu                sync.Mutex
	aiEpoch             int
	aiCancel            func()
	aiPending           *aiSummaryOutcome

	bodyScroll  ui.ScrollState
	replyScroll ui.ScrollState

	// replyDraft is the text the composer edits, on the UI thread.
	replyDraft string
	// replyEmojiOpen shows the composer's emoji panel, whose replyEmojiTab
	// picks Unicode emoji or the picture emojis. pendingEmoji is the text a
	// click queued for the next build to insert at the caret, where the
	// text area's Element is valid again.
	replyEmojiOpen bool
	replyEmojiTab  int
	pendingEmoji   string
	// replyPreviewTab picks what the composer shows: 0 the draft as
	// Markdown, 1 the draft as the thread will render it. pendingInsert is
	// the Markdown a toolbar button queued for the next build to put at the
	// caret, as pendingEmoji is an emoji.
	replyPreviewTab int
	pendingInsert   replyInsert
	// replyTo names the reply the composer answers, so its head can say so
	// and the reader knows who the next @ is aimed at. Empty when the box
	// answers the topic itself.
	replyTo string
	// focusReplyDraft gives the text area the focus on the next build, after
	// an emoji click or after the panel closes.
	focusReplyDraft bool
	// replySending, replyNotice, replyNoticeOK and replySent are the
	// composer's state, which mu guards while the post runs; pendingTopic is
	// a topic loaded in the background waiting for the UI thread to take it,
	// with pendingTopicErr carrying a failed load.
	replySending    bool
	replyNotice     string
	replyNoticeOK   bool
	replySent       bool
	pendingTopic    *api.TopicInfo
	pendingTopicErr error

	// invalidateMu and invalidateTimer coalesce redraws requested by picture
	// downloads, so a screenful of avatars does not redraw once per avatar.
	invalidateMu    sync.Mutex
	invalidateTimer *time.Timer
	closed          bool

	// splitPercent is the topic pane's share of the width, which the divider
	// moves; splitSaved throttles saving it while the user drags.
	splitPercent float32
	splitSaved   time.Time
	splitDirty   bool
	// splitDragging tracks a drag that began on the divider's handle, so the
	// position is saved once the pointer is released.
	splitDragging bool
}

func (t *TopicWindow) invalidate() {
	t.invalidateMu.Lock()
	closed := t.closed
	t.invalidateMu.Unlock()
	if !closed && t.win != nil {
		t.win.Invalidate()
	}
}

// invalidateSoon asks for a redraw at most every 75ms. Picture downloads
// finish one by one, and a full redraw of a long reply list per avatar would
// make the window compete with its own loading.
func (t *TopicWindow) invalidateSoon() {
	t.invalidateMu.Lock()
	if t.closed || t.invalidateTimer != nil {
		t.invalidateMu.Unlock()
		return
	}
	t.invalidateTimer = time.AfterFunc(75*time.Millisecond, func() {
		t.invalidateMu.Lock()
		t.invalidateTimer = nil
		closed := t.closed
		t.invalidateMu.Unlock()
		if !closed {
			t.invalidate()
		}
	})
	t.invalidateMu.Unlock()
}

// stopInvalidate cancels a pending coalesced redraw when the window closes.
func (t *TopicWindow) stopInvalidate() {
	t.invalidateMu.Lock()
	t.closed = true
	if t.invalidateTimer != nil {
		t.invalidateTimer.Stop()
		t.invalidateTimer = nil
	}
	t.invalidateMu.Unlock()
}

// invalidateTopicWindow redraws the open topic window, if any, so its
// subscription panel shows the state the poll just changed.
func invalidateTopicWindow() {
	topicWindowMu.Lock()
	win := topicWindow
	topicWindowMu.Unlock()
	if win != nil {
		win.Invalidate()
	}
}

func (t *TopicWindow) Draw(c *ui.Context) {
	useAppTheme(c)
	t.load()
	if pending, pendingErr := t.takePendingTopic(); pending != nil || pendingErr != nil {
		if pending != nil {
			t.setTopic(pending)
		}
		if pendingErr != nil {
			t.err = pendingErr
		}
	}
	t.mu.Lock()
	sent := t.replySent
	t.replySent = false
	t.mu.Unlock()
	if sent {
		t.replyDraft = ""
		t.pendingEmoji = ""
		t.pendingInsert = replyInsert{}
		t.replyEmojiOpen = false
		t.replyEmojiTab = 0
		t.replyPreviewTab = 0
		t.replyTo = ""
	}
	t.applyAISummaryOutcome()

	th := c.Theme()
	ui.Column(c).Fill().Background(th.Surface).Children(func() {
		t.nav(c)
		// The same hairline the main window puts under its header.
		ui.Box(c).FillWidth().Height(1).Background(th.Border.Alpha(0.2))

		switch {
		case t.err != nil:
			ui.Column(c).Padding(24).Gap(12).Children(func() {
				ui.Text(c, "加载主题失败："+t.err.Error()).
					FontSize(13).TextColor(th.TextMuted)
				ui.PrimaryButton(c, "重试").OnClick(t.retryLoad)
			})
		case t.topic == nil:
			ui.Text(c, "正在加载主题…").
				FontSize(13).TextColor(th.TextMuted).Padding(24)
		default:
			// Two panes the divider resizes: the topic on the left and its
			// replies on the right. Each has a scroll of its own, so reading
			// replies never moves the topic away.
			// Grow, not Fill: the nav above already took its share, so the
			// panes take what is left rather than the whole window's height.
			ui.Column(c).FillWidth().Grow(1).Padding(24).Children(func() {
				ui.Box(c).Fill().Children(func() {
					split := ui.SplitPercent(c, &t.splitPercent,
						func() {
							ui.Column(c).FillHeight().Padding(0, 12, 0, 0).Gap(12).
								Children(func() {
									// The title and author stay in view while the
									// body scrolls under the hairline.
									t.header(c)
									ui.Box(c).FillWidth().Height(1).
										Background(th.Border.Alpha(0.25))

									ui.Scroll(c).FillWidth().Grow(1).
										ScrollbarInsets(6, 0, 6, 0).
										TrackScroll(&t.bodyScroll).
										Children(func() {
											ui.Column(c).FillWidth().
												Children(func() {
													t.replyContent(c, t.topic.Content, t.bodyPictures, &t.body)
												})
										})

									t.replyComposer(c)
								})
						},
						func() {
							ui.Column(c).FillHeight().Padding(0, 0, 0, 12).
								Children(func() {
									// The section's title stays put while the
									// replies scroll under it.
									t.repliesHeader(c)

									// The reply list scrolls itself: it is
									// virtualized, so it owns the scroll state
									// its rows and the load-more check read. An
									// outer scroll would bind the same handle
									// twice and panic.
									t.repliesList(c)
								})
						},
					).Fill()

					if split.Changed() {
						t.splitDirty = true
						if time.Since(t.splitSaved) >= 300*time.Millisecond {
							t.saveSplit()
						}
					}

					t.splitHandle(c)
				})
			})
		}
	})

	if t.topic != nil {
		t.maybeLoadMoreReplies()
	}

	// The profile card sits below the picture preview so an avatar opened
	// from the card zooms above it and closing the preview returns there.
	t.profileCardModal(c)
	t.pictureOverlay(c)
	t.aiSummaryModal(c)
}

// topicNavHeight is the window's own title bar, which replaces the system's.
const topicNavHeight = 52

// nav draws the window's title bar, laid out as the main window's header:
// the logo, where the topic sits, the theme toggle and the window controls.
// The bar itself drags the window, as the system's title bar would.
func (t *TopicWindow) nav(c *ui.Context) {
	th := c.Theme()

	ui.Row(c).FillWidth().Height(topicNavHeight).Padding(0, 16).Gap(10).
		AlignItems(ui.Center).
		Background(th.Surface).
		DragWindow().
		Children(func() {
			ui.Image(c, img.Logo).Size(24, 24).Fit(ui.Contain)
			ui.Text(c, "V2EX").FontSize(14).FontWeight(700).TextColor(th.Text)

			ui.Row(c).Gap(6).AlignItems(ui.Center).MarginStart(12).
				Children(func() {
					ui.Text(c, "全部节点").FontSize(12).TextColor(th.TextMuted)
					ui.Text(c, "›").FontSize(12).TextColor(th.TextMuted)
					if t.topic != nil && t.topic.Node != nil &&
						t.topic.Node.Title != "" {
						ui.Text(c, t.topic.Node.Title).FontSize(12).
							TextColor(th.TextMuted)
						ui.Text(c, "›").FontSize(12).TextColor(th.TextMuted)
					}
					ui.Text(c, "主题详情").FontSize(12).FontWeight(600).
						TextColor(th.Text)
					if t.topic != nil {
						ui.Text(c, "#"+strconv.Itoa(t.topic.ID)).
							FontSize(12).TextColor(th.TextMuted)
					}
				})

			ui.Spacer(c)

			// The detail lives in a window of its own, so the way back to the
			// main one raises it and leaves this window. The arrow matches the
			// header's other icon buttons.
			headerButton(c, icons.ArrowLeft, "返回主界面", func() {
				if t.owner != nil && t.owner.Win != nil {
					if t.owner.Win.IsMinimized() {
						t.owner.Win.Restore()
					}
					t.owner.Win.Show()
					t.owner.Win.Focus()
				}
				if t.win != nil {
					t.win.Close()
				}
			})

			headerButton(c, icons.Theme(mygo.Theme.IsDark()), "切换外观", func() {
				if mygo.Theme.IsDark() {
					mygo.Theme.SetSource(mygo.ThemeLight)
				} else {
					mygo.Theme.SetSource(mygo.ThemeDark)
				}
			})

			windowControls(c, t.win)
		})
}

// The divider defaults near the middle and stays wide enough on both sides
// to keep the panes readable.
const (
	defaultTopicSplit = 55
	minTopicSplit     = 20
	maxTopicSplit     = 80
)

// loadTopicSplit reads the saved divider position, as the topic pane's
// percentage of the width.
func loadTopicSplit(settings *repo.Settings) float32 {
	percent := float32(defaultTopicSplit)
	if raw, ok, err := settings.Get(repo.TopicSplitKey); err == nil && ok {
		if value, err := strconv.ParseFloat(raw, 32); err == nil {
			percent = float32(value)
		}
	}
	return min(max(percent, minTopicSplit), maxTopicSplit)
}

// saveSplit stores the divider position, throttled while a drag runs and
// again as the window closes.
func (t *TopicWindow) saveSplit() {
	if t.owner == nil {
		return
	}
	t.splitDirty = false
	t.splitSaved = time.Now()
	_ = t.owner.SettingsRepo.Set(repo.TopicSplitKey,
		strconv.FormatFloat(float64(t.splitPercent), 'f', 1, 32))
}

// splitHandle draws the faint split-view grip on the divider, which brightens
// under the pointer. The grip itself takes the drag, so the small area around
// it resizes the panes like the line does.
func (t *TopicWindow) splitHandle(c *ui.Context) {
	width, height := c.Size()
	// The grip sits over the split's box, which the window's nav, its
	// hairline and the content padding leave inset from the window's size.
	areaW := float32(width) - 48
	areaH := float32(height) - topicNavHeight - 49
	if areaW < 1 || areaH < 1 {
		return
	}

	x := (areaW - 1) * t.splitPercent / 100
	y := areaH / 2
	th := c.Theme()

	// The grip paints over the divider's line, so the line does not run
	// through its dots; the fill matches the pane behind it. Its size
	// matches the main window's list grip so both dividers feel alike.
	handle := ui.Box(c).Absolute().
		Left(x-splitGripWidth/2).Top(y-splitGripHeight/2).
		Size(splitGripWidth, splitGripHeight).
		Radius(splitGripWidth / 2).
		Center().
		Background(th.Surface).
		Cursor(ui.CursorResizeColumn).
		Tooltip("拖动调整左右宽度")
	dx, _, held := handle.Dragged()
	hovered := handle.Hovered()

	if held {
		t.splitDragging = true
		// Dragged reports the pointer's move since the last frame, so the
		// percentage moves by that delta each frame, as the split's own
		// handle does.
		if dx != 0 && areaW > 1 {
			percent := t.splitPercent + dx*100/(areaW-1)
			percent = min(max(percent, minTopicSplit), maxTopicSplit)
			if percent != t.splitPercent {
				t.splitPercent = percent
				t.splitDirty = true
				if time.Since(t.splitSaved) >= 300*time.Millisecond {
					t.saveSplit()
				}
			}
		}
	} else if t.splitDragging {
		t.splitDragging = false
		if t.splitDirty {
			t.saveSplit()
		}
	}

	if hovered || held {
		handle.Background(th.SurfaceHover)
	}
	color := th.TextMuted.Alpha(0.35)
	if hovered || held {
		color = th.TextMuted.Alpha(0.85)
	}
	handle.Children(func() {
		ui.Icon(c, icons.SplitView).FontSize(14).TextColor(color)
	})
}

// takePendingTopic hands the topic a background load made to the UI thread,
// which owns t.topic, and its failure if the load found none.
func (t *TopicWindow) takePendingTopic() (*api.TopicInfo, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	pending, pendingErr := t.pendingTopic, t.pendingTopicErr
	t.pendingTopic, t.pendingTopicErr = nil, nil
	return pending, pendingErr
}

// setTopic shows a topic the background load or the cache produced.
func (t *TopicWindow) setTopic(topic *api.TopicInfo) {
	t.topic = topic
	t.err = nil
	t.bodyPictures = pictureLinks(topic.Content)
	// A new topic has its own thread, and whoever the last reply answered
	// is not in it.
	t.replyTo = ""
	t.recordVisit(topic)
}

// recordVisit writes the topic to the local browsing history. It runs on the
// UI thread with the fully loaded topic, so the title and node are complete;
// a window without an owner (as in tests) simply skips it.
func (t *TopicWindow) recordVisit(topic *api.TopicInfo) {
	if t.owner == nil || t.owner.HistoryRepo == nil || topic == nil || topic.ID < 1 {
		return
	}
	if t.visitedID == topic.ID {
		return
	}
	t.visitedID = topic.ID
	nodeName := ""
	if topic.Node != nil {
		nodeName = topic.Node.Name
	}
	// Keep the poster so the history list can show their avatar without
	// re-fetching the topic from the API.
	var avatarURL, memberName string
	if topic.Member != nil {
		avatarURL = topic.Member.AvatarURL()
		memberName = topic.Member.Username
	}
	if err := t.owner.HistoryRepo.Visit(topic.ID, topic.Title, nodeName, avatarURL, memberName); err == nil {
		t.owner.invalidateHistoryCache()
		// Refresh the main window so the sidebar's history count updates.
		t.owner.invalidate()
	}
}

// retryLoad drops the failed topic state, so the next frame starts the
// first-page load again.
func (t *TopicWindow) retryLoad() {
	t.err = nil
	t.loaded = false
	t.mu.Lock()
	t.replyErr = ""
	t.mu.Unlock()
	t.invalidate()
}

// load shows a cached first screen at once when one is fresh, and fetches
// the topic and its first page in the background otherwise. Draw never
// waits for the network, so the window and its title appear immediately.
func (t *TopicWindow) load() {
	if t.loaded {
		return
	}
	t.loaded = true

	if snap, ok := loadTopicSnapshot(t.topicID); ok {
		t.setTopic(snap.topic)
		t.mu.Lock()
		t.replies = append([]api.ReplyInfo(nil), snap.replies...)
		t.replyIDs = make(map[int]struct{}, len(t.replies))
		for _, r := range t.replies {
			t.replyIDs[r.ID] = struct{}{}
		}
		t.page = 1
		t.pages = snap.pages
		t.loading = false
		t.replyErr = ""
		t.replyRev++
		t.mu.Unlock()

		// Past the fresh window the snapshot is shown at once and refreshed
		// behind it; a younger one avoids the request entirely.
		if time.Since(snap.fetched) >= topicSnapshotFresh {
			go t.fetchInitial(true)
		}
		return
	}

	t.mu.Lock()
	t.loading = true
	t.mu.Unlock()
	go t.fetchInitial(false)
}

// fetchInitial reads the topic and its first reply page together, so the
// window waits for the slower of the two instead of both in turn. The topic
// is handed to the UI thread; the replies are stored under mu.
func (t *TopicWindow) fetchInitial(fromCache bool) {
	t.mu.Lock()
	gen := t.generation
	t.mu.Unlock()

	var (
		topic      *api.TopicInfo
		replies    []api.ReplyInfo
		pagination api.Pagination
		topicErr   error
		repliesErr error
	)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		topic, topicErr = api.NewTopic(t.client).Get(t.topicID)
		if topicErr != nil {
			return
		}
		// The body often answers before the replies do; hand it over now so
		// the window shows it while the first page still loads.
		t.mu.Lock()
		if gen == t.generation {
			t.pendingTopic = topic
		}
		t.mu.Unlock()
		t.invalidate()
	}()
	go func() {
		defer wg.Done()
		replies, pagination, repliesErr = api.NewTopic(t.client).Replies(t.topicID, 1)
	}()
	wg.Wait()

	t.mu.Lock()
	if gen != t.generation {
		// A post reloaded the replies while this read ran, and its own
		// fetch is newer; this result would put the old copy back.
		t.mu.Unlock()
		return
	}

	if topicErr != nil {
		if !fromCache {
			t.pendingTopicErr = topicErr
		}
	} else {
		t.pendingTopic = topic
	}

	if repliesErr != nil {
		if !fromCache {
			t.loading = false
			t.replyErr = repliesErr.Error()
		}
		t.mu.Unlock()
		t.invalidate()
		return
	}

	if t.page <= 1 {
		t.replies = replies
		t.replyIDs = make(map[int]struct{}, len(replies))
		for _, r := range replies {
			t.replyIDs[r.ID] = struct{}{}
		}
		t.page = 1
		t.pages = pagination.Pages
		if pagination.PerPage > 0 {
			t.perPage = pagination.PerPage
		}
		t.loading = false
		t.replyErr = ""
		t.replyRev++
	} else {
		// The reader already asked for later pages; keep them and only
		// move the total, so the refresh cannot drop loaded replies.
		t.pages = pagination.Pages
	}

	// Store while the generation still matches: a post's reload could
	// otherwise store a newer snapshot between the check and this write,
	// and this older read would put the old replies back.
	if topicErr == nil && repliesErr == nil {
		storeTopicSnapshot(t.topicID, topic, replies, pagination.Pages)
	}
	t.mu.Unlock()
	t.invalidate()
}

// loadReplyPage reads one page and appends it, or replaces the list when it
// is the first page after a failed load. A reply posted while a later page
// is being read shifts what that page holds, so an id already loaded is
// dropped rather than drawn twice.
func (t *TopicWindow) loadReplyPage(page int) {
	t.mu.Lock()
	gen := t.generation
	t.mu.Unlock()

	replies, pagination, err := api.NewTopic(t.client).Replies(t.topicID, page)

	t.mu.Lock()
	if gen != t.generation {
		// A post has reloaded the replies; that reload owns loading now.
		t.mu.Unlock()
		return
	}

	t.loading = false
	if err != nil {
		t.replyErr = err.Error()
		t.mu.Unlock()
		t.invalidate()
		return
	}

	t.replyErr = ""
	if page == 1 {
		t.replies = replies
		t.replyIDs = make(map[int]struct{}, len(replies))
		for _, r := range replies {
			t.replyIDs[r.ID] = struct{}{}
		}
		t.page = 1
		t.pages = pagination.Pages
	} else {
		if t.replyIDs == nil {
			t.replyIDs = map[int]struct{}{}
		}
		for _, r := range replies {
			if _, ok := t.replyIDs[r.ID]; ok {
				continue
			}
			t.replyIDs[r.ID] = struct{}{}
			t.replies = append(t.replies, r)
		}
		t.page = page
		t.pages = pagination.Pages
	}
	if pagination.PerPage > 0 {
		t.perPage = pagination.PerPage
	}
	t.replyRev++
	t.mu.Unlock()
	t.invalidate()
}

// maybeLoadMoreReplies asks for the next page once the reader has reached
// the end of what is loaded. It keeps one page in flight at a time.
func (t *TopicWindow) maybeLoadMoreReplies() {
	t.mu.Lock()
	loading, errText := t.loading, t.replyErr
	page, pages := t.page, t.pages
	t.mu.Unlock()

	if loading || errText != "" || page <= 0 || page >= pages {
		return
	}
	// MaxY is 0 before the first layout, or when the page is shorter than
	// the pane; either way the next page is what the reader needs.
	if t.replyScroll.MaxY > 0 && t.replyScroll.Y < t.replyScroll.MaxY-120 {
		return
	}

	t.mu.Lock()
	if t.loading || t.replyErr != "" || t.page <= 0 || t.page >= t.pages {
		t.mu.Unlock()
		return
	}
	t.loading = true
	next := t.page + 1
	t.mu.Unlock()

	t.invalidate()
	go t.loadReplyPage(next)
}

// retryReplies asks the page that failed again, or the first page when the
// initial reply read is what failed. A refresh of the page already loaded,
// which a post runs, is asked again too, so its error can clear.
func (t *TopicWindow) retryReplies() {
	t.mu.Lock()
	if t.loading {
		t.mu.Unlock()
		return
	}

	page := t.page + 1
	switch {
	case t.page == 0:
		page = 1
	case t.page >= t.pages:
		// Every page is loaded: the failed read was a refresh of the last
		// one, so retry that page rather than a page past the end.
		page = t.page
	}
	t.replyErr = ""
	t.loading = true
	t.mu.Unlock()

	t.invalidate()
	go t.loadReplyPage(page)
}

// header shows the topic's title and who wrote it; where the topic lives is
// in the window's nav above.
func (t *TopicWindow) header(c *ui.Context) {
	th := c.Theme()
	topic := t.topic

	author := "匿名用户"
	avatarURL := ""
	if topic.Member != nil {
		if topic.Member.Username != "" {
			author = topic.Member.Username
		}
		avatarURL = topic.Member.AvatarURL()
	}

	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, topic.Title).FontSize(24).FontWeight(700).TextColor(th.Text).MaxLines(3)

		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			// The text column holds only the name and the meta line, so the
			// two lines stay shorter than the avatar and centre inside it;
			// the action buttons sit beside the column instead of in the
			// name line, where their height would push the meta line past
			// the avatar.
			t.profileAvatarButton(c, author, avatarURL, 36, topic.Member)

			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, author).FontSize(13).FontWeight(600).
						TextColor(th.Text).SingleLine()
					if topic.Member != nil && topic.Member.Pro > 0 {
						ui.Badge(c, "PRO")
					}
				})
				// The date and counts sit under the author line; a hairline
				// sets the date apart from the number-plus-label counts,
				// which stay quiet at zero.
				ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, formatDateTime(topic.Created)).
						FontSize(10).TextColor(th.TextMuted).SingleLine()
					ui.Box(c).Width(1).Height(8).
						Background(th.Border.Alpha(0.5))
					topicStat(c, th, topic.Replies, "回复")
					topicStat(c, th, topic.Stars, "收藏")
					topicStat(c, th, topic.Thanks, "感谢")
				})
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				aiSummaryHeaderButton(c, "AI 总结", t.openAISummary)
				t.subscriptionHeaderButton(c)
				t.openInBrowserButton(c)
			})
		})
	})
}

// topicStat is one count of the topic header: the number stands out when
// there is something to count and stays as quiet as its label at zero.
func topicStat(c *ui.Context, th *ui.Theme, count int, label string) {
	numberColor, weight := th.TextMuted, 500
	if count > 0 {
		numberColor, weight = th.Text, 600
	}
	ui.Row(c).AlignItems(ui.Baseline).Gap(2).Children(func() {
		ui.Text(c, strconv.Itoa(count)).FontSize(11).FontWeight(weight).
			TextColor(numberColor).SingleLine()
		ui.Text(c, label).FontSize(10).TextColor(th.TextMuted).SingleLine()
	})
}

// openInBrowserButton opens the topic on v2ex.com. It is an icon button in
// the header's action cluster, so it takes no width from the author and
// meta lines while its tooltip names it.
func (t *TopicWindow) openInBrowserButton(c *ui.Context) {
	headerButtonIcon(c, "在浏览器打开", func() {
		go mygo.Shell.OpenExternal(topicURL(*t.topic))
	}, func() ui.Element {
		return ui.Icon(c, icons.ArrowUpRight).FontSize(15).TextColor(c.Theme().TextMuted)
	})
}

// replyComposer draws the reply box at the bottom of the topic pane. It
// posts through the site's form, so it asks for the web login until one is
// saved.
func (t *TopicWindow) replyComposer(c *ui.Context) {
	if t.owner == nil || t.topic == nil {
		return
	}
	th := c.Theme()
	cookie, _, _, _, _ := t.owner.webSnapshot()

	t.mu.Lock()
	sending := t.replySending
	notice := t.replyNotice
	noticeOK := t.replyNoticeOK
	t.mu.Unlock()

	ui.Column(c).FillWidth().Padding(14).Radius(12).
		Background(th.Surface).
		Border(1, th.Border.Alpha(0.35)).
		Gap(10).
		Children(func() {
			if cookie == "" {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "登录 V2EX 网页版后可以回复主题").
						FontSize(11).TextColor(th.TextMuted).Grow(1)
					ui.ButtonBase(c).Label("网页登录").
						Padding(4, 8).Radius(6).
						Background(th.Background).
						Border(1, th.Border.Alpha(0.4)).
						Children(func() {
							ui.Text(c, "网页登录").FontSize(11).TextColor(th.Text)
						}).
						OnClick(func() {
							proxy := t.owner.ProxyURL
							OpenWebLoginWindow(func(cookie string) {
								t.owner.onWebLogin(cookie, proxy)
								invalidateTopicWindow()
							})
						})
				})
				return
			}

			// The head names who the reply answers, as a chip of the accent
			// the way a node is tagged, and switches the body between
			// writing the reply and seeing it as the thread will show it.
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "回复").FontSize(11).FontWeight(600).
					TextColor(th.TextMuted)
				if t.replyTo == "" {
					ui.Text(c, "主题").FontSize(11).FontWeight(600).
						TextColor(th.TextMuted)
				} else {
					t.replyToChip(c)
				}
				ui.Spacer(c)
				seg := ui.Segmented(c, &t.replyPreviewTab, "编写", "预览").
					Label("编写或预览")
				if seg.Changed() && t.replyPreviewTab == 0 {
					// Back to writing: the caret belongs in the draft already.
					t.focusReplyDraft = true
				}
			})

			if t.replyPreviewTab == 1 {
				t.replyPreview(c)
			} else {
				area := ui.TextArea(c, &t.replyDraft).
					FontSize(12.5).
					Height(88).
					Padding(8, 10).
					Radius(8).
					Background(th.Background).
					Border(1, th.Border.Alpha(0.45)).
					Placeholder("写下你的回复…  支持 Markdown").
					Label("回复内容")
				if area.Focused() {
					area.Border(1, th.Accent.Alpha(0.5))
				}
				// An emoji or a Markdown snippet clicked in an earlier frame
				// waits for this build, where the Element is valid again.
				t.insertPendingEmoji(area)
				t.insertPendingMarkup(area)
				if t.focusReplyDraft {
					area.Focus(ui.FocusOptions{PreventScroll: true})
					t.focusReplyDraft = false
				}
				if area.Shortcut(ui.Ctrl, ui.KeyEnter) ||
					area.Shortcut(ui.Super, ui.KeyEnter) {
					t.submitReply()
				}
				if area.Changed() {
					// A Chinese IME types the full-width ＠, which the site
					// reads as plain text and which looks split from the
					// name it was meant to mention.
					t.normalizeMentionInput(area)
					t.invalidate()
				}

				if t.replyEmojiOpen {
					t.replyEmojiPanel(c)
				}
			}

			if notice != "" {
				color := th.Accent
				if !noticeOK {
					color = th.Warning
				}
				ui.Text(c, notice).FontSize(11).TextColor(color).MaxLines(2)
			}

			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(2).Children(func() {
					for _, tool := range replyMarkdownTools {
						tool := tool
						var button ui.Element
						button = ui.ButtonBase(c).Label(tool.hint).
							Size(tool.width, 24).Radius(6).
							Cursor(ui.CursorPointer).
							Tooltip(tool.hint).
							Draw(func(p *ui.Painter, r ui.Rect) {
								if button.Hovered() {
									p.Fill(r, th.SurfaceHover, 6)
								}
							})
						button.Children(func() {
							mark := ui.Text(c, tool.label).FontSize(11).
								TextColor(th.TextMuted)
							if tool.bold {
								mark.FontWeight(700)
							}
							if tool.italic {
								mark.Italic()
							}
						}).OnClick(func() {
							t.pendingInsert = tool.insert
							t.focusReplyDraft = true
							t.invalidate()
						})
					}
				})

				ui.Spacer(c)

				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					label := "表情"
					if t.replyEmojiOpen {
						label = "收起表情"
					}
					var emojiButton ui.Element
					emojiButton = ui.ButtonBase(c).Label(label).
						Padding(0, 10).Radius(6).Height(26).
						Cursor(ui.CursorPointer).
						Border(1, th.Border.Alpha(0.45)).
						Draw(func(p *ui.Painter, r ui.Rect) {
							if emojiButton.Hovered() {
								p.Fill(r, th.SurfaceHover, 6)
							}
						})
					emojiButton.Children(func() {
						ui.Text(c, label).FontSize(11).TextColor(th.Text)
					}).OnClick(func() {
						t.replyEmojiOpen = !t.replyEmojiOpen
						t.replyPreviewTab = 0
						t.focusReplyDraft = true
						t.invalidate()
					})

					submitLabel := "发表评论"
					if sending {
						submitLabel = "发送中…"
					}
					var submit ui.Element
					submit = ui.ButtonBase(c).Label("发表评论（Ctrl+Enter）").
						Padding(0, 14).Radius(6).Height(26).
						Background(th.Accent).
						Cursor(ui.CursorPointer).
						Tooltip("Ctrl+Enter 发送")
					if strings.TrimSpace(t.replyDraft) == "" || sending {
						submit = submit.Background(th.Accent.Alpha(0.45))
					}
					submit.Children(func() {
						ui.Text(c, submitLabel).FontSize(11).FontWeight(600).
							TextColor(ui.Hex("#FFFFFF"))
					}).OnClick(func() {
						t.submitReply()
					})
				})
			})
		})
}

// normalizeMentionInput turns a full-width ＠ in the draft into the ASCII @
// the site reads, one per frame: an IME in Chinese mode types the wide one,
// which mentions nobody and leaves a gap before the name.
func (t *TopicWindow) normalizeMentionInput(area ui.Element) {
	for i, r := range []rune(t.replyDraft) {
		if r == '＠' {
			// The swap keeps the length, so the caret the typing left
			// stays where it was rather than jumping to the mention.
			start, end := area.TextSelection()
			area.ReplaceText(i, i+1, "@")
			area.SetTextSelection(start, end)
			return
		}
	}
}

// insertPendingEmoji puts a clicked emoji in at the text area's caret, as an
// undoable edit, and gives the area the focus back. It runs while the
// composer builds, where the area's Element is valid.
func (t *TopicWindow) insertPendingEmoji(area ui.Element) {
	if t.pendingEmoji == "" {
		return
	}
	start, end := area.TextSelection()
	area.ReplaceText(start, end, t.pendingEmoji)
	t.pendingEmoji = ""
	t.focusReplyDraft = true
}

// replyInsert is the Markdown a toolbar button adds: before and after the
// selection, or the prefix of a line at the caret.
type replyInsert struct {
	before, after string
	line          string
}

// replyTool is one button of the composer's Markdown bar: what it writes,
// the glyph it shows and how wide it is.
type replyTool struct {
	label  string
	hint   string
	bold   bool
	italic bool
	width  float32
	insert replyInsert
}

// replyMarkdownTools are the composer's Markdown buttons, left to right.
// They write the syntax V2EX renders, so a reply looks in the thread as it
// looked in the preview, and wraps the selection when there is one.
var replyMarkdownTools = []replyTool{
	{label: "B", hint: "加粗 **文字**", bold: true, width: 24,
		insert: replyInsert{before: "**", after: "**"}},
	{label: "I", hint: "斜体 *文字*", italic: true, width: 24,
		insert: replyInsert{before: "*", after: "*"}},
	{label: "</>", hint: "行内代码 `代码`", width: 30,
		insert: replyInsert{before: "`", after: "`"}},
	{label: "链接", hint: "链接 [文字](地址)", width: 40,
		insert: replyInsert{before: "[", after: "](https://)"}},
	{label: "引用", hint: "引用 > 引文", width: 40,
		insert: replyInsert{line: "> "}},
}

// insertPendingMarkup puts the Markdown a toolbar button queued at the
// caret, wrapping the selection when there is one and leaving the caret
// inside the markers otherwise, so the next word is already bold, italic or
// code. It runs while the composer builds, where the area's Element is
// valid.
func (t *TopicWindow) insertPendingMarkup(area ui.Element) {
	ins := t.pendingInsert
	if ins.before == "" && ins.after == "" && ins.line == "" {
		return
	}
	t.pendingInsert = replyInsert{}

	start, end := area.TextSelection()
	runes := []rune(t.replyDraft)
	if start > len(runes) {
		start = len(runes)
	}
	if end > len(runes) {
		end = len(runes)
	}
	if start > end {
		start, end = end, start
	}
	selected := string(runes[start:end])

	text, caret := ins.line+selected, start+len([]rune(ins.line))
	if ins.line == "" {
		text = ins.before + selected + ins.after
		caret = start + len([]rune(ins.before))
	}
	area.ReplaceText(start, end, text)
	area.SetTextSelection(caret, caret+len([]rune(selected)))
	t.focusReplyDraft = true
}

// replyToChip tags the reply the composer answers, the way a node is
// tagged: the name in the accent on a tint of it, with a cross that gives
// the box back to the topic while keeping the words already written.
func (t *TopicWindow) replyToChip(c *ui.Context) {
	th := c.Theme()

	var chip ui.Element
	chip = ui.ButtonBase(c).Label("取消回复 @"+t.replyTo).
		Padding(1, 7).Height(20).Radius(999).
		Gap(4).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).
		Background(th.Accent.Alpha(0.12)).
		Border(1, th.Accent.Alpha(0.3)).
		Tooltip("点击取消回复 @" + t.replyTo).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if chip.Hovered() {
				p.Fill(r, th.Accent.Alpha(0.2), 999)
			}
		})
	chip.Children(func() {
		ui.Text(c, "@"+t.replyTo).FontSize(10.5).FontWeight(600).
			TextColor(th.Accent)
		ui.Icon(c, icons.Close).FontSize(8).TextColor(th.Accent.Alpha(0.7))
	}).OnClick(func() {
		t.replyTo = ""
		t.invalidate()
	})
}

// replyPreview shows the draft as the thread will render it, with the same
// Markdown options a reply gets, so the preview keeps the promise the box
// makes about what gets posted.
func (t *TopicWindow) replyPreview(c *ui.Context) {
	th := c.Theme()

	box := ui.Box(c).FillWidth().Height(88).Radius(8).
		Background(th.Background).
		Border(1, th.Border.Alpha(0.45)).
		Padding(6, 8)
	if strings.TrimSpace(t.replyDraft) == "" && t.replyTo == "" {
		box.Children(func() {
			ui.Text(c, "编辑区里的 Markdown 会按帖子里的样子排在这里。").
				FontSize(11).TextColor(th.TextMuted.Alpha(0.75))
		})
		return
	}

	// The chip is not in the draft, so the preview puts it back: what shows
	// here is what the thread will show once posted.
	box.Children(func() {
		ui.Scroll(c).FillWidth().FillHeight().Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				markdown.View(c, replyPost(t.replyTo, t.replyDraft),
					t.topicMarkdown(&markdown.Options{}))
			})
		})
	})
}

// replyEmojiPanel draws the composer's emoji picker. Unicode emoji need no
// picture host: V2EX stores them as text and shows them as they are. The
// picture emojis use Imgur, one of the hosts V2EX embeds bare links from.
func (t *TopicWindow) replyEmojiPanel(c *ui.Context) {
	th := c.Theme()
	ui.Column(c).FillWidth().Padding(8).Radius(8).
		Background(th.Background).
		Border(1, th.Border.Alpha(0.3)).
		Gap(8).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Segmented(c, &t.replyEmojiTab, "Emoji", "图片表情").
					Label("表情类型")
				ui.Spacer(c)
				hint := "点击插入到光标处"
				if t.replyEmojiTab == 1 {
					hint = "插入 Imgur 图片链接，V2EX 会自动展开"
				}
				ui.Text(c, hint).FontSize(10).TextColor(th.TextMuted)
			})

			if t.replyEmojiTab == 1 {
				ui.Scroll(c).FillWidth().Height(108).Children(func() {
					ui.Row(c).FillWidth().Wrap().Gap(2).Children(func() {
						for _, emoji := range replyPictureEmojis {
							emoji := emoji
							t.replyPictureEmojiButton(c, emoji)
						}
					})
				})
				return
			}

			ui.Row(c).FillWidth().Wrap().Gap(2).Children(func() {
				for _, emoji := range replyEmojis {
					emoji := emoji
					button := ui.ButtonBase(c).Label("插入表情 "+emoji).
						Size(30, 30).Radius(6)
					if button.Hovered() {
						button.Background(th.Surface)
					}
					button.Children(func() {
						ui.Text(c, emoji).FontSize(17)
					}).OnClick(func() {
						t.pendingEmoji = emoji
						t.invalidate()
					})
				}
			})
		})
}

// replyPictureEmojiButton draws one picture emoji, its sharper preview once
// it loads and its name until then.
func (t *TopicWindow) replyPictureEmojiButton(c *ui.Context, emoji pictureEmoji) {
	th := c.Theme()
	img := avatarImage(t.proxy, emoji.preview, t.invalidateSoon)
	button := ui.ButtonBase(c).Label("插入图片表情 "+emoji.name).
		Size(34, 34).Radius(6)
	if button.Hovered() {
		button.Background(th.Surface)
	}
	button.Children(func() {
		if img == nil {
			ui.Text(c, emoji.name).FontSize(9).TextColor(th.TextMuted)
			return
		}
		ui.Image(c, img).Height(26).Radius(4)
	}).OnClick(func() {
		t.pendingEmoji = replyPictureEmojiText(emoji.url)
		t.invalidate()
	})
}

// submitReply posts the draft through the web session and reloads the
// replies on success.
func (t *TopicWindow) submitReply() {
	if t.owner == nil || t.topic == nil {
		return
	}
	if strings.TrimSpace(t.replyDraft) == "" {
		t.setReplyNotice("回复内容不能为空", false)
		return
	}
	// The chip above the box is not part of the draft; the @name goes back
	// on here, where V2EX reads it as the reply's target.
	content := replyPost(t.replyTo, t.replyDraft)
	if content == "" {
		t.setReplyNotice("回复内容不能为空", false)
		return
	}
	cookie, _, _, _, _ := t.owner.webSnapshot()
	if cookie == "" {
		t.setReplyNotice("请先完成网页登录", false)
		return
	}

	t.mu.Lock()
	if t.replySending {
		t.mu.Unlock()
		return
	}
	t.replySending = true
	t.replyNotice = ""
	t.mu.Unlock()

	proxy := t.owner.ProxyURL
	topicID := t.topic.ID
	t.invalidate()

	go func() {
		session, err := api.NewWebSession(proxy, cookie)
		if err == nil {
			err = session.Reply(topicID, content)
		}

		t.mu.Lock()
		t.replySending = false
		if err != nil {
			t.replyNotice = "评论失败：" + err.Error()
			t.replyNoticeOK = false
		} else {
			t.replyNotice = "评论成功"
			t.replyNoticeOK = true
			t.replySent = true
		}
		t.mu.Unlock()

		if errors.Is(err, api.ErrWebSignedOut) {
			t.owner.forgetWebCookie()
			t.setReplyNotice("登录已失效，请重新登录", false)
			return
		}
		if err == nil {
			t.reloadReplies()
		}
		t.invalidate()
	}()
}

// setReplyNotice reports the composer's outcome.
func (t *TopicWindow) setReplyNotice(msg string, ok bool) {
	t.mu.Lock()
	t.replyNotice = msg
	t.replyNoticeOK = ok
	t.mu.Unlock()
	t.invalidate()
}

// reloadReplies rereads the topic and its replies after a post, so the new
// one shows and the count moves.
func (t *TopicWindow) reloadReplies() {
	t.mu.Lock()
	t.generation++
	gen := t.generation
	t.mu.Unlock()

	topic, err := api.NewTopic(t.client).Get(t.topicID)
	if err != nil {
		t.failReload(gen, err)
		return
	}
	replies, pagination, err := api.NewTopic(t.client).Replies(t.topicID, 1)
	if err != nil {
		t.failReload(gen, err)
		return
	}

	t.mu.Lock()
	if gen != t.generation {
		t.mu.Unlock()
		return
	}
	t.pendingTopic = topic
	t.replyErr = ""

	// Keep the pages already read: the new reply is at the end, so a
	// reader who had loaded them all only needs the last page again. A
	// burst that filled more than one new page is left to scrolling, as
	// jumping to its end would number the floors past the pages between.
	oldPages := t.pages
	caughtUp := t.page > 0 && t.page >= oldPages
	reset := t.page <= 0 || len(t.replies) == 0 || pagination.Pages < t.page
	lastPage := 0
	switch {
	case reset:
		t.replies = replies
		t.replyIDs = make(map[int]struct{}, len(replies))
		for _, r := range replies {
			t.replyIDs[r.ID] = struct{}{}
		}
		t.page = 1
		t.pages = pagination.Pages
		if pagination.PerPage > 0 {
			t.perPage = pagination.PerPage
		}
		t.loading = false
		t.replyRev++
	case caughtUp && pagination.Pages > 0 && pagination.Pages <= oldPages+1:
		t.pages = pagination.Pages
		t.loading = true
		lastPage = pagination.Pages
	default:
		t.pages = pagination.Pages
		t.loading = false
	}
	// Store under the same lock as the generation check, so a newer reload
	// cannot replace this snapshot in between.
	storeTopicSnapshot(t.topicID, topic, replies, pagination.Pages)
	t.mu.Unlock()

	t.invalidate()
	if lastPage > 0 {
		go t.loadReplyPage(lastPage)
	}
}

// failReload clears the loading state when the refresh after a post cannot
// read the replies, so the panel reports the error instead of spinning. A
// newer refresh has taken over when gen is stale; its state stays.
func (t *TopicWindow) failReload(gen int, err error) {
	t.mu.Lock()
	if gen != t.generation {
		t.mu.Unlock()
		return
	}
	t.loading = false
	t.replyErr = err.Error()
	t.mu.Unlock()
	t.invalidate()
}

// repliesHeader is the panel's fixed heading: the reply count and how many
// are loaded, over a hairline, so they stay in view while the replies
// scroll under them.
func (t *TopicWindow) repliesHeader(c *ui.Context) {
	th := c.Theme()

	t.mu.Lock()
	loaded := len(t.replies)
	loading := t.loading
	replyErr := t.replyErr
	page, pages := t.page, t.pages
	t.mu.Unlock()

	total := t.topic.Replies
	if total < loaded {
		total = loaded
	}

	ui.Column(c).FillWidth().Padding(0, 16, 10, 0).Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, fmt.Sprintf("全部回复（%d）", total)).
				FontSize(14).FontWeight(600).TextColor(th.Text).Grow(1)

			switch {
			case loading:
				label := "加载中…"
				if total > 0 {
					label = fmt.Sprintf("加载中 %d/%d", loaded, total)
				}
				ui.Text(c, label).FontSize(11).TextColor(th.TextMuted)
			case replyErr != "":
				label := "加载更多失败"
				if loaded == 0 {
					label = "加载回复失败"
				}
				ui.Text(c, label).FontSize(11).TextColor(th.Warning)
				t.retryRepliesButton(c)
			case page > 0 && page < pages:
				ui.Text(c, fmt.Sprintf("已加载 %d 条 · 滚动加载更多", loaded)).
					FontSize(11).TextColor(th.TextMuted)
			default:
				ui.Text(c, fmt.Sprintf("已加载 %d 条", loaded)).
					FontSize(11).TextColor(th.TextMuted)
			}
		})

		ui.Box(c).FillWidth().Height(1).Background(th.Border.Alpha(0.2))
	})
}

// retryRepliesButton draws the small control that asks a failed page again.
func (t *TopicWindow) retryRepliesButton(c *ui.Context) {
	th := c.Theme()
	ui.ButtonBase(c).Label("重试").Padding(2, 8).Radius(4).
		Background(th.Accent.Alpha(0.12)).
		Children(func() {
			ui.Text(c, "重试").FontSize(10).TextColor(th.Accent)
		}).
		OnClick(t.retryReplies)
}

// repliesList draws the replies as a continuous thread instead of a stack of
// cards, so the list reads like the post streams of Discourse and Flarum.
func (t *TopicWindow) repliesList(c *ui.Context) {
	th := c.Theme()

	t.mu.Lock()
	count := len(t.replies)
	rev := t.replyRev
	loading := t.loading
	replyErr := t.replyErr
	rebuild := t.threadRev != rev || len(t.thread) != count
	var replies []api.ReplyInfo
	if rebuild {
		replies = append([]api.ReplyInfo(nil), t.replies...)
	}
	t.mu.Unlock()

	if count == 0 {
		switch {
		case replyErr != "":
			ui.Column(c).Gap(8).Children(func() {
				ui.Text(c, "加载回复失败："+replyErr).
					FontSize(12).TextColor(th.Warning)
				t.retryRepliesButton(c)
			})
		case loading:
			ui.Text(c, "正在加载回复…").FontSize(12).TextColor(th.TextMuted)
		default:
			ui.Text(c, "还没有回复。").FontSize(12).TextColor(th.TextMuted)
		}
		return
	}

	if rebuild {
		t.thread = threadReplies(replies)
		t.threadRev = rev
		t.replyRows = flattenReplies(t.thread)
	}
	nodes := t.thread
	displays := t.replyRows
	if len(displays) == 0 {
		return
	}

	t.replyListState.Key = func(i int) any {
		if i >= 0 && i < len(displays) {
			return nodes[displays[i].nodeIndex].reply.ID
		}
		return i
	}
	ui.List(c, &t.replyListState, len(displays), func(i int) {
		d := displays[i]
		t.replyDisplayRow(c, th, nodes[d.nodeIndex], d)
	}).FillWidth().Grow(1).
		Padding(0, 16, 8, 0).
		ScrollbarInsets(6, 0, 6, 0).
		TrackScroll(&t.replyScroll)
}

// replyDisplay is one row of the flattened reply conversation: which thread
// node it shows, its level (0 for a conversation's root, 1 for every reply
// gathered under it), and how the tree connector lines join neighbouring
// rows without state carried between list items.
type replyDisplay struct {
	nodeIndex int
	depth     int
	rootFloor int  // floor number of the conversation's root reply
	rootStart bool // starts a new root conversation after the first
	hasKids   bool // root row with replies below: draw the trunk under its avatar
	groupEnd  bool // last row of the conversation: the child trunk stops here
}

// flattenReplies turns the threaded replies into rows for the virtual list.
// A conversation is drawn in two levels, as the reference thread layout: its
// root at depth 0, and every answer anywhere in its branch at depth 1 so
// deep @ chains never indent the text off the pane. The header's → #floor
// badge and the body's @user #floor prefix say which floor an answer names.
func flattenReplies(nodes []replyNode) []replyDisplay {
	rows := make([]replyDisplay, 0, len(nodes))
	var addChildren func(indices []int, rootFloor int)
	addChildren = func(indices []int, rootFloor int) {
		for _, index := range indices {
			rows = append(rows, replyDisplay{
				nodeIndex: index,
				depth:     1,
				rootFloor: rootFloor,
			})
			addChildren(nodes[index].children, rootFloor)
		}
	}

	firstRoot := true
	for i := range nodes {
		if nodes[i].parent >= 0 {
			continue
		}
		rootFloor := nodes[i].floor
		start := len(rows)
		rows = append(rows, replyDisplay{
			nodeIndex: i,
			depth:     0,
			rootFloor: rootFloor,
			rootStart: !firstRoot,
		})
		firstRoot = false
		addChildren(nodes[i].children, rootFloor)
		if len(rows) > start+1 {
			rows[start].hasKids = true
			rows[len(rows)-1].groupEnd = true
		}
	}
	return rows
}

const (
	replyRootAvatarSize  = 32
	replyChildAvatarSize = 24
	replyRootGap         = 12
	replyChildGap        = 10
	replyRowPadX         = 6
	replyRootPadTop      = 10
	replyRootPadBottom   = 10
	replyChildPadTop     = 8
	replyChildPadBottom  = 10
	replyTreeRadius      = 11
	replyTreeWidth       = 1.5
)

// replyContentOffset is how far a child avatar's left edge sits past the
// row's padded left edge: right under the root's author name. The vertical
// tree line runs down the root avatar's horizontal centre.
const replyContentOffset = replyRootAvatarSize + replyRootGap

// replyTreeColor is the muted grey of the rounded branch lines.
func replyTreeColor(th *ui.Theme) ui.Color {
	return th.TextMuted.Alpha(0.32)
}

// replyLinkColor is the blue of @user #floor prefixes and → #floor badges:
// a touch brighter than Accent on dark surfaces, as in the reference.
func replyLinkColor(th *ui.Theme) ui.Color {
	if th.Dark {
		return th.AccentHover
	}
	return th.Accent
}

// replyDisplayRow draws one flattened reply and its share of the tree lines.
// Each row paints its own segments from its top edge down, so rows virtualised
// in or out of the window still join into one continuous branch line.
func (t *TopicWindow) replyDisplayRow(c *ui.Context, th *ui.Theme, node replyNode, d replyDisplay) {
	ui.Column(c).FillWidth().Children(func() {
		if d.rootStart {
			ui.Box(c).FillWidth().Height(1).
				Background(th.Border.Alpha(0.45)).Margin(4, 0, 2, 0)
		}

		row := t.replyRowShell(c, node, d.depth, d.rootFloor)
		lineColor := replyTreeColor(th)
		if d.depth == 0 {
			if d.hasKids {
				row = row.Draw(func(p *ui.Painter, r ui.Rect) {
					x := r.X + replyRowPadX + replyRootAvatarSize/2
					// Begin behind the lower part of the avatar so the line
					// appears to come straight out of its bottom edge.
					y0 := r.Y + replyRootPadTop + replyRootAvatarSize*0.6
					p.Line(x, y0, x, r.Y+r.H, replyTreeWidth, lineColor)
				})
			}
		} else {
			groupEnd := d.groupEnd
			row = row.Draw(func(p *ui.Painter, r ui.Rect) {
				trunkX := r.X + replyRowPadX + replyRootAvatarSize/2
				branchY := r.Y + replyChildPadTop + replyChildAvatarSize/2
				endX := r.X + replyRowPadX + replyContentOffset - 5

				// Butt caps make neighbouring rows' segments meet squarely
				// at the row boundary without a rounded overlap dot.
				stem := &ui.Path{}
				stem.MoveTo(trunkX, r.Y)
				stemY := branchY - replyTreeRadius
				if !groupEnd {
					stemY = r.Y + r.H
				}
				stem.LineTo(trunkX, stemY).Cap(ui.ButtCap)
				p.StrokePath(stem, replyTreeWidth, lineColor)

				elbow := &ui.Path{}
				elbow.MoveTo(trunkX, branchY-replyTreeRadius).
					QuadTo(trunkX, branchY, trunkX+replyTreeRadius, branchY).
					LineTo(endX, branchY)
				p.StrokePath(elbow, replyTreeWidth, lineColor)
			})
		}
	})
}

// replyNode is one reply in the thread: which earlier reply it answers,
// and the text with its @mention split off. A node whose parent is -1 starts
// a conversation; the others hang under the reply they answer.
type replyNode struct {
	reply    api.ReplyInfo
	content  string
	pictures []pictureLink
	floor    int
	replyTo  string
	replyFor int
	parent   int
	children []int
}

// maxReplyPictureHeight is the tallest a reply's picture shows in the pane.
// A smaller picture keeps its own size; a taller one becomes a thumbnail,
// which opens its original in the lightbox when clicked.
const maxReplyPictureHeight = 260

// maxReplyEmoticonHeight is the size an emoji or sticker shows at in a
// reply: beside the words, not across the pane.
const maxReplyEmoticonHeight = 28

// threadReplies turns the flat reply list into conversations: each reply
// joins the earlier reply it answers, so a parent is always drawn just
// above its answers, and the floors stay ordered inside every branch.
func threadReplies(replies []api.ReplyInfo) []replyNode {
	lastFloor := map[string]int{}
	nodes := make([]replyNode, 0, len(replies))

	for i, reply := range replies {
		author := ""
		if reply.Member != nil {
			author = reply.Member.Username
		}

		mention, body := splitMention(reply.Content)

		node := replyNode{
			reply:   reply,
			content: reply.Content,
			floor:   i + 1,
			parent:  -1,
		}
		if mention != "" && mention != author {
			// The mention becomes the row's reply-target tag, so it comes
			// off the text. A self-mention is no reply target: it keeps the
			// text as written, or the words would vanish with no indicator.
			node.content = body
			if node.content == "" {
				node.content = reply.Content
			}
			node.replyTo = mention
			if target, ok := lastFloor[mention]; ok {
				node.replyFor = target + 1
				node.parent = target
			}
		}
		node.pictures = pictureLinks(node.content)

		index := len(nodes)
		nodes = append(nodes, node)
		if node.parent >= 0 {
			nodes[node.parent].children = append(nodes[node.parent].children, index)
		}
		if author != "" {
			lastFloor[author] = index
		}
	}
	return nodes
}

// splitMention takes a leading @name off a reply, as V2EX writes the person
// a reply answers that way. Anything that is not a plain ASCII username is
// left in the text, so a sentence starting with "@某人" keeps its words.
func splitMention(content string) (mention, rest string) {
	s := strings.TrimSpace(content)
	if !strings.HasPrefix(s, "@") {
		return "", s
	}

	end := 1
	for end < len(s) {
		r := s[end]
		switch {
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			if end == 1 {
				return "", s
			}
			return s[1:end], strings.TrimSpace(s[end:])
		case r == '-' || r == '_':
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		default:
			// Not a username: keep the whole sentence.
			return "", s
		}
		end++
	}

	return s[1:], ""
}

// replyButton is the "回复" a row offers: one click aims the composer at
// this author, names the target in its head and leaves the mention in the
// draft, so a reply in a long thread says who it answers.
func (t *TopicWindow) replyButton(c *ui.Context, author string) {
	th := c.Theme()

	var button ui.Element
	button = ui.ButtonBase(c).Label("回复 "+author).
		Padding(1, 5).
		Radius(4).
		Height(20).
		Cursor(ui.CursorPointer).
		Tooltip("回复 @" + author).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if button.Hovered() {
				p.Fill(r, th.Accent.Alpha(0.13), 4)
			}
		})
	button.Children(func() {
		color := th.TextMuted
		if button.Hovered() {
			color = th.Accent
		}
		ui.Text(c, "回复").FontSize(11).TextColor(color)
	}).OnClick(func() {
		t.startReplyTo(c, author)
	})
}

// startReplyTo points the composer at one reply. The target is held as a
// chip above the box rather than written into it: the draft stays the words
// the answer is made of, and replyPost puts the @name back on when it is
// posted, which is the one place V2EX reads it.
func (t *TopicWindow) startReplyTo(c *ui.Context, author string) {
	if t.owner == nil || author == "" {
		return
	}
	if cookie, _, _, _, _ := t.owner.webSnapshot(); cookie == "" {
		c.Toast("先在左侧登录 V2EX 网页版，才能回复")
		return
	}

	t.replyTo = author
	t.replyPreviewTab = 0
	t.focusReplyDraft = true
	t.invalidate()
}

// replyPost joins the target's mention to the draft, which is what V2EX
// stores and reads back as an answer. A draft that already opens with a
// mention keeps its place: the one naming this target is left alone, and one
// naming somebody else is swapped, so the posted reply answers the row the
// button was clicked on rather than two people at once.
func replyPost(target, draft string) string {
	draft = strings.TrimSpace(draft)
	if target == "" {
		return draft
	}
	if span, ok := headMention(draft); ok && strings.EqualFold(span.name, target) {
		return draft
	}

	if span, ok := headMention(draft); ok {
		runes := []rune(draft)
		return string(runes[:span.start]) + "@" + target + " " +
			string(runes[span.end:])
	}
	return "@" + target + " " + draft
}

// mentionSpan is where the @name at a draft's head sits, in runes, and the
// name itself.
type mentionSpan struct {
	start, end int
	name       string
}

// headMention finds the @name that opens a draft, if one does. It reads the
// same shape splitMention reads in a posted reply: @, a name of letters,
// digits, _ and -, then a space or the end of the text.
func headMention(draft string) (mentionSpan, bool) {
	runes := []rune(draft)
	i := 0
	for i < len(runes) && isMentionSpace(runes[i]) {
		i++
	}
	if i >= len(runes) || runes[i] != '@' {
		return mentionSpan{}, false
	}

	j := i + 1
	for j < len(runes) && isMentionRune(runes[j]) {
		j++
	}
	if j == i+1 {
		return mentionSpan{}, false
	}
	nameEnd := j
	if j < len(runes) && !isMentionSpace(runes[j]) {
		return mentionSpan{}, false
	}
	// Take the space that ends the name with it, so swapping the mention
	// for another does not leave two behind.
	if j < len(runes) && (runes[j] == ' ' || runes[j] == '\t') {
		j++
	}
	return mentionSpan{start: i, end: j, name: string(runes[i+1 : nameEnd])}, true
}

// isMentionSpace reports whether r ends a mention.
func isMentionSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r' || r == '\n'
}

// isMentionRune reports whether r can be part of a V2EX username.
func isMentionRune(r rune) bool {
	switch {
	case r == '-' || r == '_':
		return true
	case r >= '0' && r <= '9':
		return true
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		return true
	}
	return false
}

// replyRow draws a reply on its own, outside the flattened list (previews
// and tests): a root row when it answers nobody, a reply row otherwise.
func (t *TopicWindow) replyRow(c *ui.Context, node replyNode, attached bool) {
	depth, rootFloor := 0, node.floor
	if node.parent >= 0 {
		depth, rootFloor = 1, 0
	}
	t.replyRowShell(c, node, depth, rootFloor)
}

// replyRowShell draws one reply in the reference thread layout: a rounded
// square avatar on the left, author and relative time on the meta line,
// #floor and 回复 on its right, and the content starting under the author.
// A reply inside a conversation carries a blue @user #floor prefix on its
// body and, when it answers a floor other than the conversation root, a
// blue → #floor badge beside its name.
func (t *TopicWindow) replyRowShell(c *ui.Context, node replyNode, depth, rootFloor int) ui.Element {
	th := c.Theme()
	reply := node.reply

	author := "匿名用户"
	avatarURL := ""
	if reply.Member != nil {
		if reply.Member.Username != "" {
			author = reply.Member.Username
		}
		avatarURL = reply.Member.AvatarURL()
	}

	isPoster := t.topic != nil && t.topic.Member != nil &&
		t.topic.Member.Username != "" && author == t.topic.Member.Username

	md, ok := t.repliesMD[reply.ID]
	if !ok {
		md = t.topicMarkdown(&markdown.Options{Theme: &markdown.Theme{Link: replyLinkColor(th)}})
		t.repliesMD[reply.ID] = md
	} else if md.Theme != nil {
		// Follow dark / light switches on an already parsed reply.
		md.Theme.Link = replyLinkColor(th)
	}

	depthRoot := depth == 0
	avatarSize, gap := float32(replyRootAvatarSize), float32(replyRootGap)
	padTop, padBottom, padLeft := float32(replyRootPadTop), float32(replyRootPadBottom), float32(replyRowPadX)
	authorSize := float32(13)
	if !depthRoot {
		avatarSize, gap = replyChildAvatarSize, replyChildGap
		padTop, padBottom = replyChildPadTop, replyChildPadBottom
		padLeft = replyRowPadX + replyContentOffset
		authorSize = 12.5
	}

	row := ui.Row(c).FillWidth().
		Padding(padTop, replyRowPadX, padBottom, padLeft).
		Radius(8).
		Gap(gap).
		AlignItems(ui.Start)
	if row.Hovered() {
		row.Background(th.SurfaceHover.Alpha(0.55))
	}

	row.Children(func() {
		t.replyAvatar(c, author, avatarURL, avatarSize, reply.Member)

		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Text(c, author).FontSize(authorSize).FontWeight(600).TextColor(th.Text)
				if isPoster {
					t.replyTag(c, "楼主", th.Accent, th.Accent.Alpha(0.12))
				}
				if !depthRoot && node.replyFor > 0 && node.replyFor != rootFloor {
					ui.Text(c, "→ #"+strconv.Itoa(node.replyFor)).
						FontSize(11).FontWeight(500).TextColor(replyLinkColor(th)).
						Tooltip(fmt.Sprintf("这条回复直接回答第 %d 楼", node.replyFor))
				}
				ui.Text(c, timeAgo(reply.Created)).FontSize(11).
					TextColor(th.TextMuted).SingleLine().
					Tooltip(time.Unix(reply.Created, 0).Format("2006-01-02 15:04"))
				ui.Spacer(c)
				t.replyFloorButton(c, node.floor)
				// A reply with no member behind it has no name to mention,
				// so there is nobody for the button to answer.
				if reply.Member != nil && reply.Member.Username != "" {
					t.replyButton(c, author)
				}
			})

			content, pictures := replyMentionBody(node)
			t.replyContent(c, content, pictures, md)
			if blocks := findBase64Blocks(node.content); len(blocks) > 0 {
				t.replyBase64(c, reply.ID, blocks)
			}
		})
	})
	return row
}

// replyFloorButton draws the #N floor label on a reply's meta line. Clicking
// it opens that floor on V2EX in the browser, as a thread's #number link does.
func (t *TopicWindow) replyFloorButton(c *ui.Context, floor int) {
	th := c.Theme()
	label := "#" + strconv.Itoa(floor)

	var button ui.Element
	button = ui.ButtonBase(c).Label("打开第 "+strconv.Itoa(floor)+" 楼").
		Padding(1, 3).Height(20).Radius(4).
		Cursor(ui.CursorPointer).
		Tooltip("在浏览器中打开第 " + strconv.Itoa(floor) + " 楼").
		Draw(func(p *ui.Painter, r ui.Rect) {
			if button.Hovered() {
				p.Fill(r, th.Accent.Alpha(0.12), 4)
			}
		})
	button.Children(func() {
		color := th.TextMuted
		if button.Hovered() {
			color = th.Accent
		}
		ui.Text(c, label).FontSize(11).TextColor(color)
	}).OnClick(func() {
		t.mu.Lock()
		perPage := t.perPage
		t.mu.Unlock()
		go mygo.Shell.OpenExternal(replyFloorURL(t.topic, t.topicID, perPage, floor))
	})
}

// replyFloorURL builds V2EX's link to one reply floor, including the page
// query when the floor sits past the first page.
func replyFloorURL(topic *api.TopicInfo, topicID, perPage, floor int) string {
	base := ""
	if topic != nil {
		base = topicURL(*topic)
	}
	if base == "" {
		if topicID <= 0 {
			topicID = 1
		}
		base = "https://www.v2ex.com/t/" + strconv.Itoa(topicID)
	}
	url := base
	if perPage > 0 && floor > perPage {
		url += "?p=" + strconv.Itoa((floor-1)/perPage+1)
	}
	return url + "#reply" + strconv.Itoa(floor)
}

// replyMentionBody puts the blue @user #floor link back in front of a
// reply's body: threadReplies took the leading mention off into replyTo so
// the thread could group by it, and the reference layout writes it inline
// before the words again, with the target floor attached. Picture offsets
// are shifted on a copy so the cached node offsets stay untouched.
func replyMentionBody(node replyNode) (string, []pictureLink) {
	if node.replyTo == "" {
		return node.content, node.pictures
	}
	label := "@" + node.replyTo
	if node.replyFor > 0 {
		label += " #" + strconv.Itoa(node.replyFor)
	}
	prefix := "[" + label + "](" + memberURL + url.PathEscape(node.replyTo) + ")"

	if strings.EqualFold(strings.TrimSpace(node.content), "@"+node.replyTo) {
		// A body that was only the mention is already in the prefix.
		return prefix, nil
	}

	links := make([]pictureLink, len(node.pictures))
	copy(links, node.pictures)
	shift := len(prefix) + 1
	for i := range links {
		links[i].start += shift
		links[i].end += shift
	}
	return prefix + " " + node.content, links
}

// replyAvatar draws the rounded-square avatar of a reply. Clicking it opens
// the member's profile card, as the rest of the window's avatars do.
func (t *TopicWindow) replyAvatar(c *ui.Context, name, avatarURL string, size float32, member *api.MemberInfo) {
	img := avatarBitmap(t.proxy, avatarURL, t.invalidateSoon)
	if member == nil || member.Username == "" {
		avatarSquare(c, name, img, size)
		return
	}

	btn := ui.ButtonBase(c).Label("查看 "+member.Username+" 的资料").
		Size(size, size).Radius(avatarSquareRadius(size)).Clip().Shrink(0).Center().
		Cursor(ui.CursorPointer)
	if !t.profileOpen && t.lightbox == nil {
		btn = btn.Tooltip("查看 " + member.Username + " 的资料")
	}
	btn.Children(func() {
		avatarSquare(c, name, img, size)
	}).OnClick(func() {
		t.profileMember = member
		t.profileOpen = true
		t.invalidate()
	})
}

// pictureURL matches a bare http(s) address in a reply. Whether it points at
// a picture is checked after the match.
var pictureURL = regexp.MustCompile(`https?://[^\s<>"']+`)

// pictureLink is one bare picture address in a reply's text, with where it
// sits in that text.
type pictureLink struct {
	url        string
	start, end int
}

// pictureLinks finds the bare addresses in content that name a picture file.
// Each is loaded in the background; replyContent shows the ones that decode
// as pictures and leaves the rest in the text.
func pictureLinks(content string) []pictureLink {
	var links []pictureLink
	for _, m := range pictureURL.FindAllStringIndex(content, -1) {
		// A destination of markdown's own link or image syntax is already
		// drawn by the markdown view.
		if m[0] >= 2 && content[m[0]-2:m[0]] == "](" {
			continue
		}

		raw := strings.TrimRight(content[m[0]:m[1]],
			".,;:!?)]}>，。；：！？、）】》」』…")
		if !isPictureAddress(raw) {
			continue
		}
		links = append(links, pictureLink{url: raw, start: m[0], end: m[0] + len(raw)})
	}
	return links
}

// isPictureAddress reports whether link names a picture file.
func isPictureAddress(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg":
		return true
	}
	return false
}

// inlinePictureLink reports whether the link shares its line with words, as
// an emoji used inside a sentence does, rather than standing alone as a
// posted picture does.
func inlinePictureLink(content string, link pictureLink) bool {
	lineStart := strings.LastIndexByte(content[:link.start], '\n') + 1
	lineEnd := len(content)
	if i := strings.IndexByte(content[link.end:], '\n'); i >= 0 {
		lineEnd = link.end + i
	}
	return strings.TrimSpace(content[lineStart:link.start]) != "" ||
		strings.TrimSpace(content[link.end:lineEnd]) != ""
}

// squarePicture reports whether the picture is about as wide as it is high,
// as emojis and stickers are and wide screenshots are not.
func squarePicture(img ui.ImageSource) bool {
	w, h := ui.ImageSize(img)
	if h <= 0 {
		return false
	}
	ratio := w / h
	return ratio >= 0.7 && ratio <= 1.4
}

// replyContent draws a reply's text, or the topic body, and the pictures it
// links to: a bare picture address shows its picture below the text once it
// loads. While it loads, or when it is not a picture after all, the address
// stays in the text as written.
func (t *TopicWindow) replyContent(c *ui.Context, content string, links []pictureLink, md *markdown.Options) {
	drawn := false
	start := 0
	for _, link := range links {
		img := avatarImage(t.proxy, link.url, t.invalidateSoon)
		if img == nil {
			continue
		}

		if text := content[start:link.start]; strings.TrimSpace(text) != "" {
			markdown.View(c, text, md)
		}
		// A picture inside a sentence and about square is an emoji or a
		// sticker: it belongs beside the words, at their size. A transparent
		// one is the same even on a line of its own.
		emoticon := emoticonPicture(link.url) ||
			(inlinePictureLink(content, link) && squarePicture(img))
		var picture ui.Element
		if emoticon {
			picture = ui.Image(c, img).Height(maxReplyEmoticonHeight).
				AlignSelf(ui.Start).
				Radius(4).
				Cursor(ui.CursorPointer)
		} else {
			// A picture keeps its own size until it would be taller than the
			// cap; a taller one becomes a thumbnail that opens the lightbox.
			_, height := ui.ImageSize(img)
			picture = ui.Image(c, img).Height(min(height, maxReplyPictureHeight)).
				MaxWidthPercent(100).
				AlignSelf(ui.Start).
				Radius(8).
				Cursor(ui.CursorPointer)
		}
		// The hint belongs to the inline picture only; while the lightbox is
		// open it would otherwise linger over the overlay.
		if t.lightbox == nil {
			picture = picture.Tooltip("点击查看原图")
		}
		picture.OnClick(func() { t.showPicture(img, link.url) })
		start = link.end
		drawn = true
	}

	if !drawn {
		markdown.View(c, content, md)
		return
	}
	if tail := content[start:]; strings.TrimSpace(tail) != "" {
		markdown.View(c, tail, md)
	}
}

// replyTag draws a small pill in a reply's meta line, as the poster badge
// and the reply target use.
func (t *TopicWindow) replyTag(c *ui.Context, label string, fg, bg ui.Color) {
	ui.Box(c).Padding(1, 6).Radius(4).Background(bg).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(fg).SingleLine()
	})
}
