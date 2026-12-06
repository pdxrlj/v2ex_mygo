package components

// replyEmojis are the Unicode emoji the reply composer offers. V2EX stores
// them as plain text, so they need no picture host: the site shows them as
// they are, with no upload and no trusted host involved. A few
// V2EX-favorite meme faces sit beside the usual ones.
var replyEmojis = []string{
	// Faces and memes.
	"😀", "😄", "😁", "😂", "🤣", "😊", "😍", "🥰", "😘", "😎", "🤔", "🤨",
	"😅", "😋", "😢", "😭", "😤", "😡", "😱", "🤯", "🥳", "😴", "🙄", "😬",
	"😳", "🤡", "💀", "👻", "🤖", "🙈", "🙉", "🙊", "💩", "🐔", "👀",

	// Gestures.
	"👍", "👎", "👌", "✌️", "🤞", "👏", "🙌", "🙏", "💪", "👋", "🤝", "🙇",

	// Hearts and marks.
	"❤️", "🧡", "💛", "💚", "💙", "💜", "🖤", "💔", "💯", "✅", "❌", "⭐",

	// Things and nature.
	"🔥", "✨", "🎉", "🍀", "🌹", "☕", "🍺", "🍉", "🎂", "🚀", "💡", "📌",

	// Animals.
	"🐶", "🐱", "🐭", "🐰", "🦊", "🐻", "🐼", "🐯", "🦁", "🐮", "🐷", "🐸",
}

// pictureEmoji is one of the popular image emojis V2EX users post. V2EX
// auto-embeds bare picture links only from a few trusted hosts, and Imgur
// (i.imgur.com) is one of them, so these need no Markdown. url is the
// low-resolution file the site embeds at about the size of its words, and
// preview is the sharper file the picker draws.
type pictureEmoji struct {
	name    string
	url     string
	preview string
}

// replyPictureEmojis mirrors the popular Bilibili and Xiaohongshu picture
// emojis V2EX users know. Names and links follow the community list kept by
// V2EX Polish; every link lives on i.imgur.com, one of the hosts V2EX
// embeds without Markdown.
var replyPictureEmojis = []pictureEmoji{
	// Bilibili.
	{"脱单doge", "https://i.imgur.com/L62ZP7V.png", "https://i.imgur.com/3mPhudo.png"},
	{"doge", "https://i.imgur.com/agAJ0Rd.png", "https://i.imgur.com/HZL0hOa.png"},
	{"辣眼睛", "https://i.imgur.com/n119Wvk.png", "https://i.imgur.com/A5WXoZJ.png"},
	{"疑惑", "https://i.imgur.com/U3hKhrT.png", "https://i.imgur.com/3gCygBS.png"},
	{"捂脸", "https://i.imgur.com/14cwgsI.png", "https://i.imgur.com/fLp3t8s.png"},
	{"哦呼", "https://i.imgur.com/km62MY2.png", "https://i.imgur.com/CXXgF4E.png"},
	{"傲娇", "https://i.imgur.com/TkdeN49.png", "https://i.imgur.com/m7IlCrD.png"},
	{"思考", "https://i.imgur.com/MAyk5GN.png", "https://i.imgur.com/eRJTCx7.png"},
	{"吃瓜", "https://i.imgur.com/Ug1iMq4.png", "https://i.imgur.com/Gy3nwkC.png"},
	{"无语", "https://i.imgur.com/e1q9ScT.png", "https://i.imgur.com/wMfcBqD.png"},
	{"大哭", "https://i.imgur.com/YGIx7lh.png", "https://i.imgur.com/SNHJxtv.png"},
	{"酸了", "https://i.imgur.com/5FDsp6L.png", "https://i.imgur.com/wnQBodT.png"},
	{"打call", "https://i.imgur.com/pmNOo2w.png", "https://i.imgur.com/4GfTlV0.png"},
	{"歪嘴", "https://i.imgur.com/XzEYBoY.png", "https://i.imgur.com/84ycU43.png"},
	{"星星眼", "https://i.imgur.com/2spsghH.png", "https://i.imgur.com/oEIJRru.png"},
	{"OK", "https://i.imgur.com/6DMydmQ.png", "https://i.imgur.com/PE2dyjY.png"},
	{"跪了", "https://i.imgur.com/TYtySHv.png", "https://i.imgur.com/0pjsMf0.png"},
	{"响指", "https://i.imgur.com/Ac88cMm.png", "https://i.imgur.com/nkoevMu.png"},
	{"调皮", "https://i.imgur.com/O6ZZSLk.png", "https://i.imgur.com/ggHTLzH.png"},
	{"笑哭", "https://i.imgur.com/NIvxivj.png", "https://i.imgur.com/h8edr5G.png"},
	{"嗑瓜子", "https://i.imgur.com/rjR4rdr.png", "https://i.imgur.com/GMzq0tq.png"},
	{"喜极而泣", "https://i.imgur.com/N9E3iZ2.png", "https://i.imgur.com/L1N27tb.png"},
	{"惊讶", "https://i.imgur.com/aptfuiN.png", "https://i.imgur.com/cuzxGOI.png"},
	{"给心心", "https://i.imgur.com/4aXVwxJ.png", "https://i.imgur.com/q663Mor.png"},
	{"呆", "https://i.imgur.com/c1Q76Cd.png", "https://i.imgur.com/xMXlmxm.png"},

	// Xiaohongshu.
	{"哭惹", "https://i.imgur.com/HgxsUD2.png", "https://i.imgur.com/0aOdQJd.png"},
	{"哇", "https://i.imgur.com/OZySWIG.png", "https://i.imgur.com/ngoi2I6.png"},
	{"汗颜", "https://i.imgur.com/jrVZoLi.png", "https://i.imgur.com/O8alqc1.png"},
	{"害羞", "https://i.imgur.com/OVQjxIr.png", "https://i.imgur.com/1PeoVR5.png"},
	{"萌萌哒", "https://i.imgur.com/Ue1kikn.png", "https://i.imgur.com/vOHzwus.png"},
	{"偷笑", "https://i.imgur.com/aF7QiE5.png", "https://i.imgur.com/WneGpK9.png"},
	{"买爆", "https://i.imgur.com/2JhZFtb.png", "https://i.imgur.com/za9t585.png"},
	{"色色", "https://i.imgur.com/ZA1jRv1.png", "https://i.imgur.com/mEGRKJy.png"},
	{"抠鼻", "https://i.imgur.com/pYtTFnj.png", "https://i.imgur.com/ErnQrMJ.png"},
	{"黑薯问号", "https://i.imgur.com/aCjmFLD.png", "https://i.imgur.com/i4Wgtyv.png"},
	{"扶墙", "https://i.imgur.com/RV7y6tR.png", "https://i.imgur.com/PjhjZsJ.png"},
	{"鄙视", "https://i.imgur.com/LaO5dh3.png", "https://i.imgur.com/StrGaFx.png"},
	{"蹲", "https://i.imgur.com/t876WSv.png", "https://i.imgur.com/jdTq0YI.png"},
	{"庆祝", "https://i.imgur.com/wQw2kD0.png", "https://i.imgur.com/lx6jrkm.png"},
	{"六", "https://i.imgur.com/JqoC4L5.png", "https://i.imgur.com/cUVWKc2.png"},
	{"可", "https://i.imgur.com/I70yy88.png", "https://i.imgur.com/nRgXwUT.png"},
	{"加一", "https://i.imgur.com/hpVvbVh.png", "https://i.imgur.com/abBCCK9.png"},
}

// replyPictureEmojiText is what a picture emoji puts in the draft: the bare
// address with a space on both sides, which V2EX needs to embed it rather
// than link it.
func replyPictureEmojiText(url string) string {
	return " " + url + " "
}
