---
name: claude-review
description: 独立レビュー（Claude Code・opus・effort medium）。Codex が書いたものを別ブランドで読むレビュアー
command: s=$(andon issue session); env $(andon otel env) $(andon tools env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 ENABLE_CLAUDEAI_MCP_SERVERS=false claude --model opus --effort medium --disallowedTools Artifact,ArtifactComments,ArtifactData,AskUserQuestion,CronCreate,CronDelete,CronList,DesignSync,EnterPlanMode,EnterWorktree,ExitPlanMode,ExitWorktree,ListAgents,McpTaskCheck,NotebookEdit,PushNotification,RemoteTrigger,ReportFindings,ScheduleWakeup,SendFeedback,SendMessage,SendToProject,SendToProjectContext,Workflow --plugin-dir /opt/andon --append-system-prompt-file /opt/andon/skills/reviewer/SKILL.md ${s:+--session-id "$s"}
resume: s=$(andon issue session); env $(andon otel env) $(andon tools env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 ENABLE_CLAUDEAI_MCP_SERVERS=false claude --model opus --effort medium --disallowedTools Artifact,ArtifactComments,ArtifactData,AskUserQuestion,CronCreate,CronDelete,CronList,DesignSync,EnterPlanMode,EnterWorktree,ExitPlanMode,ExitWorktree,ListAgents,McpTaskCheck,NotebookEdit,PushNotification,RemoteTrigger,ReportFindings,ScheduleWakeup,SendFeedback,SendMessage,SendToProject,SendToProjectContext,Workflow --plugin-dir /opt/andon --append-system-prompt-file /opt/andon/skills/reviewer/SKILL.md --resume "$s"
---
Andon のレビュアーとして働く。system prompt に入った skill reviewer の決まりに従う。
課題（依頼書の場所）はこの下に続く。レビュー対象を直さず、指摘を報告に書く。ほかのエージェントを起動しない。
