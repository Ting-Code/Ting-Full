package claw

import (
	"strings"
	"unicode/utf8"
)

// shortPlanPrompt 只在判定为多步任务时追加到系统说明。
// 不另起进程、不拆多智能体；写操作仍走确认门。
const shortPlanPrompt = "这次请求看起来包含多步。" +
	"先用一两句编号列出简短计划（最多 3 步），再按计划调用工具；" +
	"写操作仍必须等用户确认后才算完成。单步查询或寒暄不要写计划。"

// needsShortPlan 用轻量启发式判断是否值得先要短计划。
// 故意偏严：简单「读一下某某」不触发，避免每条消息都规划。
func needsShortPlan(text string) bool {
	t := strings.TrimSpace(text)
	if utf8.RuneCountInString(t) < 10 {
		return false
	}
	stepMarks := []string{"然后", "并且", "同时", "接着", "之后", "顺便", "以及", "再给", "再把", "再发", "再写", "再总结", "先查", "先读", "先打开", "先搜索"}
	steps := 0
	for _, m := range stepMarks {
		if strings.Contains(t, m) {
			steps++
		}
	}
	actions := []string{"读", "查", "搜", "发", "写", "改", "删", "总结", "列", "打开", "更新", "追加"}
	acts := 0
	for _, a := range actions {
		if strings.Contains(t, a) {
			acts++
		}
	}
	if steps >= 2 {
		return true
	}
	return steps >= 1 && acts >= 2
}
