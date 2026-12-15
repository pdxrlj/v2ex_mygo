// update.go —— 检查更新与安装新版本
//
// 两条路，按构建形态分：
//   - 打包版（mygo build 出的 exe）：走 mygo 的签名更新链路，能查、能下载、
//     能替换自身并在重启后生效。更新包必须对得上 mygo.json 里的 publicKey，
//     别人塞来的文件装不上。
//   - 开发版（go build / mygo dev，或装在不可写目录）：框架会拒绝（Enabled
//     为 false），这里降级成只查 GitHub Releases——告诉用户有没有新版、给个
//     链接让他自己下。否则开发时点「检查更新」永远只有一句「不支持」。
//
// 更新包走应用自己的代理设置：GitHub 的清单与文件都由 updateFeed 下载，
// 不依赖系统的代理设置，和 API 请求走同一个代理。
package components

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// updateRepo 是发布所在的仓库，必须与 mygo.json 的 updates.github 一致：
// 前者给降级查询用，后者给签名更新用，改一处就得改另一处。
const updateRepo = "pdxrlj/v2ex_mygo"

// updatePage 是给人看的发布页（没有打包版可自动更新时，点这里自己去下）。
const updatePage = "https://github.com/" + updateRepo + "/releases/latest"

// updateManifestURL 是 mygo build 写到 Release 里的更新清单；latest 会跟随
// 最新正式版，所以不用先走 GitHub API。
var updateManifestURL = "https://github.com/" + updateRepo + "/releases/latest/download/update-" +
	runtime.GOOS + "-" + runtime.GOARCH + ".json"

// updateUserAgent 是更新请求的名字，GitHub 只要求有一个。
const updateUserAgent = "v2ex_mygo-updater"

// updateState 是「软件更新」这一块的运行状态，updMu 保护它。
type updateState struct {
	checked  bool      // 跑过一次检查（成功或失败都算）
	checking bool      // 正在检查
	at       time.Time // 上次检查的时刻

	version string    // 查到的新版本，空 = 已是最新
	date    time.Time // 新版本的发布时间
	notes   string    // 更新说明
	// checkErr 是检查失败的原因；manual 说明查到了新版但只能给一个下载链接。
	checkErr string
	manual   bool

	installing bool
	installErr string
	installed  bool // 已替换完成，重启后生效
	// got / total 是下载进度，total 为 0 表示总量还不知道。
	got   int64
	total int64

	// pending 是 Check 交回来的那个更新对象，安装时原样交给它。
	pending *mygo.Update
}

// versionLabel 把版本号写成界面上的样子：统一带 v 前缀。
// 空串表示这个构建没有版本信息（开发版），界面上据实说「开发版」。
func versionLabel(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.HasPrefix(s, "v") && !strings.HasPrefix(s, "V") {
		return "v" + s
	}
	return "v" + strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
}

// appVersion 是当前运行版本的显示名；读不到就说开发版，不编一个号出来。
func appVersion() string {
	if v := versionLabel(mygo.App.Version()); v != "" {
		return v
	}
	return "开发版"
}

// compareVersion 比较两个版本号，返回 -1 / 0 / 1。
// 只覆盖本应用用得到的形态：数字段（缺的按 0 算，0.1 与 0.1.0 相等），
// 后面可以跟 -beta.1 这种预发布标签，预发布小于同号正式版。
func compareVersion(a, b string) int {
	an, apre := versionParts(a)
	bn, bpre := versionParts(b)
	n := len(an)
	if len(bn) > n {
		n = len(bn)
	}
	for i := 0; i < n; i++ {
		x, y := 0, 0
		if i < len(an) {
			x = an[i]
		}
		if i < len(bn) {
			y = bn[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "": // 正式版排在预发布之后
		return 1
	case bpre == "":
		return -1
	case apre < bpre:
		return -1
	}
	return 1
}

// versionParts 拆出数字段与预发布标签：v1.2.3-beta.1 -> [1 2 3], "beta.1"。
func versionParts(v string) ([]int, string) {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	// 丢掉 +build 这类后缀，它不参与版本先后
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	pre := ""
	if i := strings.IndexByte(s, '-'); i >= 0 {
		pre, s = s[i+1:], s[:i]
	}
	nums := make([]int, 0, 3)
	for _, part := range strings.Split(s, ".") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			n = 0
		}
		nums = append(nums, n)
	}
	return nums, pre
}

// updatePercent 把已下载 / 总量换算成 0~100：总量还不知道时给 0，
// 界面据此显示不确定进度，而不是一个假的百分比。
func updatePercent(got, total int64) int {
	if total <= 0 || got <= 0 {
		return 0
	}
	if got >= total {
		return 100
	}
	p := int(got * 100 / total)
	if p < 1 {
		p = 1 // 已经开始了就别显示 0，看起来像没动
	}
	return p
}

// formatUpdateSize 把字节数写成一句人话。
func formatUpdateSize(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	case n < 1<<30:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
}

// updateProgressText 把字节数写成一句人话；总量未知时说「已下载 X」。
func updateProgressText(got, total int64) string {
	if total > 0 {
		return formatUpdateSize(got) + " / " + formatUpdateSize(total)
	}
	if got > 0 {
		return "已下载 " + formatUpdateSize(got)
	}
	return "正在连接下载地址"
}

// clampUpdateNotes 截断过长的更新说明：设置页放不下整篇日志，
// 留一句指向发布页，比让人在这一页里滚上半年份的日志强。
func clampUpdateNotes(s string) string {
	const limit = 900
	r := []rune(strings.TrimSpace(s))
	if len(r) <= limit {
		return string(r)
	}
	return string(r[:limit]) + "\n\n…完整说明见发布页"
}

// startUpdateCheck 由界面按钮调用：在后台问一次有没有新版。
func (v *View) startUpdateCheck() {
	v.checkForUpdate(false)
}

// checkForUpdate 在后台问一次有没有新版。检查本身有超时：
// 断网时不该让「正在检查」永远转下去。silent 为 true 时是启动时的
// 自动检查，成功且已是最新就不打扰用户。
func (v *View) checkForUpdate(silent bool) {
	v.updMu.Lock()
	if v.upd.checking || v.upd.installing {
		v.updMu.Unlock()
		return
	}
	v.upd.checking = true
	v.upd.checkErr = ""
	v.upd.installErr = ""
	v.upd.manual = false
	v.upd.installed = false
	v.upd.version, v.upd.notes = "", ""
	v.upd.date = time.Time{}
	v.upd.pending = nil
	proxy := v.ProxyURL
	v.updMu.Unlock()

	if !silent {
		v.ShowToast("正在检查新版本…")
	}
	go v.runUpdateCheck(proxy, silent)
}

// runUpdateCheck 是检查的后台部分：打包版走签名更新，开发版走 GitHub API。
func (v *View) runUpdateCheck(proxy string, silent bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	var (
		up  *mygo.Update
		rel *ghRelease
		err error
	)
	if mygo.Updater.Enabled() {
		// 清单与下载都走应用设置的代理，而不是系统代理。
		mygo.Updater.SetSource(updateFeed{client: newUpdateHTTPClient(proxy)})
		up, err = mygo.Updater.Check(ctx)
		if errors.Is(err, mygo.ErrUpdatesDisabled) {
			// 窗口期里安装目录变得不可写了：退回到只查询。
			up, err = nil, nil
			rel, err = fetchLatestRelease(ctx, proxy)
		}
	} else {
		rel, err = fetchLatestRelease(ctx, proxy)
	}

	v.updMu.Lock()
	v.upd.checking = false
	v.upd.checked = true
	v.upd.at = time.Now()
	switch {
	case err != nil:
		v.upd.checkErr = err.Error()
	case up != nil:
		v.upd.version = versionLabel(up.Version)
		v.upd.date = up.Date
		v.upd.notes = up.Notes
		v.upd.pending = up
	case rel != nil:
		// 降级查询带回来的：比当前新才提示，否则就是最新。
		if compareVersion(rel.TagName, mygo.App.Version()) > 0 {
			v.upd.manual = true
			v.upd.version = versionLabel(rel.TagName)
			v.upd.date = rel.PublishedAt
			v.upd.notes = rel.Body
		}
	}
	found := v.upd.version
	v.updMu.Unlock()

	switch {
	case err != nil:
		if !silent {
			v.ShowToast("检查更新失败")
		}
	case found != "":
		v.ShowToast("发现新版本 " + found + " · 可在系统设置中更新")
	default:
		if !silent {
			v.ShowToast("已是最新版本")
		}
	}
	v.invalidate()
}

// startUpdateInstall 下载并替换成新版本。替换在退出后才真正落盘，
// 所以装完要提示重启。
func (v *View) startUpdateInstall() {
	v.updMu.Lock()
	if v.upd.installing || v.upd.pending == nil {
		v.updMu.Unlock()
		return
	}
	up := v.upd.pending
	v.upd.installing = true
	v.upd.installErr = ""
	v.upd.installed = false
	v.upd.got, v.upd.total = 0, 0
	v.updMu.Unlock()

	v.ShowToast("正在下载新版本…")
	go func() {
		// 下载给足十分钟：慢网下几十兆也不至于被掐断。
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := up.Install(ctx, func(got, total int64) {
			v.updMu.Lock()
			v.upd.got, v.upd.total = got, total
			v.updMu.Unlock()
			v.invalidateSoon()
		})

		v.updMu.Lock()
		v.upd.installing = false
		if err != nil {
			v.upd.installErr = err.Error()
		} else {
			v.upd.installed = true
			v.upd.pending = nil
		}
		v.updMu.Unlock()

		if err != nil {
			v.ShowToast("更新失败 · " + shortUpdateErr(err))
		} else {
			v.ShowToast("新版本已就位 · 重启后生效")
		}
		v.invalidate()
	}()
}

// restartForUpdate 重启应用，让已经替换好的新版本生效。
// 走托盘那套退出流程：主窗口的关闭按钮平时只会隐藏窗口，直接调
// Relaunch 会被它拦下来。
func (v *View) restartForUpdate() {
	v.ShowToast("正在重启…")
	relaunchApp()
}

// openUpdatePage 在浏览器里打开发布页。
func (v *View) openUpdatePage() {
	if err := mygo.Shell.OpenExternal(updatePage); err != nil {
		v.ShowToast("打不开浏览器 · 地址：" + updatePage)
		return
	}
	v.ShowToast("已在浏览器打开发布页")
}

// updateSnapshot 复制一份更新状态，界面绘制时只读这一份。
func (v *View) updateSnapshot() updateState {
	v.updMu.Lock()
	defer v.updMu.Unlock()
	return v.upd
}

// hasUpdate reports whether a newer version was found and is not installed
// yet, so the interface can point the user at the update.
func (v *View) hasUpdate() bool {
	v.updMu.Lock()
	defer v.updMu.Unlock()
	return v.upd.version != "" && !v.upd.installed
}

// shortUpdateErr 把错误压成一行：状态栏只放得下一句，完整信息留在页面里。
func shortUpdateErr(err error) string {
	msg := strings.TrimSpace(err.Error())
	for _, cut := range []string{"mygo: ", "installing the update: ", "checking for updates: "} {
		msg = strings.TrimPrefix(msg, cut)
	}
	if r := []rune(msg); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return msg
}

// ghRelease 是 GitHub Releases API 里我们用到的那几个字段。
type ghRelease struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	HTMLURL     string    `json:"html_url"`
}

// fetchLatestRelease 查最新正式版。只有不能自动安装时才用它，
// 所以不读 token：公开仓库匿名每分钟 60 次，点几次检查绰绰有余。
func fetchLatestRelease(ctx context.Context, proxy string) (*ghRelease, error) {
	u := "https://api.github.com/repos/" + updateRepo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", updateUserAgent)
	resp, err := newUpdateHTTPClient(proxy).Do(req)
	if err != nil {
		return nil, fmt.Errorf("连不上 GitHub：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound {
			return nil, errors.New("仓库还没有发布任何版本")
		}
		return nil, fmt.Errorf("GitHub 返回 %s", resp.Status)
	}
	var rel ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("更新信息解析失败：%w", err)
	}
	if rel.Draft || rel.Prerelease || rel.TagName == "" {
		return nil, errors.New("最新发布里没有可用的正式版")
	}
	return &rel, nil
}

// updateFeed 是 mygo.Updater 的更新源：清单和文件都从 GitHub Release
// 下载，请求走应用设置的代理。
type updateFeed struct {
	client *http.Client
}

// Manifest 返回运行平台的更新清单。预发布不在应用里提供，总是读 latest。
func (f updateFeed) Manifest(ctx context.Context, _ bool) (io.ReadCloser, error) {
	return f.get(ctx, updateManifestURL)
}

// Open 下载清单里点名的文件（更新归档或增量包）。
func (f updateFeed) Open(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	return f.get(ctx, rawURL)
}

func (f updateFeed) get(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", updateUserAgent)
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连不上 GitHub：%w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil, errors.New("发布页还没有可用的更新包")
		}
		return nil, fmt.Errorf("GitHub 返回 %s", resp.Status)
	}
	return resp.Body, nil
}

// newUpdateHTTPClient 返回走 proxy 的 HTTP 客户端。空代理表示直连，
// 和 API 客户端的约定一致；超时交给调用方的 context，下载大文件时
// 不会被客户端的固定超时掐断。
func newUpdateHTTPClient(proxy string) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if proxy != "" {
		if u, err := url.Parse(proxy); err == nil && u.Scheme != "" && u.Host != "" {
			transport.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{Transport: transport}
}

// updateSettingCard 是设置页的「软件更新」卡片：当前版本、检查按钮，
// 以及检查 / 下载 / 安装的结果。
func (v *View) updateSettingCard(c *ui.Context) {
	t := c.Theme()
	st := v.updateSnapshot()

	ui.Column(c).FillWidth().
		Padding(10, 12).
		Radius(8).
		Background(t.Surface).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "软件更新").FontSize(12).TextColor(t.TextMuted)
					ui.Text(c, "V2EX "+appVersion()).FontSize(12).FontWeight(600).
						TextColor(t.Text)
				})
				if st.checking {
					ui.Text(c, "正在检查…").FontSize(11).TextColor(t.TextMuted)
				} else if st.installed {
					// 新版本已经替换好，再查一次只会把「立即重启」顶掉。
					ui.Text(c, "等待重启").FontSize(11).TextColor(t.TextMuted)
				} else {
					v.updateButton(c, "检查更新", false, !st.installing, v.startUpdateCheck)
				}
			})

			v.updateResult(c, st)
		})
}

// updateResult 画检查 / 下载 / 安装的结果，一次只画当前那一种状态。
func (v *View) updateResult(c *ui.Context, st updateState) {
	t := c.Theme()

	switch {
	case st.checking:
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Spinner(c).Label("正在检查更新")
			ui.Text(c, "正在向 GitHub 查询最新版本…").FontSize(11).TextColor(t.TextMuted)
		})

	case st.installing:
		pct := updatePercent(st.got, st.total)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, icons.Download).FontSize(14).TextColor(t.Accent)
			ui.Text(c, "正在下载 "+st.version).FontSize(11.5).TextColor(t.Text).Grow(1)
			if st.total > 0 {
				ui.Text(c, fmt.Sprintf("%d%%", pct)).FontSize(11).TextColor(t.TextMuted)
			}
		})
		ui.Text(c, updateProgressText(st.got, st.total)).FontSize(10.5).TextColor(t.TextMuted)
		v.updateProgressBar(c, pct, st.total > 0)

	case st.installed:
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, icons.CheckCircle).FontSize(14).TextColor(t.Accent)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, st.version+" 已就位").FontSize(11.5).TextColor(t.Text)
				ui.Text(c, "重启应用后生效").FontSize(10.5).TextColor(t.TextMuted)
			})
			v.updateButton(c, "立即重启", true, true, v.restartForUpdate)
		})

	case st.installErr != "":
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
			ui.Icon(c, icons.AlertCircle).FontSize(14).TextColor(t.TextMuted)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "下载或安装失败").FontSize(11.5).TextColor(t.Text)
				ui.Text(c, st.installErr).FontSize(10.5).TextColor(t.TextMuted).LineHeight(1.5)
			})
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			v.updateButton(c, "重试下载", false, true, v.startUpdateInstall)
			ui.Text(c, "常见原因：网络不通、安装目录不可写").FontSize(10.5).
				TextColor(t.TextMuted).SingleLine()
		})

	case st.checkErr != "":
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
			ui.Icon(c, icons.AlertCircle).FontSize(14).TextColor(t.TextMuted)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "检查更新失败").FontSize(11.5).TextColor(t.Text)
				ui.Text(c, st.checkErr).FontSize(10.5).TextColor(t.TextMuted).LineHeight(1.5)
			})
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			v.updateButton(c, "重试检查", false, true, v.startUpdateCheck)
			ui.Text(c, "常见原因：网络不通或代理设置不正确").FontSize(10.5).
				TextColor(t.TextMuted).SingleLine()
		})

	case st.version != "":
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, icons.ArrowUpRight).FontSize(14).TextColor(t.Accent)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "发现新版本 "+st.version).FontSize(12).
					FontWeight(600).TextColor(t.Text)
				meta := "发布于 GitHub Releases"
				if !st.date.IsZero() {
					meta = st.date.Format("2006-01-02") + " 发布"
				}
				if st.manual {
					meta += " · 当前构建需手动下载"
				}
				ui.Text(c, meta).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
			})
			if st.manual {
				v.updateButton(c, "打开发布页", true, true, v.openUpdatePage)
			} else {
				v.updateButton(c, "下载并安装", true, true, v.startUpdateInstall)
			}
		})
		if notes := clampUpdateNotes(st.notes); notes != "" {
			ui.Text(c, notes).FontSize(10.5).TextColor(t.TextMuted).
				LineHeight(1.5).MaxLines(10)
		}
		if !st.manual {
			ui.Text(c, "下载后自动替换，重启生效 · 更新包带签名校验").
				FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		}

	case st.checked:
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, icons.CheckCircle).FontSize(14).TextColor(t.Accent)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "已是最新版本").FontSize(11.5).TextColor(t.Text)
				if !st.at.IsZero() {
					ui.Text(c, "上次检查 "+st.at.Format("15:04")).FontSize(10.5).
						TextColor(t.TextMuted)
				}
			})
		})

	default:
		ui.Text(c, "启动后会自动检查一次；也可以点「检查更新」立即查询。").
			FontSize(10.5).TextColor(t.TextMuted)
	}
}

// updateProgressBar 是一条 4px 的细进度。总量未知时只画一条静态底，
// 不假装有进度。
func (v *View) updateProgressBar(c *ui.Context, pct int, known bool) {
	t := c.Theme()
	ui.Box(c).FillWidth().Height(4).Radius(2).
		Background(t.Border.Alpha(0.3)).Clip().Children(func() {
		if known && pct > 0 {
			ui.Box(c).Height(4).WidthPercent(float32(pct)).
				Radius(2).Background(t.Accent)
		}
	})
}

// updateButton 画一个设置页的小按钮；primary 用于「下载并安装」这类主动作。
func (v *View) updateButton(c *ui.Context, label string, primary, enabled bool, onClick func()) {
	t := c.Theme()
	background, foreground := t.Background, t.Text
	border := t.Border.Alpha(0.4)
	if primary {
		background, foreground, border = t.Accent, ui.Hex("#FFFFFF"), ui.Transparent
	}
	if !enabled {
		foreground = t.TextMuted.Alpha(0.6)
	}

	button := ui.ButtonBase(c).
		Label(label).
		Padding(4, 10).
		Radius(6).
		Background(background).
		Border(1, border)
	if enabled {
		button.Cursor(ui.CursorPointer)
		if button.Hovered() {
			if primary {
				button.Background(t.Accent.Alpha(0.88))
			} else {
				button.Background(t.SurfaceHover)
			}
		}
		button.OnClick(onClick)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(foreground)
	})
}
