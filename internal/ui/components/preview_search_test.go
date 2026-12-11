package components

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

// TestRenderSearchPreview draws the middle column in both modes into one
// PNG, so the layout can be looked at once without starting the app.
func TestRenderSearchPreview(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "preview.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	nodes := []api.AllNodeInfo{
		{ID: 300, Name: "programmer", Title: "程序员", Topics: 21430, Stars: 1820},
		{ID: 90, Name: "python", Title: "Python", Topics: 16297, Stars: 940},
		{ID: 772, Name: "golang", Title: "Go 语言", Topics: 3364, Stars: 210},
	}

	newView := func() *View {
		v := &View{
			SettingsRepo:  repo.NewSettings(conn),
			FavoritesRepo: repo.NewFavorites(conn),
			SelectedNode:  "programmer",
			TopicSort:     api.SearchByRelevance,
		}
		v.nodesMu.Lock()
		v.allNodes = nodes
		v.nodesLoaded = true
		v.nodesMu.Unlock()
		return v
	}

	render := func(v *View) *image.RGBA {
		return ui.Render(func(c *ui.Context) {
			ui.Row(c).Fill().Background(c.Theme().Surface).Children(func() {
				v.NodeList(c)
			})
		}, 270, 640, 1)
	}

	// Node mode.
	nodeShot := render(newView())

	// Topic mode with a page of results.
	topicView := newView()
	topicView.SearchMode = searchTopics
	topicView.TopicQuery = "golang"
	topicView.topicSearch = topicSearchState{
		query: "golang",
		sort:  api.SearchByRelevance,
		total: 14163,
		page:  1,
		rows: []searchRow{
			{
				topic: api.TopicInfo{ID: 1, Title: "Go 学习路线图 2019", Replies: 27,
					Created: 1556065126, Member: &api.MemberInfo{Username: "vsitebon"},
					Node: &api.NodeInfo{ID: 772}},
				title:   "<em>Go</em> 学习路线图 2019",
				snippet: "此为翻译为中文后的版本。<em>中文</em>仓库链接为 Quorafind/golang-developer-roadmap-cn",
			},
			{
				topic: api.TopicInfo{ID: 2, Title: "请教：Golang 如何学习", Replies: 35,
					Created: 1720000000, Member: &api.MemberInfo{Username: "someone"},
					Node: &api.NodeInfo{ID: 300}},
				title:   "请教：<em>Golang</em> 如何学习",
				snippet: "有个编辑器叫 GoLand，但没有叫 GoLang 的语言",
				where:   "回复",
			},
			{
				topic: api.TopicInfo{ID: 3, Title: "招聘后端工程师", Replies: 0,
					Created: 1765000000, Member: &api.MemberInfo{Username: "hr"},
					Node: &api.NodeInfo{ID: 90}},
				title:   "招聘后端工程师（Go / Rust）",
				snippet: "技术栈：前端 Vue3，后端 Golang，配合多租户隔离和字段级权限",
			},
		},
	}
	topicShot := render(topicView)

	// Both columns into one picture, a hairline between them.
	combined := image.NewRGBA(image.Rect(0, 0, 270*2+12, 640))
	draw.Draw(combined, combined.Bounds(), image.NewUniform(color.RGBA{R: 22, G: 24, B: 28, A: 255}), image.Point{}, draw.Src)
	draw.Draw(combined, image.Rect(0, 0, 270, 640), nodeShot, image.Point{}, draw.Src)
	draw.Draw(combined, image.Rect(282, 0, 552, 640), topicShot, image.Point{}, draw.Src)

	out := filepath.Join("..", "..", "..", ".screenshots", "search-preview.png")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	file, err := os.Create(out)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer file.Close()
	if err := png.Encode(file, combined); err != nil {
		t.Fatalf("encode: %v", err)
	}
	t.Logf("wrote %s", out)
}
