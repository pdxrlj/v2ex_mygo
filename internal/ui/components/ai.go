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

// filterAIModels returns the models matching query, ignoring case and
// keeping the list order. An empty query returns the whole list.
func filterAIModels(models []string, query string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return models
	}
	out := make([]string, 0, len(models))
	for _, model := range models {
		if strings.Contains(strings.ToLower(model), query) {
			out = append(out, model)
		}
	}
	return out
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

// openAIModelPicker opens the model picker dialog and fetches the drafted
// endpoint's current model list in the background. Cached models stay
// visible while the fresh list arrives.
func (v *View) openAIModelPicker() {
	v.aiModelPickerOpen = true
	v.aiModelFilter = ""
	v.invalidate()
	v.fetchAIModels()
}

// aiModelSelectButton is the settings card's entry to the model picker.
func (v *View) aiModelSelectButton(c *ui.Context) {
	t := c.Theme()
	var button ui.Element
	button = ui.ButtonBase(c).Label("选择模型").
		Height(34).
		Padding(4, 12).
		Radius(7).
		Cursor(ui.CursorPointer).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.35)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if button.Hovered() {
				p.Fill(r, t.SurfaceHover, 7)
			}
		})
	button.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
			ui.Text(c, "选择模型").FontSize(11).FontWeight(600).TextColor(t.Text)
			ui.Icon(c, icons.ChevronDown).FontSize(13).TextColor(t.TextMuted)
		})
	}).OnClick(func() {
		v.openAIModelPicker()
	})
}

// aiModelPickerModal draws the model picker dialog: the current endpoint,
// a search box, the fetched model list and a fetch/refresh action. Picking
// a row fills the card's model draft and closes the dialog.
func (v *View) aiModelPickerModal(c *ui.Context) {
	v.applyAIFetchOutcome()
	if !v.aiModelPickerOpen {
		return
	}

	t := c.Theme()
	wasOpen := v.aiModelPickerOpen
	busy, notice, noticeOK := v.aiStateSnapshot()
	models := v.AIModels
	filtered := filterAIModels(models, v.aiModelFilter)

	winW, winH := c.Size()
	panelW := float32(560)
	if maxW := float32(winW) - 80; maxW > 280 && maxW < panelW {
		panelW = maxW
	}
	listH := float32(160)
	if len(filtered) > 0 {
		listH = float32(len(filtered))*40 + 8
		if listH < 120 {
			listH = 120
		}
		if listH > 320 {
			listH = 320
		}
	}
	if maxH := float32(winH) - 320; maxH > 120 && maxH < listH {
		listH = maxH
	}

	ui.Modal(c, &v.aiModelPickerOpen, func() {
		ui.Column(c).Width(panelW).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, icons.Sparkles).FontSize(16).TextColor(t.Accent)
				ui.Text(c, "选择 AI 模型").FontSize(15).FontWeight(700).TextColor(t.Text)
				ui.Spacer(c)
				headerButton(c, icons.Close, "关闭模型选择", func() {
					v.aiModelPickerOpen = false
					v.invalidate()
				})
			})

			endpoint := strings.TrimSpace(v.AIBaseURLInput)
			if endpoint == "" {
				endpoint = "尚未填写服务地址"
			}
			ui.Text(c, "服务地址："+endpoint).FontSize(11).TextColor(t.TextMuted).
				FillWidth().SingleLine()

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.TextInput(c, &v.aiModelFilter).
					FontSize(12).
					Height(32).
					Padding(4, 8).
					Placeholder("搜索模型…").
					Label("搜索模型").
					Grow(1)
				fetchLabel := "获取模型"
				if len(models) > 0 {
					fetchLabel = "重新获取"
				}
				aiActionButton(c, fetchLabel, false, v.fetchAIModels)
			})

			ui.Box(c).FillWidth().Height(listH).Children(func() {
				switch {
				case len(filtered) > 0:
					ui.Scroll(c).FillWidth().FillHeight().Children(func() {
						ui.Column(c).FillWidth().Gap(4).Padding(0, 4, 0, 0).Children(func() {
							for _, model := range filtered {
								v.aiModelPickerRow(c, model)
							}
						})
					})
				case busy:
					ui.Column(c).Fill().Center().Gap(10).Children(func() {
						ui.Spinner(c).Label("正在获取 AI 模型")
						ui.Text(c, "正在从服务获取模型列表…").FontSize(12).TextColor(t.TextMuted)
					})
				case len(models) > 0:
					ui.Column(c).Fill().Center().Gap(6).Padding(0, 16).Children(func() {
						ui.Text(c, "没有匹配的模型").FontSize(12).FontWeight(600).TextColor(t.Text)
						ui.Text(c, "换个关键词试试，或重新获取模型列表。").
							FontSize(11).TextColor(t.TextMuted).TextAlign(ui.Center)
					})
				default:
					ui.Column(c).Fill().Center().Gap(8).Padding(0, 16).Children(func() {
						ui.Icon(c, icons.Sparkles).FontSize(20).TextColor(t.TextMuted.Alpha(0.8))
						ui.Text(c, "还没有模型列表").FontSize(12).FontWeight(600).TextColor(t.Text)
						ui.Text(c, "点击「获取模型」从上面的服务地址读取可用模型。").
							FontSize(11).TextColor(t.TextMuted).TextAlign(ui.Center)
					})
				}
			})

			if busy && len(filtered) > 0 {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Spinner(c).Label("正在获取 AI 模型")
					ui.Text(c, "正在刷新模型列表…").FontSize(11).TextColor(t.TextMuted)
				})
			}

			if notice != "" {
				color := t.Success
				icon := icons.CheckCircle
				if !noticeOK {
					color = t.Warning
					icon = icons.AlertCircle
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, icon).FontSize(13).TextColor(color)
					ui.Text(c, notice).FontSize(11).TextColor(color).Grow(1)
				})
			}

			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.2))

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				countText := "点击模型即可选用"
				if len(models) > 0 {
					countText = fmt.Sprintf("共 %d 个模型 · 点击即可选用", len(models))
					if len(filtered) != len(models) {
						countText = fmt.Sprintf("匹配 %d / %d 个模型 · 点击即可选用", len(filtered), len(models))
					}
				}
				ui.Text(c, countText).FontSize(10.5).TextColor(t.TextMuted).
					Grow(1).SingleLine()
				aiActionButton(c, "关闭", false, func() {
					v.aiModelPickerOpen = false
					v.invalidate()
				})
			})
		})
	})

	if wasOpen && !v.aiModelPickerOpen {
		v.aiModelFilter = ""
	}
}

// aiModelPickerRow draws one selectable model of the picker list, marked
// when it matches the card's current draft.
func (v *View) aiModelPickerRow(c *ui.Context, model string) {
	t := c.Theme()
	selected := strings.TrimSpace(v.AIModelInput) == model
	background := ui.Transparent
	if selected {
		background = t.Accent.Alpha(0.12)
	}

	row := ui.ButtonBase(c).Label("选择模型 "+model).
		FillWidth().
		Padding(8, 10).
		Radius(8).
		Background(background).
		Cursor(ui.CursorPointer)
	if row.Hovered() && !selected {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			weight := 500
			color := t.Text
			if selected {
				weight = 600
				color = t.Accent
			}
			ui.Text(c, model).FontSize(12.5).FontWeight(weight).TextColor(color).
				Grow(1).SingleLine()
			if selected {
				ui.Icon(c, icons.CheckCircle).FontSize(14).TextColor(t.Accent)
			}
		})
	})
	row.OnClick(func() {
		v.AIModelInput = model
		v.aiModelPickerOpen = false
		v.invalidate()
	})
}

// aiFieldLabel is the small label line above one AI form field, with an
// optional muted hint on the right.
func aiFieldLabel(c *ui.Context, label, hint string) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(t.TextMuted).Grow(1)
		if hint != "" {
			ui.Text(c, hint).FontSize(10.5).TextColor(t.TextMuted.Alpha(0.75)).SingleLine()
		}
	})
}

// aiIconButton is a square outlined icon action of the AI settings card.
func aiIconButton(c *ui.Context, label string, icon *ui.SVG, action func()) {
	t := c.Theme()
	var button ui.Element
	button = ui.ButtonBase(c).Label(label).
		Size(34, 34).
		Radius(7).
		Center().
		Cursor(ui.CursorPointer).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.35)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if button.Hovered() {
				p.Fill(r, t.SurfaceHover, 7)
			}
		})
	button.Children(func() {
		ui.Icon(c, icon).FontSize(15).TextColor(t.TextMuted)
	}).OnClick(action)
}

// aiSettingCard edits the OpenAI-compatible connection used by the topic
// window's AI summary: base URL, API key, model, model picker and saving.
func (v *View) aiSettingCard(c *ui.Context) {
	v.applyAIFetchOutcome()
	t := c.Theme()
	busy, notice, noticeOK := v.aiStateSnapshot()

	configured := strings.TrimSpace(v.AIBaseURL) != "" && strings.TrimSpace(v.AIModel) != ""
	status := "未配置"
	statusColor := t.TextMuted
	if configured {
		status = "已配置"
		statusColor = t.Success
	}
	modelHint := "可从列表选择或手动输入"
	if len(v.AIModels) > 0 {
		modelHint = fmt.Sprintf("已缓存 %d 个模型", len(v.AIModels))
	}

	ui.Column(c).FillWidth().
		Padding(14, 16).
		Radius(10).
		Background(t.Surface).
		Gap(12).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Size(34, 34).Radius(9).
					Background(t.Accent.Alpha(0.12)).
					Border(1, t.Accent.Alpha(0.2)).
					Center().
					Children(func() {
						ui.Icon(c, icons.Sparkles).FontSize(17).TextColor(t.Accent)
					})
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "AI 模型").FontSize(13.5).FontWeight(700).TextColor(t.Text)
					ui.Text(c, "用于主题 AI 总结 · 兼容 OpenAI 接口").
						FontSize(11).TextColor(t.TextMuted).SingleLine()
				})
				ui.Row(c).Padding(3, 9).Radius(999).
					Background(statusColor.Alpha(0.12)).
					AlignItems(ui.Center).Gap(5).Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(statusColor)
					ui.Text(c, status).FontSize(10.5).FontWeight(600).TextColor(statusColor)
				})
			})

			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.2))

			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					aiFieldLabel(c, "服务地址", "OpenAI 兼容")
					field := ui.TextInput(c, &v.AIBaseURLInput).
						FontSize(12).
						Height(34).
						Padding(4, 10).
						Radius(7).
						Background(t.Background).
						Border(1, t.Border.Alpha(0.35)).
						Placeholder("例如 https://api.openai.com/v1 或 http://127.0.0.1:11434/v1").
						Label("AI 服务地址").
						FillWidth()
					if field.Submitted() {
						v.saveAIConfig()
					}
				})

				ui.Column(c).FillWidth().Gap(5).Children(func() {
					aiFieldLabel(c, "API Key", "本地服务可留空 · DPAPI 加密保存")
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						keyField := ui.TextInput(c, &v.AIAPIKeyInput).
							FontSize(12).
							Height(34).
							Padding(4, 10).
							Radius(7).
							Background(t.Background).
							Border(1, t.Border.Alpha(0.35)).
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
						aiIconButton(c, toggleLabel, icon, func() {
							v.AIAPIKeyVisible = !v.AIAPIKeyVisible
							v.invalidate()
						})
						if keySubmitted {
							v.saveAIConfig()
						}
					})
				})

				ui.Column(c).FillWidth().Gap(5).Children(func() {
					aiFieldLabel(c, "模型", modelHint)
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						modelField := ui.TextInput(c, &v.AIModelInput).
							FontSize(12).
							Height(34).
							Padding(4, 10).
							Radius(7).
							Background(t.Background).
							Border(1, t.Border.Alpha(0.35)).
							Placeholder("例如 gpt-4o-mini").
							Label("AI 模型").
							Grow(1)
						if modelField.Submitted() {
							v.saveAIConfig()
						}
						v.aiModelSelectButton(c)
					})
				})
			})

			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.2))

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Row(c).Grow(1).AlignItems(ui.Center).Gap(6).Children(func() {
					switch {
					case busy:
						ui.Spinner(c).Label("正在获取 AI 模型")
						ui.Text(c, "正在获取模型…").FontSize(11).TextColor(t.TextMuted)
					case notice != "":
						color := t.Success
						icon := icons.CheckCircle
						if !noticeOK {
							color = t.Warning
							icon = icons.AlertCircle
						}
						ui.Icon(c, icon).FontSize(13).TextColor(color)
						ui.Text(c, notice).FontSize(11).TextColor(color).Grow(1)
					default:
						ui.Text(c, "修改后点击「保存配置」生效").
							FontSize(11).TextColor(t.TextMuted)
					}
				})
				aiActionButton(c, "保存配置", true, v.saveAIConfig)
			})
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
		Padding(6, 14).
		Radius(7).
		Cursor(ui.CursorPointer).
		Background(background)
	if border.A > 0 {
		button = button.Border(1, border)
	}
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		if button.Hovered() {
			if primary {
				p.Fill(r, t.AccentHover, 7)
			} else {
				p.Fill(r, t.SurfaceHover, 7)
			}
		}
	})
	button.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(color)
	}).OnClick(action)
}
