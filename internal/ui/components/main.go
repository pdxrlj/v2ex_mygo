package components

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"mygo_demo/internal/api"
	"mygo_demo/internal/autostart"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// searchNodes and searchTopics are the two things the search box searches.
const (
	searchNodes  = 0
	searchTopics = 1
)

// View is the state the interface shows, built again every frame.
type View struct {
	Win *mygo.Window

	ProxyURL string
	// ProxyInput is the draft the settings panel edits; ApplyProxy copies it
	// to ProxyURL and stores it.
	ProxyInput string

	// TokenInput is the draft the settings panel edits; ApplyToken copies it
	// to the API client and stores it.
	TokenInput string
	// TokenVisible shows the token input in plain text instead of dots.
	TokenVisible bool

	// AutoStart is the settings switch for starting with the system; the
	// system's startup entries are the source of truth and applyAutoStart
	// updates both.
	AutoStart bool

	// SidebarCollapsed is the member's manual choice to show the sidebar as
	// the narrow icon rail; a narrow window shows the rail regardless.
	SidebarCollapsed bool

	// What the search box searches: its nodes, or the topics of the whole
	// site. Each mode keeps its own text, so switching does not carry one
	// search into the other.
	SearchMode int
	Query      string
	// TopicQuery is the topic search text, and TopicSort the order its
	// results follow.
	TopicQuery string
	TopicSort  api.SearchSort
	// topicSearch holds the newest topic search, its rows and its state;
	// it guards itself, as a search lands on a background goroutine.
	topicSearch topicSearchState
	// searchMu guards searchTimer, which pauses typing before asking the
	// topic index.
	searchMu    sync.Mutex
	searchTimer *time.Timer
	// nodeNames maps node ids to names for the search rows, built from the
	// listing once it arrives; nodesMu guards it with the listing.
	nodeNames map[int]string

	Nav          string // nodes | favorites | profile | settings
	SelectedNode string
	Filter       int // 0 all, 1 favorites

	_client *api.Client
	// toastMu guards toastQueue, the messages ShowToast queues for the
	// next frame to show on its context.
	toastMu    sync.Mutex
	toastQueue []string

	// nodeLayout is the node list's saved arrangement: pinned nodes and the
	// custom order of the rest. PinListState and NormalListState are its two
	// lists, the pinned section and everything else.
	nodeLayout      nodeLayout
	PinListState    ui.ListState
	NormalListState ui.ListState

	// nodeRowsMu guards the cached node rows built for the current filter
	// and search query, so the list does not rebuild its maps and sort order
	// on every frame. The cache is invalidated when the listing, favorites
	// or pin/order layout changes.
	nodeRowsMu          sync.Mutex
	nodeRowsCache       nodeRows
	nodeRowsCacheValid  bool
	nodeRowsCacheFilter int
	nodeRowsCacheQuery  string

	FavoritesRepo *repo.Favorites
	SettingsRepo  *repo.Settings

	// favoriteMu guards favoriteNodes, the favorite names read from the
	// repository once per change. The node list asks for them every frame,
	// so a query per frame would be wasted work.
	favoriteMu    sync.Mutex
	favoriteNodes map[string]bool
	favoritesRead bool

	// SubscriptionsRepo holds the topics followed for new replies.
	SubscriptionsRepo *repo.Subscriptions

	// HistoryRepo holds the topics the member has visited.
	HistoryRepo *repo.History

	// historyCacheMu guards the cached history rows and their generation, so
	// the sidebar and history page do not read the table every frame.
	historyCacheMu sync.Mutex
	historyItems   []repo.HistoryTopic
	historyGen     int
	historyLoaded  bool
	// historySet is the topic-id set of historyItems, rebuilt once per
	// generation so topic rows check read state in O(1) per frame.
	historySet    map[int]struct{}
	historySetGen int
	// historyMatch caches the filtered history rows; the UI thread owns it.
	historyMatch historyMatchCache

	// subCacheMu guards the cached subscription list and unread count, so
	// the sidebar, subscriptions page and topic header do not query SQLite
	// every frame.
	subCacheMu     sync.Mutex
	subCacheItems  []repo.Subscription
	subCacheUnread int
	subCacheLoaded bool

	// historyPosters tracks which old visits have had their poster filled
	// in from the API. Visits recorded before avatars were stored start with
	// an empty avatar; the current page's missing ones are looked up in the
	// background when the history page draws. Each entry records its last
	// attempt so a failed lookup is retried after a cooldown instead of on
	// every redraw.
	historyPosterMu   sync.Mutex
	historyPosterSeen map[int]time.Time

	// hotTopics holds the site's hot topics, loaded when the "热议主题" page
	// first opens. hotMu guards it with the load state; hotEpoch drops a
	// result that arrives after a retry started a newer fetch.
	hotMu      sync.Mutex
	hotTopics  []api.TopicInfo
	hotLoading bool
	hotLoaded  bool
	hotErr     string
	hotEpoch   int

	// subPollSeconds is the applied subscription check interval, which subMu
	// guards; subWake wakes the loop when the interval changes or a topic is
	// subscribed, and subOnce starts it on the first frame.
	subMu          sync.Mutex
	subPollSeconds int
	subWake        chan struct{}
	subOnce        sync.Once

	Profile *api.Profile

	// User is the token owner's profile, filled by a background fetch so the
	// first frame does not wait for the network. userMu guards it and the
	// fetch state; userEpoch drops a result that arrives after the token
	// changed.
	userMu      sync.Mutex
	User        *api.ProfileResult
	userLoading bool
	userLoaded  bool
	userErr     string
	userEpoch   int

	// memberTopics holds the topics the account created, loaded when the
	// sidebar's "我的主题" page first opens. memberTopicsMu guards it with
	// the load state; memberTopicsEpoch drops a result that arrives after
	// the token changed.
	memberTopicsMu      sync.Mutex
	memberTopics        []api.TopicInfo
	memberTopicsLoading bool
	memberTopicsLoaded  bool
	memberTopicsErr     string
	// memberTopicsPage is the page the list shows; it is clamped to the
	// pages the batch has, so a refresh that shortens the list stays valid.
	memberTopicsPage  int
	memberTopicsEpoch int

	// historyPage is how many pages of browsing history are loaded, and
	// historyQuery filters the list by topic title. HistoryScroll tracks
	// the list so reaching its end can load the next page; historySized
	// marks that it has been laid out once, so the first frame does not
	// mistake a fresh scroll for a list too short to scroll.
	// historyLoadPending makes the frame after an append wait for layout
	// to measure the new rows before deciding whether to append another.
	historyPage        int
	historyQuery       string
	historySized       bool
	historyLoadPending bool
	HistoryScroll      ui.ScrollState

	// listWidth is the middle column's width in DIPs, which the divider
	// between it and the detail drags. listSplitDragging marks a drag in
	// progress, and listSplitSaved throttles the writes it makes.
	listWidth         float32
	listSplitDragging bool
	listSplitDirty    bool
	listSplitSaved    time.Time

	// pinnedHeight is the pinned node list's custom height in DIPs, moved
	// by the divider below the pinned section; zero sizes the section to
	// its rows up to pinnedMaxRows. The fields around it track the drag in
	// progress and throttle saving it, as listSplit's do.
	pinnedHeight        float32
	pinnedSplitDragging bool
	pinnedSplitDirty    bool
	pinnedSplitSaved    time.Time

	// invalidateMu guards invalidateTimer, which coalesces the redraws that
	// picture downloads request in bursts.
	invalidateMu    sync.Mutex
	invalidateTimer *time.Timer

	// NotifPollEnabled is the value the settings panel's switch edits; the
	// applied schedule the poll reads is below.
	NotifPollEnabled bool

	// notifPollEnabled and notifPollSeconds are the applied schedule, which
	// notifMu guards; the poll waits on notifWake while the schedule is off
	// or after each refresh.
	notifPollEnabled bool
	notifPollSeconds int
	notifWake        chan struct{}

	// webCookie is the decrypted V2EX web session, and the fields around it
	// hold what the settings card shows while the background requests run;
	// webMu guards them. webEpoch changes when the session is replaced or
	// dropped, so a request of the old session cannot write its result.
	webMu       sync.Mutex
	webCookie   string
	webBalance  string
	webBusy     bool
	webNotice   string
	webNoticeOK bool
	webEpoch    int
	// webDailyClaimed, webDailyDays and webDailyDate hold today's check-in
	// state as the site last reported it; webDailyKnown tells a successful
	// reading from one that has not happened yet.
	webDailyClaimed bool
	webDailyDays    int
	webDailyDate    string
	webDailyKnown   bool
	// webBalanceRequested marks that the balance was asked for once, so the
	// profile page does not retry it every frame.
	webBalanceRequested bool
	// webProxy is the proxy the background check-in uses, kept in step with
	// ProxyURL by the settings panel.
	webProxy string

	// AutoSignIn is the settings switch for the daily bonus check-in;
	// autoSignInOn is the same setting for the background loop, which
	// webMu guards.
	AutoSignIn   bool
	autoSignInOn bool
	// autoSignInFailDay, autoSignInFails and autoSignInRetryAt back off a
	// failing automatic daily check (detection or check-in), so a broken
	// page or session does not send a request on every check; webMu guards
	// them.
	autoSignInFailDay string
	autoSignInFails   int
	autoSignInRetryAt time.Time
	// webOnce starts the automatic check-in loop on the first frame.
	webOnce sync.Once

	// nodeTopics caches each node's topic list so the detail panel does not
	// refetch it every frame, and keeps the paging state per node.
	nodeTopics  map[string]*nodeTopicList
	TopicScroll ui.ScrollState

	// notifications is the newest page of the member's reminders, filled by
	// the background poll; notifMu guards it while the poll runs and the
	// frame draws it.
	notifMu       sync.Mutex
	notifications []api.Notification
	notifErr      string
	notifLoading  bool
	notifLoaded   bool

	// notifSeenID is the newest reminder id the member has read. It is saved
	// locally, so reminders newer than it count as unread across starts.
	// notifSeenSet tells a saved id from the first run: on the first run the
	// reminders already on the site count as read, not as a flood of unread.
	notifSeenID  int
	notifSeenSet bool
	// notifViewing is true while the messages page is the visible section,
	// so a poll that finishes while the member is reading it marks the new
	// reminders read instead of raising a badge for a page already on screen.
	notifViewing bool
	// notifOnce starts the poll on the first frame, and not again after.
	notifOnce sync.Once

	// allNodes caches the whole node listing, which backs the node list, its
	// search and the "全部" count. The fetch runs in the background so a
	// cold start draws the window before the listing arrives; nodesMu
	// guards the slice and its flags.
	nodesMu       sync.Mutex
	allNodes      []api.AllNodeInfo
	nodeSearch    map[string]string // lowercase title, name and alias per node
	nodesFetching bool
	nodesLoaded   bool
	nodesErr      string

	// AI is the settings card's OpenAI-compatible connection: AIBaseURL,
	// AIAPIKey and AIModel are the applied values the topic summary uses,
	// while the *Input fields and AIAPIKeyVisible are the card's draft.
	// AIModels caches the model list the endpoint last returned. aiMu guards
	// the background model fetch and the outcome waiting for the UI thread
	// to apply; aiEpoch drops an outcome of a superseded fetch.
	AIBaseURL       string
	AIBaseURLInput  string
	AIAPIKey        string
	AIAPIKeyInput   string
	AIAPIKeyVisible bool
	AIModel         string
	AIModelInput    string
	AIModels        []string
	// aiModelPickerOpen controls the model picker dialog opened from the AI
	// card, and aiModelFilter is its search draft; both belong to the UI
	// thread.
	aiModelPickerOpen bool
	aiModelFilter     string
	aiMu              sync.Mutex
	aiBusy            bool
	aiNotice          string
	aiNoticeOK        bool
	aiEpoch           int
	aiCancel          func()
	aiPending         *aiFetchOutcome

	// upd is the settings page's "software update" state, which updMu
	// guards: checks and installs finish on background goroutines. updOnce
	// starts the automatic check on the first frame.
	updMu   sync.Mutex
	upd     updateState
	updOnce sync.Once
}

// nodeTopicList is one node's topic list and how much of it has loaded.
type nodeTopicList struct {
	// mu guards what a background fetch fills while the detail draws: the
	// topics, their posters, the paging state and the loading flags.
	mu      sync.Mutex
	topics  []api.TopicInfo
	authors map[int]*api.MemberInfo // topic id -> poster, from the node page
	page    int
	pages   int
	loading bool
	loadErr string

	// loaded marks that the first fetch started, so it is not started twice;
	// requested does the same for a load-more fetch. Both belong to the UI
	// thread.
	loaded    bool
	requested bool

	// generation invalidates an in-flight page when the list is refreshed,
	// so an older page cannot append its topics to the new list.
	generation int
}

// snapshot returns what the detail draws, so the background fetch can
// replace the slices and map without racing the frame. Published slices and
// maps are never mutated afterwards: a fetch builds replacements and swaps
// them in under mu.
func (l *nodeTopicList) snapshot() ([]api.TopicInfo, map[int]*api.MemberInfo, bool, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.topics, l.authors, l.loading, l.loadErr
}

func NewView(client *api.Client, proxyURL string) *View {
	conn, err := database.Init()
	if err != nil {
		panic(err)
	}
	favoritesRepo := repo.NewFavorites(conn)
	settingsRepo := repo.NewSettings(conn)
	subscriptionsRepo := repo.NewSubscriptions(conn)
	historyRepo := repo.NewHistory(conn)
	layout := loadNodeLayout(settingsRepo)
	notifSeen, notifSeenSet := loadNotificationsSeen(settingsRepo)
	pollEnabled, pollSeconds := loadNotificationPollSettings(settingsRepo)
	webCookie, autoSignIn := loadWebSettings(settingsRepo)
	webStatus := loadWebStatus(settingsRepo)
	aiCfg := loadAISettings(settingsRepo)
	subPollSeconds := loadSubscriptionPollInterval(settingsRepo)
	autoStart, _ := autostart.Enabled()
	sidebarCollapsed := false
	if value, ok, err := settingsRepo.Get(repo.SidebarCollapsedKey); err == nil && ok {
		sidebarCollapsed = value == "1"
	}

	return &View{
		_client:           client,
		Nav:               "nodes",
		SelectedNode:      "",
		FavoritesRepo:     favoritesRepo,
		SettingsRepo:      settingsRepo,
		SubscriptionsRepo: subscriptionsRepo,
		HistoryRepo:       historyRepo,
		Profile:           api.NewProfile(client),
		ProxyURL:          proxyURL,
		ProxyInput:        proxyURL,
		TokenInput:        client.Key,
		AutoStart:         autoStart,
		SidebarCollapsed:  sidebarCollapsed,
		TopicSort:         api.SearchByRelevance,
		AIBaseURL:         aiCfg.baseURL,
		AIBaseURLInput:    aiCfg.baseURL,
		AIAPIKey:          aiCfg.apiKey,
		AIAPIKeyInput:     aiCfg.apiKey,
		AIModel:           aiCfg.model,
		AIModelInput:      aiCfg.model,
		AIModels:          aiCfg.models,
		nodeLayout:        layout,
		listWidth:         loadListWidth(settingsRepo),
		pinnedHeight:      loadPinnedHeight(settingsRepo),
		notifSeenID:       notifSeen,
		notifSeenSet:      notifSeenSet,
		NotifPollEnabled:  pollEnabled,
		notifPollEnabled:  pollEnabled,
		notifPollSeconds:  pollSeconds,
		notifWake:         make(chan struct{}, 1),
		webCookie:         webCookie,
		webBalance:        webStatus.Balance,
		webDailyDate:      webStatus.Date,
		webDailyKnown:     webStatus.Date != "",
		webDailyClaimed:   webStatus.Claimed,
		webDailyDays:      webStatus.Days,
		AutoSignIn:        autoSignIn,
		autoSignInOn:      autoSignIn,
		webProxy:          proxyURL,
		subPollSeconds:    subPollSeconds,
		subWake:           make(chan struct{}, 1),
	}
}

// Draw builds the whole window: a header across it, then the sidebar, the
// node list and the detail, side by side.
func (v *View) Draw(c *ui.Context) {
	useAppTheme(c)
	v.applyAIFetchOutcome()

	// ShowToast runs while a build is in progress or from background
	// work, when there is no context to queue on; show what it queued
	// on this frame's context.
	v.toastMu.Lock()
	toasts := v.toastQueue
	v.toastQueue = nil
	v.toastMu.Unlock()
	for _, msg := range toasts {
		c.Toast(msg)
	}

	v.notifOnce.Do(func() { go v.pollNotifications() })
	v.webOnce.Do(func() { go v.autoSignInLoop() })
	v.subOnce.Do(func() { go v.pollSubscriptions() })
	// Ask GitHub for a newer version once at launch, so a user who never
	// opens the settings page is still told; the check stays quiet when the
	// app is up to date or the network is down.
	v.updOnce.Do(func() { v.checkForUpdate(true) })
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).Children(func() {
		v.NavComments(c)

		// A hairline separates the header from what it heads, just enough to
		// read as one edge.
		ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.2))

		winW, _ := c.Size()
		v.listWidth = clampListWidth(v.listWidth, winW)

		var list ui.Element
		ui.Row(c).FillWidth().Grow(1).AlignItems(ui.Stretch).Children(func() {
			v.NavSidebar(c)
			list = v.NodeList(c)
			v.Detail(c)
		})

		// The grip goes over the columns, so it paints after them, and it
		// hangs off the list column's own edge.
		v.listSplitGrip(c, list)

		// The loading bar goes over the header, so it paints last.
		v.navLoadBar(c)
	})

	// Dialogs paint over the whole window, after its content.
	v.aiModelPickerModal(c)
}

// CurrentTheme returns the icon of the appearance the app is not in, as the
// theme button shows it.
func (v *View) CurrentTheme() *ui.SVG {
	return icons.Theme(mygo.Theme.IsDark())
}

func (v *View) invalidate() {
	if v.Win != nil {
		v.Win.Invalidate()
	}
}

// invalidateSoon asks for a redraw at most every 75ms. Picture downloads
// finish in bursts, and redrawing once per picture would waste frames while
// the user is not interacting.
func (v *View) invalidateSoon() {
	v.invalidateMu.Lock()
	if v.invalidateTimer != nil {
		v.invalidateMu.Unlock()
		return
	}
	v.invalidateTimer = time.AfterFunc(75*time.Millisecond, func() {
		v.invalidateMu.Lock()
		v.invalidateTimer = nil
		v.invalidateMu.Unlock()
		v.invalidate()
	})
	v.invalidateMu.Unlock()
}

func (v *View) navTitle() string {
	switch v.Nav {
	case "nodes":
		return "热门主题"
	case "favorites":
		return "收藏节点"
	case "profile":
		return "我的资料"
	case "my-topics":
		return "我的主题"
	case "hot":
		return "热议主题"
	case "history":
		return "浏览记录"
	case "settings":
		return "系统设置"
	case "messages":
		return "消息通知"
	case "subscriptions":
		return "订阅主题"
	}
	return "热门主题"
}

// selectedNode returns the node the detail panel shows. The selected node
// may come from a search or the favorites list, so it is looked up in the
// whole listing.
func (v *View) selectedNode() api.AllNodeInfo {
	var selected api.AllNodeInfo
	found := false

	if v.SelectedNode != "" {
		for _, n := range v.everyNode() {
			if n.Name == v.SelectedNode {
				selected, found = n, true
				break
			}
		}
	}
	if !found {
		// Nothing chosen yet: show the first row of the list, pinned first.
		rows := v.nodeRowsFor()
		if len(rows.pinned) > 0 {
			selected = rows.pinned[0]
		} else if len(rows.normal) > 0 {
			selected = rows.normal[0]
		}
	}

	selected.IsFavorite = v.isFavorite(selected.Name)
	return selected
}

// favoritesCount returns how many nodes the user has favorited.
func (v *View) favoritesCount() int {
	return len(v.favoriteNodeNames())
}

// favoriteNodeNames returns the favorite node names, reading them from the
// repository on the first call and after a change. The returned map is shared
// and must only be read.
func (v *View) favoriteNodeNames() map[string]bool {
	v.favoriteMu.Lock()
	defer v.favoriteMu.Unlock()

	if !v.favoritesRead {
		favorites, err := v.FavoritesRepo.Favorites()
		if err != nil {
			return nil
		}
		v.favoriteNodes = make(map[string]bool, len(favorites))
		for _, favorite := range favorites {
			v.favoriteNodes[favorite.NodeName] = true
		}
		v.favoritesRead = true
	}
	return v.favoriteNodes
}

// invalidateFavorites drops the cached favorite names, so the next frame reads
// the table again after a favorite changed.
func (v *View) invalidateFavorites() {
	v.favoriteMu.Lock()
	v.favoritesRead = false
	v.favoriteNodes = nil
	v.favoriteMu.Unlock()
	v.invalidateNodeRows()
}

// isFavorite reports whether name is a favorite node.
func (v *View) isFavorite(name string) bool {
	return v.favoriteNodeNames()[name]
}

// everyNode returns the whole node listing, starting its background fetch on
// the first call. The listing is empty until the fetch finishes, so the window
// can draw at once on a cold start; nodesLoading and nodesError tell why it is
// empty.
func (v *View) everyNode() []api.AllNodeInfo {
	v.nodesMu.Lock()
	defer v.nodesMu.Unlock()

	if !v.nodesLoaded && !v.nodesFetching {
		v.nodesFetching = true
		go v.fetchAllNodes()
	}
	return v.allNodes
}

// nodeListSnapshot returns the node listing and its precomputed lowercase
// search text, starting the background fetch on the first call. Both are
// replaced together under nodesMu, so callers read them without extra locks.
func (v *View) nodeListSnapshot() ([]api.AllNodeInfo, map[string]string) {
	v.nodesMu.Lock()
	defer v.nodesMu.Unlock()

	if !v.nodesLoaded && !v.nodesFetching {
		v.nodesFetching = true
		go v.fetchAllNodes()
	}
	return v.allNodes, v.nodeSearch
}

// nodeSearchText builds the lowercase search haystack for one node.
func nodeSearchText(n api.AllNodeInfo) string {
	return strings.ToLower(n.Title + " " + n.Name + " " + n.TitleAlternative)
}

// invalidateNodeRows drops the cached node rows so the next frame rebuilds
// them for the current listing, favorites and pin/order layout.
func (v *View) invalidateNodeRows() {
	v.nodeRowsMu.Lock()
	v.nodeRowsCacheValid = false
	v.nodeRowsMu.Unlock()
}

// fetchAllNodes reads the listing off the UI thread and puts it in hot order.
func (v *View) fetchAllNodes() {
	nodes, err := api.NewAllNode(v._client).Get()
	if err == nil {
		sort.SliceStable(nodes, func(i, j int) bool {
			if nodes[i].Topics != nodes[j].Topics {
				return nodes[i].Topics > nodes[j].Topics
			}
			return nodes[i].Stars > nodes[j].Stars
		})
	}

	v.nodesMu.Lock()
	v.nodesFetching = false
	v.nodesLoaded = true
	v.nodeNames = nil
	v.nodeSearch = nil
	if err != nil {
		v.nodesErr = "加载节点列表失败"
	} else {
		v.allNodes = nodes
		v.nodeSearch = make(map[string]string, len(nodes))
		for _, n := range nodes {
			v.nodeSearch[n.Name] = nodeSearchText(n)
		}
		v.nodesErr = ""
	}
	v.nodesMu.Unlock()
	v.invalidateNodeRows()
	v.invalidate()
}

// nodesLoading reports whether the whole node listing is still on its way.
func (v *View) nodesLoading() bool {
	v.nodesMu.Lock()
	defer v.nodesMu.Unlock()
	return !v.nodesLoaded
}

// nodesError returns what went wrong with the node listing, if anything.
func (v *View) nodesError() string {
	v.nodesMu.Lock()
	defer v.nodesMu.Unlock()
	return v.nodesErr
}

// retryNodes drops a failed listing and asks for it again.
func (v *View) retryNodes() {
	v.nodesMu.Lock()
	v.nodesLoaded = false
	v.nodesFetching = false
	v.allNodes = nil
	v.nodeNames = nil
	v.nodeSearch = nil
	v.nodesErr = ""
	v.nodesMu.Unlock()
	v.invalidateNodeRows()
	v.everyNode()
	v.invalidate()
}

// nodeTotal returns how many nodes the whole listing holds.
func (v *View) nodeTotal() int {
	return len(v.everyNode())
}

// loadUser returns the token owner's profile, starting its background fetch
// on the first call. A nil result means the profile is still loading or its
// fetch failed; userStatus tells the two apart.
func (v *View) loadUser() *api.ProfileResult {
	v.startUserFetch()
	v.userMu.Lock()
	defer v.userMu.Unlock()
	return v.User
}

// userStatus returns the profile with the state of its fetch, so the profile
// page can show loading and failure differently.
func (v *View) userStatus() (*api.ProfileResult, bool, string) {
	v.startUserFetch()
	v.userMu.Lock()
	defer v.userMu.Unlock()
	return v.User, v.userLoading, v.userErr
}

// startUserFetch fetches the profile once, in the background, so the frame
// that draws the header does not wait for the network.
func (v *View) startUserFetch() {
	v.userMu.Lock()
	if v.userLoaded || v.userLoading {
		v.userMu.Unlock()
		return
	}
	v.userLoading = true
	epoch := v.userEpoch
	profile := v.Profile
	v.userMu.Unlock()

	if profile == nil {
		profile = api.NewProfile(v._client)
		v.userMu.Lock()
		v.Profile = profile
		v.userMu.Unlock()
	}

	go func() {
		user, err := profile.Get()

		v.userMu.Lock()
		if epoch != v.userEpoch {
			// The token changed while this request ran; drop its result.
			v.userMu.Unlock()
			return
		}
		v.userLoading = false
		v.userLoaded = true
		if err != nil {
			v.userErr = "获取账号资料失败"
		} else {
			v.User = user
			v.userErr = ""
		}
		v.userMu.Unlock()

		if err != nil {
			v.ShowToast("获取用户信息失败")
		}
		v.invalidate()
	}()
}

// retryUser drops a failed profile fetch and tries again.
func (v *View) retryUser() {
	v.userMu.Lock()
	if v.userLoading {
		v.userMu.Unlock()
		return
	}
	v.userLoaded = false
	v.userErr = ""
	v.userMu.Unlock()
	v.startUserFetch()
	v.invalidate()
}

// resetUser drops the cached profile and starts a fetch for the new token.
func (v *View) resetUser() {
	v.userMu.Lock()
	v.User = nil
	v.userLoaded = false
	v.userLoading = false
	v.userErr = ""
	v.userEpoch++
	v.userMu.Unlock()
	v.resetMemberTopics()
	v.startUserFetch()
}

// hotStatus returns the site's hot topics with the state of their fetch,
// starting it on the first call after the page opened.
func (v *View) hotStatus() ([]api.TopicInfo, bool, string) {
	v.startHotFetch()
	v.hotMu.Lock()
	defer v.hotMu.Unlock()
	return v.hotTopics, v.hotLoading, v.hotErr
}

// hotBusy starts the hot topics loading, as opening the page does, and
// reports whether they are still on their way.
func (v *View) hotBusy() bool {
	v.startHotFetch()
	v.hotMu.Lock()
	defer v.hotMu.Unlock()
	return v.hotLoading
}

// startHotFetch asks the legacy API for the hot topics once, in the
// background, so opening the page does not wait for the network.
func (v *View) startHotFetch() {
	v.hotMu.Lock()
	if v.hotLoaded || v.hotLoading {
		v.hotMu.Unlock()
		return
	}
	v.hotLoading = true
	epoch := v.hotEpoch
	v.hotMu.Unlock()

	topic := api.NewTopic(v._client)
	go func() {
		topics, err := topic.Hot()

		v.hotMu.Lock()
		if epoch != v.hotEpoch {
			v.hotMu.Unlock()
			return
		}
		v.hotLoading = false
		v.hotLoaded = true
		if err != nil {
			v.hotErr = "获取热议主题失败"
		} else {
			v.hotTopics = topics
			v.hotErr = ""
		}
		v.hotMu.Unlock()

		v.invalidate()
	}()
}

// retryHot drops the cached hot topics and fetches them again.
func (v *View) retryHot() {
	v.hotMu.Lock()
	v.hotLoaded = false
	v.hotLoading = false
	v.hotErr = ""
	v.hotTopics = nil
	v.hotEpoch++
	v.hotMu.Unlock()
	v.startHotFetch()
}

// historyPosterRetry is how long a failed poster lookup waits before it is
// tried again, so an offline start does not permanently strand an old visit
// on its placeholder icon and does not hammer the API on every redraw.
const historyPosterRetry = 30 * time.Second

// fillHistoryPosters looks up the poster of old visits that were saved before
// avatars were stored. It is called with the rows on screen, so a page of
// visits costs at most a page of lookups instead of the whole history, and it
// runs them in the background while the page draws instantly.
func (v *View) fillHistoryPosters(items []repo.HistoryTopic) {
	if v.HistoryRepo == nil || v._client == nil || len(items) == 0 {
		return
	}

	now := time.Now()
	var missing []int
	v.historyPosterMu.Lock()
	if v.historyPosterSeen == nil {
		v.historyPosterSeen = map[int]time.Time{}
	}
	for _, item := range items {
		if item.AvatarURL != "" {
			continue
		}
		if last, ok := v.historyPosterSeen[item.TopicID]; ok && now.Sub(last) < historyPosterRetry {
			continue
		}
		v.historyPosterSeen[item.TopicID] = now
		missing = append(missing, item.TopicID)
	}
	v.historyPosterMu.Unlock()

	if len(missing) == 0 {
		return
	}

	topic := api.NewTopic(v._client)
	go func() {
		for _, id := range missing {
			snap, err := topic.Get(id)
			if err != nil || snap == nil || snap.Member == nil {
				continue
			}
			avatar := snap.Member.AvatarURL()
			if avatar == "" {
				continue
			}
			if err := v.HistoryRepo.UpdatePoster(id, avatar, snap.Member.Username); err != nil {
				continue
			}
			v.invalidateHistoryCache()
			v.historyPosterMu.Lock()
			delete(v.historyPosterSeen, id)
			v.historyPosterMu.Unlock()
			// Refresh as each avatar lands, debounced, so the list fills in
			// progressively rather than after the whole batch.
			v.invalidateSoon()
		}
	}()
}

// memberTopicsStatus returns the topics the account created with the state
// of their fetch, starting it on the first call after the page opened.
func (v *View) memberTopicsStatus() ([]api.TopicInfo, bool, string) {
	v.startMemberTopicsFetch()
	v.memberTopicsMu.Lock()
	defer v.memberTopicsMu.Unlock()
	return v.memberTopics, v.memberTopicsLoading, v.memberTopicsErr
}

// memberTopicsBusy starts the account's topics loading, as opening the page
// does, and reports whether they are still on their way.
func (v *View) memberTopicsBusy() bool {
	v.startMemberTopicsFetch()
	v.memberTopicsMu.Lock()
	defer v.memberTopicsMu.Unlock()
	return v.memberTopicsLoading
}

// startMemberTopicsFetch asks the legacy API for the account's topics once,
// in the background, so opening the page does not wait for the network.
func (v *View) startMemberTopicsFetch() {
	v.userMu.Lock()
	user := v.User
	v.userMu.Unlock()
	if user == nil || user.Username == "" {
		return
	}

	v.memberTopicsMu.Lock()
	if v.memberTopicsLoaded || v.memberTopicsLoading {
		v.memberTopicsMu.Unlock()
		return
	}
	v.memberTopicsLoading = true
	epoch := v.memberTopicsEpoch
	v.memberTopicsMu.Unlock()

	topic := api.NewTopic(v._client)
	username := user.Username
	go func() {
		topics, err := topic.ByMember(username)

		v.memberTopicsMu.Lock()
		if epoch != v.memberTopicsEpoch {
			// The account changed while this request ran; drop its result.
			v.memberTopicsMu.Unlock()
			return
		}
		v.memberTopicsLoading = false
		v.memberTopicsLoaded = true
		if err != nil {
			v.memberTopicsErr = "获取我的主题失败"
		} else {
			v.memberTopics = topics
			v.memberTopicsErr = ""
		}
		v.memberTopicsMu.Unlock()

		v.invalidate()
	}()
}

// retryMemberTopics drops a failed fetch and tries again.
func (v *View) retryMemberTopics() {
	v.memberTopicsMu.Lock()
	if v.memberTopicsLoading {
		v.memberTopicsMu.Unlock()
		return
	}
	v.memberTopicsLoaded = false
	v.memberTopicsErr = ""
	v.memberTopicsMu.Unlock()

	v.startMemberTopicsFetch()
	v.invalidate()
}

// resetMemberTopics closes and clears the list, as a new token's topics have
// nothing in common with the old account's.
func (v *View) resetMemberTopics() {
	v.memberTopicsMu.Lock()
	v.memberTopics = nil
	v.memberTopicsLoading = false
	v.memberTopicsLoaded = false
	v.memberTopicsErr = ""
	v.memberTopicsPage = 1
	v.memberTopicsEpoch++
	v.memberTopicsMu.Unlock()
}

// nodeTopicList returns the cached list for nodeName, fetching its first
// page and that page's posters on the first call. Later frames read the
// cache.
func (v *View) nodeTopicList(nodeName string) *nodeTopicList {
	if nodeName == "" {
		return &nodeTopicList{}
	}

	if v.nodeTopics == nil {
		v.nodeTopics = map[string]*nodeTopicList{}
	}
	list, ok := v.nodeTopics[nodeName]
	if !ok {
		list = &nodeTopicList{}
		v.nodeTopics[nodeName] = list
	}

	if !list.loaded {
		list.loaded = true
		list.mu.Lock()
		list.loading = true
		gen := list.generation
		list.mu.Unlock()
		go v.fetchNodeTopics(nodeName, list, 1, gen)
	}
	return list
}

// busy reports whether a page of this list is on its way, which the
// window's loading bar shows.
func (l *nodeTopicList) busy() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.loading
}

// refreshNodeTopics drops the cached topic list of nodeName and fetches its
// first page again, so the detail shows the network's copy instead of the
// cached one.
func (v *View) refreshNodeTopics(nodeName string) {
	if nodeName == "" {
		return
	}
	if v.nodeTopics == nil {
		v.nodeTopics = map[string]*nodeTopicList{}
	}
	list, ok := v.nodeTopics[nodeName]
	if !ok {
		list = &nodeTopicList{}
		v.nodeTopics[nodeName] = list
	}

	list.loaded = true
	list.requested = false
	list.mu.Lock()
	list.topics = nil
	list.authors = nil
	list.page = 0
	list.pages = 0
	list.loadErr = ""
	list.loading = true
	list.generation++
	gen := list.generation
	list.mu.Unlock()

	// The refreshed list starts from the top, as a new node's list does.
	v.TopicScroll.X, v.TopicScroll.Y = 0, 0
	go v.fetchNodeTopics(nodeName, list, 1, gen)
	v.invalidate()
}

// fetchNodeTopics loads one page into list in the background, replacing it
// on page 1 and appending after. The page's posters come along with it. The
// frame draws a loading state until the fetch redraws the window, so a slow
// request never stalls the interface.
func (v *View) fetchNodeTopics(nodeName string, list *nodeTopicList, page, gen int) {
	topics, pagination, err := api.NewNode(v._client).Topics(nodeName, page)
	if err != nil {
		list.mu.Lock()
		if gen == list.generation {
			list.loading = false
			list.loadErr = "获取节点主题失败"
		}
		list.mu.Unlock()
		v.invalidate()
		return
	}

	// A failed poster read is not fatal: those rows fall back to the topic
	// icon.
	posters, _ := api.NewTopic(v._client).NodePagePosters(nodeName, page)

	list.mu.Lock()
	if gen != list.generation {
		// The list was refreshed while this page loaded; the refresh owns
		// the list now and this older page must not append to it.
		list.mu.Unlock()
		return
	}
	list.loadErr = ""
	if page == 1 {
		list.topics = appendUniqueTopics(nil, topics)
	} else {
		list.topics = appendUniqueTopics(list.topics, topics)
	}
	list.page = page
	list.pages = pagination.Pages
	if len(posters) > 0 {
		next := make(map[int]*api.MemberInfo, len(list.authors)+len(posters))
		for id, member := range list.authors {
			next[id] = member
		}
		for id, member := range posters {
			next[id] = member
		}
		list.authors = next
	}
	list.loading = false
	list.mu.Unlock()

	v.invalidate()
}

// appendUniqueTopics appends the topics of page whose ids are not in list
// yet. V2EX pages by offset, so a topic posted while the reader scrolls can
// move from the end of one page to the start of the next and otherwise
// appear twice.
func appendUniqueTopics(list []api.TopicInfo, page []api.TopicInfo) []api.TopicInfo {
	if len(page) == 0 {
		return list
	}
	seen := make(map[int]struct{}, len(list)+len(page))
	for _, topic := range list {
		seen[topic.ID] = struct{}{}
	}
	for _, topic := range page {
		if _, ok := seen[topic.ID]; ok {
			continue
		}
		seen[topic.ID] = struct{}{}
		list = append(list, topic)
	}
	return list
}

// maybeLoadMoreTopics appends the next page when the detail's topic list
// reaches its end. The guard clears once the list is no longer at the end,
// so one arrival loads one page; the page itself is fetched in the
// background.
func (v *View) maybeLoadMoreTopics(nodeName string) {
	list := v.nodeTopics[nodeName]
	if list == nil || !list.loaded {
		return
	}

	if v.TopicScroll.MaxY <= 0 || v.TopicScroll.Y < v.TopicScroll.MaxY {
		list.requested = false
		return
	}

	list.mu.Lock()
	if list.requested || list.loading || list.page >= list.pages {
		list.mu.Unlock()
		return
	}
	page := list.page + 1
	gen := list.generation
	list.loading = true
	list.mu.Unlock()

	list.requested = true
	go v.fetchNodeTopics(nodeName, list, page, gen)
}

// fadeDivider paints a border that is transparent at both ends and takes
// the theme's border color in the middle, so vertical separators fade out
// instead of running edge to edge.
func fadeDivider(t *ui.Theme) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: t.Border.Alpha(0), At: 0},
			{Color: t.Border.Alpha(0.25), At: 0.5},
			{Color: t.Border.Alpha(0), At: 1},
		},
	}
}

func formatNumber(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}
