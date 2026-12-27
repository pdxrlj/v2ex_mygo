# V2EX Desktop

面向 Windows 的 V2EX 桌面客户端，使用 Go + [MyGo](https://github.com/egoist/mygo) 原生 UI 编写，支持深色 / 浅色外观。

[![Release](https://img.shields.io/github/v/release/pdxrlj/v2ex_mygo?label=release)](https://github.com/pdxrlj/v2ex_mygo/releases/latest)

## 界面

| 节点浏览 | 主题详情 |
| --- | --- |
| ![节点浏览](docs/screenshots/main.png) | ![主题详情](docs/screenshots/topic.png) |

| 热议主题 | 浏览记录 |
| --- | --- |
| ![热议主题](docs/screenshots/hot.png) | ![浏览记录](docs/screenshots/history.png) |

## 功能

- **节点与主题**：浏览全站节点，支持搜索、置顶、拖动排序和收藏；查看节点最新主题并自动加载下一页；独立窗口阅读主题与回复，支持 Markdown、图片、表情、楼中楼会话分组树线、内联 `@用户 #楼层` 与目标楼层跳转链接；用户头像统一为圆角方形；已看过的主题在各列表中自动压暗便于筛选未读。
- **发现与回顾**：侧栏内置「热议主题」与「浏览记录」，自动记录看过的主题，展示发帖人头像、节点和访问时间；支持全站主题搜索。
- **互动提醒**：网页登录后可直接回复主题；消息通知带未读角标；最多订阅 5 个主题，有新回复时弹窗提醒。
- **AI 总结**：在「系统设置 → AI 模型」配置 OpenAI 兼容服务地址、API Key 与模型，支持一键获取可用模型并缓存；主题详情点击彩色动态 AI 图标即可生成「先看结论」「主题摘要」「评论要点」与右侧「AI 观点」边注栏，支持折叠评论要点、拖动标题栏与双击复位；加载时显示骨架占位动画；生成结果自动持久化缓存，重新打开直接复用，点击「重新生成」才重新调用模型。API Key 经 Windows DPAPI 加密保存。
- **签到与金币**：侧栏常驻金币余额与今日签到卡片，支持每日自动签到。
- **桌面体验**：侧栏可收起为图标栏，分栏宽度与置顶区高度可拖动并记忆；关闭窗口后驻留系统托盘；支持开机启动、深色 / 浅色外观、代理设置和应用内更新。

## 下载

前往 [Releases](https://github.com/pdxrlj/v2ex_mygo/releases/latest) 下载安装版或绿色版。首次启动后在「系统设置」中配置 V2EX Token；网页登录、回复和签到功能需要系统已安装 WebView2 Runtime；AI 总结需在设置中配置兼容 OpenAI 接口的服务。
