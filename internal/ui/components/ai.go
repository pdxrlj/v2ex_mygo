package components

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"mygo_demo/internal/ai"
	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/secure"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// aiModelFetchTimeout bounds a model-list request from the settings card, so
// a wrong host or a stalled proxy reports an error instead of spinning.
const aiModelFetchTimeout = 30 * time.Second

// aiSettings is the AI connection read from the settings table at start, with
// the API key already decrypted.
type aiSettings struct {
	baseURL string
	apiKey  string
	model   string
	models  []string
}

// loadAISettings reads the saved AI connection: the base URL, the model and
// the cached model list, plus the API key decrypted from its DPAPI envelope.
// An unreadable or missing key leaves the key empty; other settings can still
// be used.
func loadAISettings(settings *repo.Settings) aiSettings {
	var cfg aiSettings
	if settings == nil {
		return cfg
	}

	if value, ok, err := settings.Get(repo.AIBaseURLKey); err == nil && ok {
		cfg.baseURL = strings.TrimSpace(value)
	}
	if value, ok, err := settings.Get(repo.AIModelKey); err == nil && ok {
		cfg.model = strings.TrimSpace(value)
	}
	if value, ok, err := settings.Get(repo.AIAPIKey); err == nil && ok && value != "" {
		if encrypted, err := base64.StdEncoding.DecodeString(value); err == nil {
			if plain, err := secure.Unprotect(encrypted); err == nil {
				cfg.apiKey = string(plain)
			}
		}
	}
	if value, ok, err := settings.Get(repo.AIModelsKey); err == nil && ok && value != "" {
		var models []string
		if json.Unmarshal([]byte(value), &models) == nil {
			cfg.models = cleanAIModels(models)
		}
	}
	return cfg
}

// cleanAIModels trims the model ids, drops empty ones and duplicates, and
// sorts the result so the selection stays stable between fetches and starts.
func cleanAIModels(models []string) []string {
	seen := make(map[string]struct{}, len(models))
	cleaned := make([]string, 0, len(models))
	for _, raw := range models {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		cleaned = append(cleaned, id)
	}
	sort.Strings(cleaned)
	return cleaned
}

// containsModel reports whether model is one of the listed ids.
func containsModel(models []string, model string) bool {
	for _, id := range models {
		if id == model {
			return true
		}
	}
	return false
}

// saveCachedAIModels stores the offered model list so a restart can show the
// choices without asking the endpoint again.
func (v *View) saveCachedAIModels() {
	if v.SettingsRepo == nil {
		return
	}
	data, err := json.Marshal(v.AIModels)
	if err != nil {
		return
	}
	_ = v.SettingsRepo.Set(repo.AIModelsKey, string(data))
}

// aiFetchOutcome is what a background model fetch hands to the UI thread.
// epoch identifies the fetch that made it, so a superseded one is dropped.
type aiFetchOutcome struct {
	epoch  int
	models []string
	err    error
}

// setAINotice reports the card's latest outcome.
func (v *View) setAINotice(notice string, ok bool) {
	v.aiMu.Lock()
	v.aiNotice = notice
	v.aiNoticeOK = ok
	v.aiMu.Unlock()
}

// aiStateSnapshot copies the fetch state for the settings card.
func (v *View) aiStateSnapshot() (busy bool, notice string, noticeOK bool) {
	v.aiMu.Lock()
	defer v.aiMu.Unlock()
	return v.aiBusy, v.aiNotice, v.aiNoticeOK
}

// cancelAIFetch cancels a model fetch in flight and drops its pending outcome,
// bumping the epoch so its goroutine cannot write a result afterwards.
func (v *View) cancelAIFetch() {
	v.aiMu.Lock()
	if v.aiCancel != nil {
		v.aiCancel()
		v.aiCancel = nil
	}
	v.aiEpoch++
	v.aiPending = nil
	v.aiBusy = false
	v.aiMu.Unlock()
}

// applyAIFetchOutcome hands a finished model fetch to the UI thread. It runs
// while the settings card builds (or at the top of Draw), stores the list and
// selects the first model when the draft is empty or no longer offered.
func (v *View) applyAIFetchOutcome() {
	v.aiMu.Lock()
	outcome := v.aiPending
	v.aiPending = nil
	if outcome != nil && outcome.epoch != v.aiEpoch {
		outcome = nil
	}
	if outcome != nil {
		v.aiBusy = false
		v.aiCancel = nil
		if outcome.err != nil {
			v.aiNotice = "获取模型失败：" + outcome.err.Error()
			v.aiNoticeOK = false
		} else if len(outcome.models) == 0 {
			v.aiNotice = "服务未返回可用模型"
			v.aiNoticeOK = false
		} else {
			v.aiNotice = fmt.Sprintf("已获取 %d 个模型", len(outcome.models))
			v.aiNoticeOK = true
		}
	}
	v.aiMu.Unlock()

	if outcome == nil || outcome.err != nil {
		return
	}
	v.AIModels = outcome.models
	if len(outcome.models) > 0 {
		current := strings.TrimSpace(v.AIModelInput)
		if current == "" || !containsModel(outcome.models, current) {
			v.AIModelInput = outcome.models[0]
		}
	}
	v.saveCachedAIModels()
}

// fetchAIModels asks the drafted endpoint for its models in the background.
// The request uses the drafted base URL and key and the app's proxy; starting
// another fetch cancels the previous one and drops its outcome.
func (v *View) fetchAIModels() {
	base, err := ai.NormalizeBaseURL(v.AIBaseURLInput)
	if err != nil {
		v.cancelAIFetch()
		v.setAINotice("获取模型失败："+err.Error(), false)
		v.invalidate()
		return
	}
	v.AIBaseURLInput = base
	key := strings.TrimSpace(v.AIAPIKeyInput)
	proxy := v.ProxyURL

	ctx, cancel := context.WithTimeout(context.Background(), aiModelFetchTimeout)
	v.aiMu.Lock()
	if v.aiCancel != nil {
		v.aiCancel()
	}
	v.aiEpoch++
	epoch := v.aiEpoch
	v.aiCancel = cancel
	v.aiBusy = true
	v.aiPending = nil
	v.aiNotice = ""
	v.aiNoticeOK = false
	v.aiMu.Unlock()
	v.invalidate()

	go func() {
		defer cancel()
		client, err := ai.NewClient(base, key, proxy)
		var models []string
		if err == nil {
			models, err = client.ListModels(ctx)
		}
		if err == nil {
			models = cleanAIModels(models)
		}

		v.aiMu.Lock()
		if epoch == v.aiEpoch {
			v.aiPending = &aiFetchOutcome{epoch: epoch, models: models, err: err}
		}
		v.aiMu.Unlock()
		v.invalidate()
	}()
}

// saveAIConfig validates the drafted connection and stores it: the base URL
// and model as ordinary settings, the API key in a DPAPI envelope (or empty),
// and applies them to this view for the topic window's AI summary.
func (v *View) saveAIConfig() {
	base, err := ai.NormalizeBaseURL(v.AIBaseURLInput)
	if err != nil {
		v.setAINotice(err.Error(), false)
		v.ShowToast(err.Error())
		return
	}
	model := strings.TrimSpace(v.AIModelInput)
	if model == "" {
		v.setAINotice("请填写或选择 AI 模型", false)
		v.ShowToast("请填写或选择 AI 模型")
		return
	}
	if v.SettingsRepo == nil {
		v.setAINotice("保存 AI 配置失败：缺少本地设置", false)
		v.ShowToast("保存 AI 配置失败")
		return
	}

	key := strings.TrimSpace(v.AIAPIKeyInput)
	encodedKey := ""
	if key != "" {
		encrypted, err := secure.Protect([]byte(key))
		if err != nil {
			v.setAINotice("加密 API Key 失败", false)
			v.ShowToast("加密 API Key 失败")
			return
		}
		encodedKey = base64.StdEncoding.EncodeToString(encrypted)
	}

	if err := v.SettingsRepo.Set(repo.AIBaseURLKey, base); err != nil {
		v.setAINotice("保存 AI 服务地址失败", false)
		v.ShowToast("保存 AI 服务地址失败")
		return
	}
	if err := v.SettingsRepo.Set(repo.AIModelKey, model); err != nil {
		v.setAINotice("保存 AI 模型失败", false)
		v.ShowToast("保存 AI 模型失败")
		return
	}
	if err := v.SettingsRepo.Set(repo.AIAPIKey, encodedKey); err != nil {
		v.setAINotice("保存 API Key 失败", false)
		v.ShowToast("保存 API Key 失败")
		return
	}

	// A model fetch started before this save belongs to the old draft; stop
	// it so its result cannot replace the model just saved.
	v.cancelAIFetch()

	v.AIBaseURL = base
	v.AIBaseURLInput = base
	v.AIModel = model
	v.AIModelInput = model
	v.AIAPIKey = key
	v.AIAPIKeyInput = key
	v.setAINotice("AI 配置已保存", true)
	v.ShowToast("AI 配置已保存")
	invalidateTopicWindow()
}

// aiSettingCard edits the OpenAI-compatible connection used by the topic
// window's AI summary: base URL, API key, model, fetching the offered models
// and saving the connection.
func (v *View) aiSettingCard(c *ui.Context) {
	v.applyAIFetchOutcome()
	t := c.Theme()
	busy, notice, noticeOK := v.aiStateSnapshot()

	configured := strings.TrimSpace(v.AIBaseURL) != "" && strings.TrimSpace(v.AIModel) != ""
	status := "未配置"
	statusColor := t.TextMuted
	if configured {
		status = "已配置"
		statusColor = t.Accent
	}

	ui.Column(c).FillWidth().
		Padding(12, 14).
		Radius(8).
		Background(t.Surface).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, "AI 模型").FontSize(13).
						FontWeight(600).TextColor(t.Text)
					ui.Text(c, "用于主题详情中的 AI 总结，兼容 OpenAI 接口（/models 与 /chat/completions）。API Key 可留空以连接本地服务，保存时经 Windows DPAPI 加密存储。").
						FontSize(11).TextColor(t.TextMuted)
				})
				ui.Box(c).Padding(1, 8).Radius(999).
					Background(statusColor.Alpha(0.12)).
					Children(func() {
						ui.Text(c, status).FontSize(10).TextColor(statusColor)
					})
			})

			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, "服务地址（OpenAI 兼容）").FontSize(11).TextColor(t.TextMuted)
				field := ui.TextInput(c, &v.AIBaseURLInput).
					FontSize(12).
					Height(32).
					Padding(4, 8).
					Placeholder("例如 https://api.openai.com/v1 或 http://127.0.0.1:11434/v1").
					Label("AI 服务地址").
					FillWidth()
				if field.Submitted() {
					v.saveAIConfig()
				}
			})

			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, "API Key").FontSize(11).TextColor(t.TextMuted)
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					keyField := ui.TextInput(c, &v.AIAPIKeyInput).
						FontSize(12).
						Height(32).
						Padding(4, 8).
						Placeholder("sk-...；本地服务可留空").
						Label("AI API Key").
						Grow(1)
					if !v.AIAPIKeyVisible {
						keyField = keyField.Password()
					}
					keySubmitted := keyField.Submitted()

					icon := icons.Eye
					toggleLabel := "显示 API Key"
					if v.AIAPIKeyVisible {
						icon = icons.EyeOff
						toggleLabel = "隐藏 API Key"
					}
					ui.ButtonBase(c).Label(toggleLabel).
						Size(32, 32).
						Radius(6).
						Center().
						Cursor(ui.CursorPointer).
						Background(t.Background).
						Border(1, t.Border.Alpha(0.4)).
						Children(func() {
							ui.Icon(c, icon).FontSize(15).TextColor(t.TextMuted)
						}).
						OnClick(func() {
							v.AIAPIKeyVisible = !v.AIAPIKeyVisible
							v.invalidate()
						})

					if keySubmitted {
						v.saveAIConfig()
					}
				})
			})

			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, "模型").FontSize(11).TextColor(t.TextMuted)
				modelField := ui.TextInput(c, &v.AIModelInput).
					FontSize(12).
					Height(32).
					Padding(4, 8).
					Placeholder("例如 gpt-4o-mini，可直接输入或从下方选择").
					Label("AI 模型").
					FillWidth()
				if modelField.Submitted() {
					v.saveAIConfig()
				}

				if len(v.AIModels) > 0 {
					ui.Scroll(c).FillWidth().MaxHeight(92).Children(func() {
						ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
							for _, model := range v.AIModels {
								model := model
								selected := strings.TrimSpace(v.AIModelInput) == model
								color := t.TextMuted
								background := t.Background
								border := t.Border.Alpha(0.4)
								if selected {
									color = t.Accent
									background = t.Accent.Alpha(0.12)
									border = t.Accent.Alpha(0.45)
								}
								ui.ButtonBase(c).Label("选择模型 "+model).
									Padding(3, 8).
									Radius(6).
									Background(background).
									Border(1, border).
									Cursor(ui.CursorPointer).
									Children(func() {
										ui.Text(c, model).FontSize(11).
											TextColor(color).SingleLine()
									}).
									OnClick(func() {
										v.AIModelInput = model
										v.invalidate()
									})
							}
						})
					})
				}
			})

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				aiActionButton(c, "获取模型", false, v.fetchAIModels)
				aiActionButton(c, "保存配置", true, v.saveAIConfig)
				if busy {
					ui.Spinner(c).Label("正在获取 AI 模型")
					ui.Text(c, "正在获取模型…").FontSize(11).TextColor(t.TextMuted)
				}
			})

			if notice != "" {
				color := t.Accent
				if !noticeOK {
					color = t.Warning
				}
				ui.Text(c, notice).FontSize(11).TextColor(color)
			}
		})
}

// aiActionButton is one action button of the AI settings card or the topic
// summary dialog.
func aiActionButton(c *ui.Context, label string, primary bool, action func()) {
	t := c.Theme()
	color := t.Text
	background := t.Background
	border := t.Border.Alpha(0.4)
	if primary {
		color = t.AccentText
		background = t.Accent
		border = ui.Color{}
	}

	var button ui.Element
	button = ui.ButtonBase(c).Label(label).
		Padding(5, 12).
		Radius(6).
		Cursor(ui.CursorPointer).
		Background(background)
	if border.A > 0 {
		button = button.Border(1, border)
	}
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		if !primary && button.Hovered() {
			p.Fill(r, t.SurfaceHover, 6)
		}
	})
	button.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(color)
	}).OnClick(action)
}
