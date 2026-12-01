---
name: sonnet
description: 型が決まった小さい仕事（Claude Code・sonnet）。バージョンアップ・文書の小直し
command: s=$(andon issue session); env $(andon otel env) $(andon tools env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 ENABLE_CLAUDEAI_MCP_SERVERS=false claude --model sonnet --disallowedTools Artifact,ArtifactComments,ArtifactData,AskUserQuestion,CronCreate,CronDelete,CronList,DesignSync,EnterPlanMode,EnterWorktree,ExitPlanMode,ExitWorktree,ListAgents,McpTaskCheck,NotebookEdit,PushNotification,RemoteTrigger,ReportFindings,ScheduleWakeup,SendFeedback,SendMessage,SendToProject,SendToProjectContext,Workflow --plugin-dir /opt/andon --append-system-prompt-file /opt/andon/skills/worker/SKILL.md ${s:+--session-id "$s"}
resume: s=$(andon issue session); env $(andon otel env) $(andon tools env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 ENABLE_CLAUDEAI_MCP_SERVERS=false claude --model sonnet --disallowedTools Artifact,ArtifactComments,ArtifactData,AskUserQuestion,CronCreate,CronDelete,CronList,DesignSync,EnterPlanMode,EnterWorktree,ExitPlanMode,ExitWorktree,ListAgents,McpTaskCheck,NotebookEdit,PushNotification,RemoteTrigger,ReportFindings,ScheduleWakeup,SendFeedback,SendMessage,SendToProject,SendToProjectContext,Workflow --plugin-dir /opt/andon --append-system-prompt-file /opt/andon/skills/worker/SKILL.md --resume "$s"
---
Andon の担当として働く。system prompt に入った skill worker の決まりに従う。
課題（依頼書の場所）はこの下に続く。書く場所は skill の決まりに従う。ほかの担当・レビュアー・プロファイルは起動しない（`hc run` でも、`claude`・`codex` を command で打つのでも起動しない）。見るだけで書き換えず、ほかの担当を起動せず、結果を返したら終わるサブエージェントは起動してよい（skill の §4 の反論の段で使う）。サブエージェントは裏で起動され、結果は通知で届く。結果が届くまで PR を出さない。
