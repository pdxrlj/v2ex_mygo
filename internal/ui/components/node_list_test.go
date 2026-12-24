package components

import (
	"path/filepath"
	"testing"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

// TestNodeListHidesEnglishName checks that a node row leads with its title
// and no longer repeats the node's English slug after it.
func TestNodeListHidesEnglishName(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	v := &View{
		FavoritesRepo: repo.NewFavorites(conn),
		SettingsRepo:  repo.NewSettings(conn),
		listWidth:     defaultListWidth,
		Nav:           "nodes",
		nodesLoaded:   true,
		allNodes: []api.AllNodeInfo{
			{Name: "qna", Title: "问与答", Topics: 243795, Stars: 4564},
		},
	}

	tt := ui.NewTester(func(c *ui.Context) {
		v.NodeList(c)
	}, 270, 300)
	if !tt.HasText("问与答") {
		t.Fatalf("node list is missing the title, got %q", tt.Texts())
	}
	if tt.HasText("qna") {
		t.Errorf("node list should not repeat the English slug, got %q", tt.Texts())
	}
}
