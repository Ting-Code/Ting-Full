package claw

import (
	"strings"
	"unicode/utf8"
)

// intentDigestPrompt 在真实请求上追加到系统说明（默认开启，无开关）。
// 要求先消化需求再行动，并在工具返回后对照原话核对；寒暄不追加，避免每条变慢。
const intentDigestPrompt = "先用一两句话在心里弄清：用户真正想要什么、怎样才算做完，再决定要不要调用工具、调用哪个。" +
	"不要一看到能执行的命令就立刻调用。" +
	"工具返回后，对照用户的原话检查结果是否满足请求；命令执行成功但并不是用户要的，要换办法或如实说明已经做到哪一步、还缺什么，" +
	"不要把「命令跑通」当成「请求已完成」。写入、发送等写操作仍须等用户确认。"

// needsIntentDigest 判断是否值得追加「先理解再行动」说明。寒暄/纯闲聊跳过。
func needsIntentDigest(text string) bool {
	return !isGreetingOrChitchat(text)
}

// isGreetingOrChitchat 识别寒暄、致谢和极短闲聊。带具体办事意图的短句不算寒暄。
func isGreetingOrChitchat(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return true
	}
	lower := strings.ToLower(t)
	exact := []string{
		"你好", "您好", "嗨", "哈喽", "早", "早安", "晚安", "午安",
		"在吗", "在不在", "谢谢", "多谢", "感谢", "哈哈", "嘿嘿",
		"嗯", "嗯嗯", "好的", "好", "ok", "okay", "hi", "hello", "hey",
		"bye", "再见", "拜拜",
	}
	for _, g := range exact {
		if t == g || lower == g {
			return true
		}
	}
	// 极短且不含办事动词：当作闲聊，避免「嗯呢」这类也进消化流程。
	if utf8.RuneCountInString(t) <= 4 {
		for _, a := range []string{"读", "查", "搜", "发", "写", "改", "删", "总结", "列", "打开", "更新", "帮", "看", "找", "记", "问", "报"} {
			if strings.Contains(t, a) {
				return false
			}
		}
		return true
	}
	return false
}

// simpleDirectRequest 识别极短且目标清楚的单步指令，跳过额外的理解检查模型调用。
// 「帮我查一下…」这类仍走检查，避免误伤需要澄清的请求。
func simpleDirectRequest(text string) bool {
	t := strings.TrimSpace(text)
	n := utf8.RuneCountInString(t)
	if n == 0 || n > 12 {
		return false
	}
	if strings.ContainsAny(t, "？?") {
		return false
	}
	for _, k := range []string{"先", "再", "然后", "同时", "并", "帮", "请", "一下", "之后", "接着"} {
		if strings.Contains(t, k) {
			return false
		}
	}
	return true
}
