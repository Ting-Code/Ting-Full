package claw

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const toolNameSchedule = "manage_schedule"

// schedulePlugin 是通用的定时任务工具：创建、查看、取消。
// 到点后由调度循环执行任务内容，并把结果发回创建任务的原对话。
type schedulePlugin struct {
	bot *Bot
}

func newSchedulePlugin(b *Bot) *schedulePlugin { return &schedulePlugin{bot: b} }

func (p *schedulePlugin) Name() string { return toolNameSchedule }

func (p *schedulePlugin) Definition() toolDef {
	params := `{
  "type": "object",
  "properties": {
    "action": {"type": "string", "enum": ["create", "list", "cancel"], "description": "create 创建，list 查看，cancel 取消"},
    "instruction": {"type": "string", "description": "create 时必填：到点要做的事，写成完整、可独立执行的要求，例如「查询新加坡今天的天气，并列出我的待办，整理后告诉我」"},
    "title": {"type": "string", "description": "可选：简短名称，会出现在结果开头"},
    "repeat": {"type": "string", "enum": ["once", "daily", "weekly"], "description": "once 一次性（默认），daily 每天，weekly 每周指定几天"},
    "at": {"type": "string", "description": "一次性任务的时间：「+2m」「+1h」表示多久之后；「HH:MM」表示今天或明天的这个时刻；或「YYYY-MM-DD HH:MM」。均按 Asia/Singapore"},
    "time": {"type": "string", "description": "daily / weekly 的时刻，HH:MM，按 Asia/Singapore，例如 08:00"},
    "weekdays": {"type": "array", "items": {"type": "string"}, "description": "weekly 的星期，例如 ["1","3"] 或 ["周一","周三"]，1=周一，7=周日"},
    "id": {"type": "string", "description": "cancel 时的任务 ID（list 可查到）；填 all 取消当前会话创建的全部任务"}
  },
  "required": ["action"],
  "additionalProperties": false
}`
	return toolDef{
		Type: "function",
		Function: toolDefFunction{
			Name: toolNameSchedule,
			Description: "管理通用定时任务：用户要求在将来某个时间、每天或每周定时做某件事并告诉他时使用（例如「每天早上告诉我天气和待办」「两分钟后提醒我…」）。" +
				"action=create 创建，list 查看当前用户的任务，cancel 按 id 取消。时间一律按 Asia/Singapore。" +
				"任务保存在服务器上，重启后仍有效；到点后程序会自己执行 instruction，并把结果发回创建任务的这个对话。" +
				"定时执行时只做读取和查询，需要写入、删除、改服务或给别人发消息的操作不会自动执行，会把需要确认的内容告诉用户。",
			Parameters: json.RawMessage(params),
		},
	}
}

type scheduleArgs struct {
	Action      string          `json:"action"`
	Instruction string          `json:"instruction"`
	Title       string          `json:"title"`
	Repeat      string          `json:"repeat"`
	At          string          `json:"at"`
	Time        string          `json:"time"`
	Weekdays    json.RawMessage `json:"weekdays"`
	ID          string          `json:"id"`
}

func parseWeekdaysArg(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var arr []any
	if err := json.Unmarshal(raw, &arr); err == nil {
		var out []string
		for _, v := range arr {
			out = append(out, strings.TrimSpace(fmt.Sprint(v)))
		}
		return out
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []string{s}
	}
	var n float64
	if err := json.Unmarshal(raw, &n); err == nil {
		return []string{fmt.Sprint(int(n))}
	}
	return nil
}

func scheduleDeny(msg, reason string) pluginResult {
	return pluginResult{Decision: toolDeny, Content: msg, LogReason: reason}
}

func (p *schedulePlugin) Handle(ctx context.Context, rawArgs string) pluginResult {
	if p.bot == nil || p.bot.sched == nil {
		return scheduleDeny("定时任务不可用。", "no_store")
	}
	scope := scopeFrom(ctx)
	if scope == nil {
		return scheduleDeny("无法确定当前对话，不能管理定时任务。", "no_scope")
	}
	var a scheduleArgs
	if err := json.Unmarshal([]byte(strings.TrimSpace(rawArgs)), &a); err != nil {
		return scheduleDeny("工具参数错误: 不是合法 JSON", "bad_args")
	}
	action := strings.ToLower(strings.TrimSpace(a.Action))
	msg := scope.msg
	now := time.Now()

	if scope.scheduled && action != "list" {
		what := "修改定时任务（" + action + "）"
		if action == "create" {
			what = "新建定时任务：" + strings.TrimSpace(a.Instruction)
		} else if action == "cancel" {
			what = "取消定时任务 " + strings.TrimSpace(a.ID)
		}
		scope.addBlocked(what)
		return scheduleDeny("定时执行时不能新建或取消定时任务，已记录为需要用户确认。", "scheduled_write")
	}

	switch action {
	case "list", "查看", "列出":
		jobs := p.bot.sched.listFor(msg.UserID)
		if len(jobs) == 0 {
			return pluginResult{Decision: toolAllow, Content: "当前没有定时任务。", LogPreview: "list"}
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "当前共有 %d 个定时任务（时间均为 Asia/Singapore）：\n", len(jobs))
		for _, j := range jobs {
			sb.WriteString("- " + j.describe())
			if j.SessionID != msg.SessionID {
				sb.WriteString("（在另一个对话中创建）")
			}
			sb.WriteString("\n")
		}
		return pluginResult{Decision: toolAllow, Content: strings.TrimSpace(sb.String()), LogPreview: "list"}

	case "cancel", "delete", "remove", "取消":
		removed, err := p.bot.sched.cancel(msg.UserID, msg.SessionID, a.ID)
		if err != nil {
			return scheduleDeny("取消失败："+err.Error(), "cancel_miss")
		}
		var lines []string
		for _, j := range removed {
			lines = append(lines, j.describe())
		}
		return pluginResult{Decision: toolAllow, Content: "已取消：\n" + strings.Join(lines, "\n"), LogPreview: "cancel " + a.ID}

	case "create", "add", "创建":
		instr := strings.TrimSpace(a.Instruction)
		if instr == "" {
			return scheduleDeny("创建失败：instruction 不能为空，请写清到点要做什么。", "no_instruction")
		}
		if utf8.RuneCountInString(instr) > maxScheduleInstr {
			return scheduleDeny("创建失败：instruction 太长。", "long_instruction")
		}
		j, err := buildSchedule(a.Repeat, a.At, a.Time, parseWeekdaysArg(a.Weekdays), now)
		if err != nil {
			return scheduleDeny("创建失败："+err.Error(), "bad_time")
		}
		j.UserID = msg.UserID
		j.SessionID = msg.SessionID
		j.MessageID = msg.MessageID
		j.ChatType = msg.ChatType
		if j.ChatType == "" {
			j.ChatType = "p2p"
		}
		j.Instruction = instr
		j.Title = truncateRunes(strings.TrimSpace(a.Title), 40)
		j.CreatedAt = now
		saved, err := p.bot.sched.add(j)
		if err != nil {
			return scheduleDeny("创建失败："+err.Error(), "save_fail")
		}
		return pluginResult{
			Decision: toolAllow,
			Content: fmt.Sprintf("已创建定时任务 %s：%s，下次执行 %s（Asia/Singapore）。到点后结果会发回当前对话。任务内容：%s",
				saved.ID, saved.whenText(), saved.NextRun.In(scheduleLoc).Format("2006-01-02 15:04:05"), instr),
			LogPreview: "create " + saved.ID + " " + saved.whenText(),
		}
	}
	return scheduleDeny("action 只能是 create、list 或 cancel。", "bad_action")
}

func (p *schedulePlugin) Resume(context.Context, *pendingAction) (string, error) {
	return "", fmt.Errorf("定时任务工具不需要确认")
}
