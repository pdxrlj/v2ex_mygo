package components

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// subscriptionChange is one subscribed topic the last check found new
// replies in, and how many.
type subscriptionChange struct {
	topicID int
	title   string
	added   int
}

// The subscription check defaults to half an hour; five minutes is the
// shortest interval it offers, so five topics cost at most 60 requests an
// hour.
const (
	defaultSubscriptionPollInterval = 1800
	minSubscriptionPollInterval     = 300
	maxSubscriptionPollInterval     = 3600
)

// subscriptionPollOptions are the intervals the settings offer, in seconds.
var subscriptionPollOptions = []int{300, 600, 900, 1800, 3600}

// loadSubscriptionPollInterval reads the saved interval, with the default
// and the supported range applied.
func loadSubscriptionPollInterval(settings *repo.Settings) int {
	seconds := defaultSubscriptionPollInterval
	if value, ok, err := settings.Get(repo.SubscriptionPollIntervalKey); err == nil && ok {
		if n, err := strconv.Atoi(value); err == nil {
			seconds = min(max(n, minSubscriptionPollInterval), maxSubscriptionPollInterval)
		}
	}
	return seconds
}

// subscriptionPollInterval returns the applied interval.
func (v *View) subscriptionPollInterval() int {
	v.subMu.Lock()
	defer v.subMu.Unlock()
	return v.subPollSeconds
}

// wakeSubscriptionPoll lets the loop pick up a new subscription or interval
// at once.
func (v *View) wakeSubscriptionPoll() {
	if v.subWake == nil {
		return
	}
	select {
	case v.subWake <- struct{}{}:
	default:
	}
}

// pollSubscriptions checks the subscribed topics now and then for as long as
// the app runs. With no subscriptions it waits for one instead of waking on
// an interval, so an empty list costs nothing.
func (v *View) pollSubscriptions() {
	for {
		count, err := v.SubscriptionsRepo.Count()
		if err == nil && count == 0 {
			<-v.subWake
			continue
		}

		v.checkSubscriptions()

		timer := time.NewTimer(time.Duration(v.subscriptionPollInterval()) * time.Second)
		select {
		case <-timer.C:
		case <-v.subWake:
			timer.Stop()
		}
	}
}

// checkSubscriptions reads every subscribed topic once. The topic's reply
// count alone tells whether replies arrived; the store adds one notification
// batch per change and ignores the same count again, so a repeated poll
// cannot duplicate a notification. The topic reads run together, up to the
// number of allowed subscriptions, so five topics take about one request's
// wait; the store writes still run in order afterwards on one transaction at
// a time.
func (v *View) checkSubscriptions() {
	subs, err := v.SubscriptionsRepo.List()
	if err != nil || len(subs) == 0 {
		return
	}

	type checkRead struct {
		topic *api.TopicInfo
		err   error
	}
	reads := make([]checkRead, len(subs))
	topics := api.NewTopic(v._client)
	var wg sync.WaitGroup
	for i, sub := range subs {
		wg.Add(1)
		go func(i int, topicID int) {
			defer wg.Done()
			topic, err := topics.Get(topicID)
			reads[i] = checkRead{topic: topic, err: err}
		}(i, sub.TopicID)
	}
	wg.Wait()

	var changes []subscriptionChange
	checked := false
	for i, sub := range subs {
		read := reads[i]
		if read.err != nil || read.topic == nil {
			// Leave the last successful check time in place so the page does
			// not claim a failed read was checked just now.
			continue
		}
		topic := read.topic
		newReplies, err := v.SubscriptionsRepo.ApplyCheck(
			sub.TopicID, topic.Title, topic.Replies, topic.LastReplyBy)
		if err != nil {
			continue
		}
		checked = true
		if newReplies > 0 {
			changes = append(changes, subscriptionChange{
				topicID: sub.TopicID,
				title:   subscriptionTopicName(sub.TopicID, topic.Title),
				added:   newReplies,
			})
		}
	}

	// The subscribe page shows each topic's last check and reply count, so
	// refresh it even when the check added no notification.
	if checked {
		v.invalidateSubscriptionCache()
		v.invalidate()
	}
	if len(changes) > 0 {
		invalidateTopicWindow()
		invalidateSubscriptionWindow()
		if subscriptionWindowOpen() {
			// The notification list is open and refreshes itself, so the
			// new batches are already on screen: mark them read instead of
			// leaving an unread badge for rows the member can see.
			_ = v.SubscriptionsRepo.MarkNotificationsRead()
			v.invalidateSubscriptionCache()
			v.invalidate()
		} else {
			showSubscriptionPopup(v, changes)
		}
	}
}

// subscribeTopic adds a topic, with the reply count it shows now as the
// baseline, and lets the loop run at once.
func (v *View) subscribeTopic(topicID int, title string, replies int) error {
	if err := v.SubscriptionsRepo.Add(topicID, title, replies); err != nil {
		return err
	}
	v.invalidateSubscriptionCache()
	v.wakeSubscriptionPoll()
	v.invalidate()
	invalidateTopicWindow()
	invalidateSubscriptionWindow()
	return nil
}

// unsubscribeTopic drops a topic and the notifications it made.
func (v *View) unsubscribeTopic(topicID int) error {
	if err := v.SubscriptionsRepo.Remove(topicID); err != nil {
		return err
	}
	v.invalidateSubscriptionCache()
	v.invalidate()
	invalidateTopicWindow()
	invalidateSubscriptionWindow()
	return nil
}

// applySubscriptionPollInterval clamps and saves the check interval, and
// restarts the loop's wait with it.
func (v *View) applySubscriptionPollInterval(seconds int) {
	seconds = min(max(seconds, minSubscriptionPollInterval), maxSubscriptionPollInterval)

	if err := v.SettingsRepo.Set(repo.SubscriptionPollIntervalKey,
		strconv.Itoa(seconds)); err != nil {
		v.ShowToast("保存订阅查询间隔失败")
		return
	}

	v.subMu.Lock()
	v.subPollSeconds = seconds
	v.subMu.Unlock()
	v.wakeSubscriptionPoll()
	v.ShowToast("订阅查询间隔已更新")
	v.invalidate()
}

// subscriptionIntervalLabel names an interval in minutes or hours.
func subscriptionIntervalLabel(seconds int) string {
	switch {
	case seconds >= 3600 && seconds%3600 == 0:
		return strconv.Itoa(seconds/3600) + " 小时"
	case seconds%60 == 0:
		return strconv.Itoa(seconds/60) + " 分钟"
	}
	return strconv.Itoa(seconds) + " 秒"
}

// subscriptionSettingRow edits the subscription check interval and shows how
// many topics are followed.
func (v *View) subscriptionSettingRow(c *ui.Context) {
	t := c.Theme()
	interval := v.subscriptionPollInterval()
	subs, _ := v.subscriptionSnapshot()
	count := len(subs)

	ui.Column(c).FillWidth().
		Padding(12, 14).
		Radius(8).
		Background(t.Surface).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "主题订阅").FontSize(13).
					FontWeight(600).TextColor(t.Text)
				ui.Box(c).Padding(1, 8).Radius(999).
					Background(t.Accent.Alpha(0.12)).
					Children(func() {
						ui.Text(c, fmt.Sprintf("已订阅 %d/%d", count, repo.MaxSubscriptions)).
							FontSize(10).TextColor(t.Accent)
					})
				ui.Spacer(c)
				ui.Text(c, "新回复汇总到订阅通知").
					FontSize(11).TextColor(t.TextMuted)
			})

			ui.Text(c, "应用需保持运行；按所选间隔依次检查每个订阅的主题。").
				FontSize(11).TextColor(t.TextMuted)

			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.2))

			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "查询间隔").FontSize(12).TextColor(t.TextMuted).Grow(1)
				ui.Text(c, "每 "+subscriptionIntervalLabel(interval)+"检查一次").
					FontSize(11).TextColor(t.TextMuted)
			})

			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				for _, option := range subscriptionPollOptions {
					v.subscriptionIntervalChip(c, option, interval)
				}
			})

			ui.Text(c, "默认 30 分钟，最小 5 分钟；最多订阅 5 个主题。").
				FontSize(11).TextColor(t.TextMuted)
		})
}

// subscriptionIntervalChip is one interval choice.
func (v *View) subscriptionIntervalChip(c *ui.Context, seconds, current int) {
	t := c.Theme()
	selected := seconds == current

	background, border := t.Background, t.Border.Alpha(0.4)
	textColor, weight := t.TextMuted, 400
	if selected {
		background, border = t.Accent.Alpha(0.12), t.Accent.Alpha(0.45)
		textColor, weight = t.Accent, 600
	}

	label := subscriptionIntervalLabel(seconds)
	ui.ButtonBase(c).Label("订阅查询间隔 "+label).
		Padding(5, 10).
		Radius(6).
		Background(background).
		Border(1, border).
		Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(weight).TextColor(textColor)
		}).
		OnClick(func() {
			v.applySubscriptionPollInterval(seconds)
		})
}

// subscriptionHeaderButton is the topic header's subscribe toggle, beside
// the open-in-browser button.
func (t *TopicWindow) subscriptionHeaderButton(c *ui.Context) {
	if t.owner == nil || t.topic == nil {
		return
	}
	th := c.Theme()
	subscribed := t.owner.subscriptionState(t.topic.ID)

	label := "订阅"
	icon := icons.Bookmark
	iconColor := th.TextMuted
	background := ui.Transparent
	if subscribed {
		label = "已订阅"
		icon = icons.BookmarkFilled
		iconColor = th.Accent
		background = th.Accent.Alpha(0.12)
	}

	button := ui.ButtonBase(c).Label("订阅主题").
		Size(32, 32).
		Radius(6).
		Center().
		Background(background).
		Cursor(ui.CursorPointer).
		Tooltip(label)
	if button.Hovered() {
		button.Background(th.SurfaceHover)
	}
	button.Children(func() {
		ui.Icon(c, icon).FontSize(15).TextColor(iconColor)
	}).
		OnClick(func() {
			if subscribed {
				if err := t.owner.unsubscribeTopic(t.topic.ID); err != nil {
					c.Toast("取消订阅失败")
					return
				}
				c.Toast("已取消订阅")
				return
			}

			err := t.owner.subscribeTopic(t.topic.ID, t.topic.Title, t.topic.Replies)
			switch {
			case errors.Is(err, repo.ErrSubscriptionLimit):
				c.Toast("最多只能订阅 5 个主题，请先取消一个")
			case err != nil:
				c.Toast("订阅失败")
			default:
				c.Toast("已订阅，新回复会出现在订阅通知")
			}
		})
}

// subscriptionsPanel is the sidebar's 订阅主题 page: every followed topic,
// its cancel action, and the entry to the notification list.
func (v *View) subscriptionsPanel(c *ui.Context) {
	t := c.Theme()
	subs, unread := v.subscriptionSnapshot()
	interval := v.subscriptionPollInterval()

	ui.Column(c).FillWidth().FillHeight().Grow(1).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Children(func() {
			// The head keeps the card's inset; the list below spans the whole
			// card so its scrollbar can sit flush with the right edge.
			ui.Column(c).FillWidth().Padding(24, 24, 0, 24).Gap(14).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "订阅主题").FontSize(20).FontWeight(700).TextColor(t.Text)
					ui.Box(c).Padding(1, 8).Radius(999).
						Background(t.Accent.Alpha(0.12)).
						Children(func() {
							ui.Text(c, fmt.Sprintf("%d/%d", len(subs), repo.MaxSubscriptions)).
								FontSize(10).TextColor(t.Accent)
						})
					ui.Spacer(c)
					ui.Text(c, "每 "+subscriptionIntervalLabel(interval)+"检查一次").
						FontSize(11).TextColor(t.TextMuted)

					label := "查看订阅通知"
					if unread > 0 {
						label = fmt.Sprintf("查看订阅通知（%d）", unread)
					}
					ui.ButtonBase(c).Label(label).
						Padding(5, 10).
						Radius(6).
						Background(t.Background).
						Border(1, t.Border.Alpha(0.4)).
						Children(func() {
							ui.Text(c, label).FontSize(11).TextColor(t.Text)
						}).
						OnClick(func() {
							OpenSubscriptionWindow(v)
						})
				})

				ui.Text(c, "在主题详情右上角点「订阅」关注新回复；应用需保持运行，最多 5 个。").
					FontSize(11).TextColor(t.TextMuted)

				ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25))
			})

			if len(subs) == 0 {
				ui.Column(c).FillWidth().Grow(1).Center().Gap(8).Children(func() {
					ui.Icon(c, icons.Bookmark).FontSize(28).TextColor(t.TextMuted)
					ui.Text(c, "还没有订阅主题").FontSize(13).TextColor(t.TextMuted)
					ui.Text(c, "打开任意主题，点右上角的「订阅」按钮。").
						FontSize(11).TextColor(t.TextMuted)
				})
				return
			}

			ui.Scroll(c).FillWidth().Grow(1).
				ScrollbarInsets(0, 0, 0, 0).
				Children(func() {
					ui.Column(c).FillWidth().Padding(12, 24, 24, 24).Gap(8).
						Children(func() {
							for _, sub := range subs {
								v.subscriptionPanelRow(c, sub, interval)
							}
						})
				})
		})
}

// subscriptionPanelRow shows one followed topic on the subscribe page.
func (v *View) subscriptionPanelRow(c *ui.Context, sub repo.Subscription, interval int) {
	t := c.Theme()
	title := sub.TopicTitle
	if title == "" {
		title = fmt.Sprintf("主题 #%d", sub.TopicID)
	}

	ui.Row(c).FillWidth().
		Padding(10, 8).
		Radius(8).
		Background(t.Surface).
		Gap(10).
		AlignItems(ui.Center).
		Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(13).FontWeight(600).
					TextColor(t.Text).MaxLines(1)

				meta := fmt.Sprintf("当前 %d 条回复 · 每 %s检查",
					sub.LastReplies, subscriptionIntervalLabel(interval))
				if sub.CheckedAt.Unix() > 0 {
					meta += " · 上次检查 " + timeAgo(sub.CheckedAt.Unix())
				}
				ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted)
			})

			v.subscriptionPanelButton(c, "打开", func() {
				OpenTopicWindow(v, api.TopicInfo{
					ID:    sub.TopicID,
					Title: sub.TopicTitle,
				})
			})
			v.subscriptionPanelButton(c, "取消订阅", func() {
				if err := v.unsubscribeTopic(sub.TopicID); err != nil {
					c.Toast("取消订阅失败")
					return
				}
				c.Toast("已取消订阅")
			})
		})
}

// subscriptionPanelButton is one small action of the subscribe page.
func (v *View) subscriptionPanelButton(c *ui.Context, label string, action func()) {
	t := c.Theme()
	ui.ButtonBase(c).Label(label).
		Padding(4, 8).
		Radius(6).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		}).
		OnClick(action)
}
