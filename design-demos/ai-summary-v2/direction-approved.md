# direction-approved · AI 总结弹窗 v2（整理对话 + AI 观点）

> 适用范围：`D:\code\mygo_demo` V2EX 桌面客户端（Go + mygo/ui）主题详情页的「AI 总结」弹窗。
> 本文件记录本轮（ai-summary-v2）从三方向初稿 → 方向 C → C2/C3 配色定稿的完整选择链与用户原话。

## 1. 首轮：三个完整方向

说明：按 huashu-design 三方向门，先交 3 张完整 HTML 原型 + 方向卡 + 6 格缩略图，等用户选定才进入实现。

| 方向 | 定位 | 原型 | 1440×900 截图 |
|---|---|---|---|
| A · 三联页 | 三栏并列：结论 / 摘要 / 观点平铺（编辑台风格） | `design-demos/ai-summary-v2/direction-a-triptych.html` | `design-demos/ai-summary-v2/shots/direction-a-triptych.png` |
| B · 海报结论 | 巨字结论 + 底部双栏摘要与观点（宣言海报） | `design-demos/ai-summary-v2/direction-b-poster.html` | `design-demos/ai-summary-v2/shots/direction-b-poster.png` |
| C · 页边研判 | 左侧正文式「先看结论 / 主题摘要 / 评论要点」，右侧 270px 边注栏「AI 观点」，1px 发丝线分隔 | `design-demos/ai-summary-v2/direction-c-marginalia.html` | `design-demos/ai-summary-v2/shots/direction-c-marginalia.png` |

- 六格缩略图（三方向 × 两候选，含备选）：`design-demos/ai-summary-v2/thumbs.html` → `design-demos/ai-summary-v2/shots/thumbs.png`
- 共同 spec：`design-demos/ai-summary-v2/spec.md`；方向卡：`design-demos/ai-summary-v2/directions.md`
- 窄窗口（600px）与状态截图：`shots/direction-*-narrow.png`、`shots/state-*.png`

**用户选择**：选 **方向 C「页边研判」**（页边注 + 主栏整理对话的双栏阅读结构）。

## 2. 方向 C 的配色变体（3 套）

在方向 C 版式/字体/信息层级不变的前提下，给出三套配色变体并截图：

| 变体 | 配色 | 原型 | 1440×900 截图 | 结论 |
|---|---|---|---|---|
| 原版 暖棕墨 | 暖棕底 #2b1c0a + 金 #e7b961 | `direction-c-marginalia.html` | `shots/direction-c-marginalia.png` | 留作历史对照，未选用 |
| C1 松烟墨绿 | 松烟墨绿 #101d18 + 古铜金 #e6c079 | `direction-c-pine-gold.html` | `shots/direction-c-pine-gold.png` | 备选，未选用 |
| **C2 炭墨 + 朱砂** | 底 #151413 / 头 #1e1c1a / 脚 #1c1a18 / 边注 #1f1d1a；文本 #f3f0e9、#d3cfc6；朱砂 #f08466；蓝 #9cc4f8 | `direction-c-charcoal-vermilion.html` | `shots/direction-c-charcoal-vermilion.png` | **选定为暗色主题** |
| **C3 象牙纸面 + 墨褐金** | 纸底 #f3eee2 / 头 #e9e3d4 / 脚 #e8e2d2 / 边注 #ece6d7；文本 #241e16、#3a3227；墨褐金 #875a15；蓝 #2456b8；主按钮墨黑底纸白字 | `direction-c-ivory-paper.html` | `shots/direction-c-ivory-paper.png` | **选定为亮色主题** |

- 注：最终两主题都把暖棕底改为各自配色；C3 在暗色应用壳（#18181b）里呈现为一张象牙纸面。
- 首轮配色反馈后生成的变体验证脚本 `verify_c_variants.cjs` 全部通过（780×680、居中、拖动、复位、loading、收起、关闭/重开/Esc、600px 窄屏、无 console 错误）。

## 3. 用户最终选择与修改要求（原话）

> 「c2与c3 一个选择为暗色主题，一个是亮色主题，[Image 1] 同时去除标题栏的模型名称，同时AI观点旁边的模型研判去掉这个文字，中间可以拖动」

对应修改（已落到最终 C2/C3 原型，并将同步到 Go 实现）：

1. **C2 = 暗色主题，C3 = 亮色主题**（最终只交付这两套配色；原版与 C1 仅保留为历史对照）。
2. **去掉标题栏的模型名称**：删除标题栏 `.model-chip`（`glm-5.3`）及其样式；标题栏只保留 6 点拖动柄、sparkles 图标 +「AI 总结」、右侧拖动提示与关闭按钮。
3. **去掉「AI 观点」旁的「模型研判」**：右侧边注标题只写「AI 观点」，下方保留一行「模型自己的判断，不是社区共识」。
4. **中间可以拖动**：整条标题栏（含中间空白与提示文字，按钮除外）都可按住拖动弹窗；拖动时 `grabbing` 光标、限制在视口内、双击复位。

修改后的最终截图：

- 暗色主题 C2：`design-demos/ai-summary-v2/shots/direction-c-charcoal-vermilion.png`
- 亮色主题 C3：`design-demos/ai-summary-v2/shots/direction-c-ivory-paper.png`
- 状态截图：`shots/state-direction-c-*-loading.png`、`shots/direction-direction-c-*-narrow.png`
- Go 实现真实渲染（mygo/ui 无头渲染，1440×900 / 600×900）：`shots/go-render-c2-dark.png`、`shots/go-render-c3-light.png`、`shots/go-render-narrow-dark.png`

## 4. 品味表态（记入本机品味档案）

- 配色偏好：同一套版式用**暗色 C2（炭墨 + 朱砂编辑红笔）**与**亮色 C3（象牙纸面 + 墨褐金）**成对交付，分别对应深/浅主题；不要暖棕或墨绿。
- 信息克制：标题栏不要模型名 chip；「AI 观点」标题旁不要「模型研判」之类重复修饰，保留「模型自己的判断，不是社区共识」一行即可。
- 交互：标题栏整条（尤其去掉 chip 后的中间空白）都是拖动区，双击复位。
- 设计约束沿用：780×680 弹窗、正文 ≥14px、标签 ≥12px、正文对比度 ≥4.5:1；原型文案为标注示例文本，不编造数据。
