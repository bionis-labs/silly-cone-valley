import type { EngineSetting, EngineSettings } from "../api.ts";

const live = ["model_fast", "model_deep", "max_live", "breakers", "chrome", "cli_updates", "skill_updates"];

const entry = (group: string, key: string, label: string, value: string, variable: string): EngineSetting =>
  live.includes(key) ? { group, key, label, value, variable, source: "default", editable: true, input: value } : { group, key, label, value, variable, source: "default", editable: false };

export const engineSettings: EngineSettings = {
  entries: [
    entry("Models", "model_host", "Host model", "opus", "SCV_MODEL_HOST"),
    entry("Models", "model_builder", "Builder model", "sonnet", "SCV_MODEL_BUILDER"),
    entry("Models", "model_reviewer", "Reviewer model", "opus", "SCV_MODEL_REVIEWER"),
    entry("Models", "model_fast", "Fast model", "haiku", "SCV_MODEL_FAST"),
    entry("Context windows", "window_host", "Host window", "The CLI's own window", "SCV_WINDOW_HOST"),
    entry("Context windows", "window_builder", "Builder window", "200000 tokens", "SCV_WINDOW_BUILDER"),
    entry("Context windows", "window_reviewer", "Reviewer window", "The CLI's own window", "SCV_WINDOW_REVIEWER"),
    entry("Memory", "memory_builder", "Builder memory", "on", "SCV_BUILDER_MEMORY"),
    entry("Memory", "memory_reviewer", "Reviewer memory", "on", "SCV_REVIEWER_MEMORY"),
    entry("Memory", "memory_research", "Research memory", "off", "SCV_RESEARCH_MEMORY"),
    entry("Memory", "compact_builder", "Builder compaction", "on", "SCV_BUILDER_COMPACT"),
    entry("Safety", "breakers", "Circuit breakers", "on", "SCV_BREAKERS"),
    entry("Browser", "chrome", "Use my Chrome", "off", "SCV_CHROME"),
    entry("Updates", "cli_updates", "Update CLIs automatically", "on", "SCV_CLI_UPDATES"),
    entry("Updates", "skill_updates", "Update skills automatically", "on", "SCV_SKILL_UPDATES"),
    entry("Standup", "standup_at", "Standup time", "09:00", "SCV_STANDUP_AT"),
    entry("Standup", "quiet_hours", "Quiet hours", "none", "SCV_QUIET_HOURS"),
    entry("Standup", "standup_lede", "Host lede", "on", "SCV_STANDUP_LEDE"),
    entry("Logging", "log_level", "Log level", "info", "SCV_LOG_LEVEL"),
  ],
};

export const notifySnapshot = (disabled: string[] = [], quiet = "") => ({ kinds: ["approval", "plan", "ship", "task", "room", "hire", "lane", "github", "done"], disabled, quiet });
