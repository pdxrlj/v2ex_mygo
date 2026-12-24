package components

import (
	"fmt"
	"log"
	"sync"

	"mygo_demo/assets/img"
	"mygo_demo/internal/api"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// subscriptionWindow is the notification list window the app keeps open.
// The subscription poll invalidates it from another goroutine, so its
// mutex guards the pointer.
var (
	subscriptionWindowMu sync.Mutex
	subscriptionWindow   *mygo.Window
)

const (
	subscriptionWindowWidth     = 560
	subscriptionWindowHeight    = 620
	subscriptionWindowMinWidth  = 420
	subscriptionWindowMinHeight = 360
)

// subscriptionWindowOpen reports whether the notification list window is
// open, whether or not it has the focus. An open list refreshes itself when
// the poll adds a batch, so a reminder card is not needed on top of it.
func subscriptionWindowOpen() bool {
	subscriptionWindowMu.Lock()
	win := subscriptionWindow
	subscriptionWindowMu.Unlock()
	return win != nil
}

// subscriptionWindowListCache keeps the notification rows for the open list
// window, so redraws of that window do not query SQLite every frame.
var subscriptionWindowListCache struct {
	sync.Mutex
	items  []repo.SubscriptionNotification
	err    error
	loaded bool
}

func invalidateSubscriptionWindowCache() {
	subscriptionWindowListCache.Lock()
	subscriptionWindowListCache.items = nil
	subscriptionWindowListCache.err = nil
	subscriptionWindowListCache.loaded = false
	subscriptionWindowListCache.Unlock()
}

func cachedSubscriptionNotifications(v *View) ([]repo.SubscriptionNotification, error) {
	subscriptionWindowListCache.Lock()
	defer subscriptionWindowListCache.Unlock()
	if !subscriptionWindowListCache.loaded {
		items, err := v.SubscriptionsRepo.Notifications(200)
		subscriptionWindowListCache.items = items
		subscriptionWindowListCache.err = err
		subscriptionWindowListCache.loaded = true
	}
	return subscriptionWindowListCache.items, subscriptionWindowListCache.err
}

// invalidateSubscriptionWindow redraws the list when a poll adds a batch.
func invalidateSubscriptionWindow() {
	invalidateSubscriptionWindowCache()
	subscriptionWindowMu.Lock()
	win := subscriptionWindow
	subscriptionWindowMu.Unlock()
	if win != nil {
		win.Invalidate()
	}
}

// OpenSubscriptionWindow lists the new-reply notifications of the followed
// topics, marking them read.
func OpenSubscriptionWindow(v *View) {
	subscriptionWindowMu.Lock()
	old := subscriptionWindow
	subscriptionWindow = nil
	subscriptionWindowMu.Unlock()
	if old != nil {
		old.Close()
	}

	closeSubscriptionPopup()
	invalidateSubscriptionWindowCache()
	_ = v.SubscriptionsRepo.MarkNotificationsRead()
	v.invalidateSubscriptionCache()
	v.invalidate()
	invalidateTopicWindow()

	windowX, windowY := bottomRightPosition(mygo.Screen.PrimaryDisplay(),
		subscriptionWindowWidth, subscriptionWindowHeight)

	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{
		Title:           "订阅通知",
		Width:           subscriptionWindowWidth,
		Height:          subscriptionWindowHeight,
		X:               windowX,
		Y:               windowY,
		MinWidth:        subscriptionWindowMinWidth,
		MinHeight:       subscriptionWindowMinHeight,
		BackgroundColor: "light-dark(#f5f6f8, #16181c)",
		Content: ui.View(func(c *ui.Context) {
			useAppTheme(c)
			t := c.Theme()
			items, err := cachedSubscriptionNotifications(v)

			ui.Column(c).Fill().Padding(18).Gap(12).Background(t.Surface).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "订阅通知").FontSize(18).FontWeight(700).TextColor(t.Text)
					ui.Spacer(c)
					ui.Text(c, "订阅主题有新回复时汇总到这里").
						FontSize(11).TextColor(t.TextMuted)
				})
				ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25))

				switch {
				case err != nil:
					ui.Text(c, "读取订阅通知失败。").FontSize(12).TextColor(t.TextMuted)
				case len(items) == 0:
					ui.Column(c).FillWidth().Grow(1).Center().Gap(8).Children(func() {
						ui.Text(c, "暂无订阅通知").FontSize(13).TextColor(t.TextMuted)
						ui.Text(c, "订阅的主题有新回复时会出现在这里。").
							FontSize(11).TextColor(t.TextMuted)
					})
				default:
					ui.Scroll(c).FillWidth().Grow(1).Children(func() {
						ui.Column(c).FillWidth().Children(func() {
							for i, n := range items {
								v.subscriptionNotificationRow(c, n, win)
								if i < len(items)-1 {
									ui.Box(c).FillWidth().Height(1).
										Background(t.Border.Alpha(0.15))
								}
							}
						})
					})
				}
			})
		}),
	})

	subscriptionWindowMu.Lock()
	subscriptionWindow = win
	subscriptionWindowMu.Unlock()
	win.OnClosed(func() {
		subscriptionWindowMu.Lock()
		if subscriptionWindow == win {
			subscriptionWindow = nil
		}
		subscriptionWindowMu.Unlock()
	})
	if err := win.SetIcon(img.LogoPNG); err != nil {
		log.Printf("subscription window icon: %v", err)
	}
}

// subscriptionNotificationRow draws one batch: which topic got how many
// replies, who replied last, and when. Clicking it opens the topic.
func (v *View) subscriptionNotificationRow(c *ui.Context, n repo.SubscriptionNotification, win *mygo.Window) {
	t := c.Theme()

	row := ui.ButtonBase(c).FillWidth().
		Padding(10, 8).
		Radius(8).
		Gap(10).
		AlignItems(ui.Start).
		Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(t.Surface)
	}

	row.Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			title := n.TopicTitle
			if title == "" {
				title = fmt.Sprintf("主题 #%d", n.TopicID)
			}
			ui.Text(c, title).FontSize(13).FontWeight(600).
				TextColor(t.Text).MaxLines(1)

			meta := fmt.Sprintf("新增 %d 条回复 · 共 %d 条", n.NewReplies, n.TotalReplies)
			if n.LastReplyBy != "" {
				meta += " · 最后回复 " + n.LastReplyBy
			}
			ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted)
		})
		ui.Text(c, timeAgo(n.CreatedAt.Unix())).FontSize(10).
			TextColor(t.TextMuted).SingleLine()
	})

	row.OnClick(func() {
		if win != nil {
			win.Close()
		}
		OpenTopicWindow(v, api.TopicInfo{ID: n.TopicID, Title: n.TopicTitle})
	})
}
