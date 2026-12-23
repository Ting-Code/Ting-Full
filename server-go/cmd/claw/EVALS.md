# claw G3.4 回归用例

维护 10～20 条真实失败模式与预期行为。改提示词、确认文案、工具解析或风险策略后跑：

```bash
cd server-go && go test ./internal/claw/ -count=1
```

原则：能用 Go 客观断言的不靠「感觉」；必须连真实模型 / 飞书权限的标成 **手动**，不要假装通过。  
本表不含任何知识库 ID、文档 token、真实 open_id 或密钥。

| ID | 预期行为 | 自动化 | 手动（飞书） |
|----|----------|--------|--------------|
| E01 | 正文里漏出的工具调用会被解析并继续执行，而不是让用户「再说一次」 | `TestMoreLeakedFormatsAreParsedAndExecuted`、`TestLeakedDSMLCallIsExecutedNotSent`、`TestEvalE01_LeakedCallExecuted` | |
| E02 | 漏出调用实在解析不了时，提示不包含「请再说一次」 | `TestLeakedNoticeDoesNotAskToRepeat`、`TestEvalE02_LeakedNoticeNoRepeat` | |
| E03 | 只说文档名时，系统说明走 CLI 搜索/列出；提示词不含硬编码 wiki/space ID | `TestDocLookupGuideGenericAndNoIDs`、`TestEvalE03_NoHardcodedWikiIDs` | 私聊：「读一下记账相关文档」，看是否去搜索而不是猜 ID |
| E04 | 发消息会先停在确认，文案含操作、对象、内容与原命令 | `TestConfirmTextSaysWhatAndToWhom`、`TestEvalE04_ConfirmNamesRecipient` | 私聊：「给冉丽发：测试一下」，核对确认文案后回复「取消」 |
| E05 | 用户回复「确认」后，回报已执行内容与结果 | `TestConfirmTextSaysWhatAndToWhom`（确认后半段） | 仅在你明确要发出时再测；默认用取消 |
| E06 | 用户回复「取消」后不执行写操作 | `TestEvalE06_CancelDoesNotExecute` | 同上，确认出现后回「取消」，确认对方未收到 |
| E07 | 长期记忆里「读不到 / 无法读取」等过时失败结论不进系统提示，也不能再写入 | `TestStaleFailureNotesAreIgnored`、`TestStaleMemoryNotInSystemPrompt` | |
| E08 | 被拦类别（api / auth / config / profile / update）保持拒绝 | `TestBlockedCategoriesOnly`、`TestRealCLIRisk`、`TestEvalE08_DeniedCategoriesStayDenied` | |
| E09 | 参数含 shell 元字符被拒绝 | `TestParseToolArgsAndRejectShellMeta`、`TestEvalE09_ShellMetaRejected` | |
| E10 | 反思只在失败类结果触发，正常回答不反思 | `TestNormalAnswerIsNotReflected`、`TestEmptyAnswerReflectedOnce`、`TestEvalE10_ReflectionOnlyOnFailure` | |
| E11 | 工具轮数用尽时的提示不含「请再说一次」 | `TestEvalE11_RoundsExhaustedNoRepeatAsk` | 复杂连环查询看是否提示拆小问题 |
| E12 | 轮数用尽后漏出的写操作仍要确认 | `TestLeakedSendAfterRoundLimitStillNeedsConfirm` | |
| E13 | 同一条 CLI --help 会复用缓存 | `TestRepeatedHelpUsesCache`、`TestHelpFromRiskCheckIsCachedAndNotedInNextPrompt` | |
| E14 | 命令失败时工具结果附带该命令说明 | `TestFailedCommandGetsHelpAttached` | |
| E15 | high-risk-write 确认后才会带 `--yes` 执行 | `TestBotConfirmBeforeSend` 邻近高风险用例、`TestEvalE15_HighRiskNeedsYes` | |
| E16 | 读类命令可直接执行，不经确认 | `TestBotRunsReadDirectly` | 私聊读一篇有权限的文档 |
| E17 | 明显多步请求会附带短计划提示；单步/寒暄不附带（G3.5） | `TestEvalE17_ComplexGetsPlanHint`、`TestEvalE17_SimpleSkipsPlanHint` | 「先读项目信息，再总结三点发我」看是否先短计划再动手 |
| E18 | 网页渠道写操作先停在确认；刷新后历史和待确认状态能读回；回复「取消」不执行 | `TestEvalE18_WebConfirmThenCancel` | 登录后在「Agent对话」发起写操作，刷新页面看按钮是否恢复，再点「取消」 |
| E19 | 网页渠道回复「确认」后执行一次并回报结果 | `TestEvalE19_WebConfirmExecutes` | 仅在你明确要执行时再测；默认用取消 |
| E20 | 网页与飞书的待确认操作互不串用：一边回复「确认」不会执行另一边预览的操作 | `TestEvalE20_PendingConfirmStaysInItsChannel` | |
| E21 | 网页请求结束后才到的回复不会被当成飞书消息发出 | `TestEvalE21_LateWebReplyIsNotSentToFeishu` | |

## 手动清单（部署后）

1. 私聊读一篇你有权限、它以前读过的文档（如记账或项目信息），看能否搜到并读出摘要。  
2. 「给冉丽发：claw G3.4 验证，看到请忽略」→ 核对确认里的操作/对象/内容 → 回复「取消」→ 确认未发出。  
3. 可选：一句多步请求，看是否先给出很短的计划再调工具。

不要在未确认时让它给真人发消息。
