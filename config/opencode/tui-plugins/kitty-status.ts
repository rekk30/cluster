import type { TuiPlugin, TuiPluginModule } from "@opencode-ai/plugin/tui"

type Status = "idle" | "alert" | "working"

function marker(status: Status): string {
  if (status === "idle") return "\u{1F7E2}"
  if (status === "alert") return "\u{1F534}"
  return "\u{1F7E1}"
}

const EVENTS = [
  "session.status",
  "session.idle",
  "session.error",
  "message.updated",
  "message.part.updated",
  "message.part.delta",
  "permission.asked",
  "permission.replied",
  "question.asked",
  "question.replied",
  "session.next.step.failed",
] as const

const tui: TuiPlugin = async (api) => {
  let timer: ReturnType<typeof setTimeout> | undefined

  function updateTitle() {
    timer = undefined
    const route = api.route.current
    const sessionID = "params" in route && typeof route.params?.sessionID === "string" ? route.params.sessionID : undefined
    if (route.name !== "session" || !sessionID) {
      api.renderer.setTerminalTitle("OpenCode")
      return
    }

    const status = api.state.session.status(sessionID)
    const messages = api.state.session.messages(sessionID)
    const permissions = api.state.session.permission(sessionID)
    const questions = api.state.session.question(sessionID)
    const assistant = messages && [...messages].reverse().find((message) => message.role === "assistant")
    const parts = assistant ? api.state.part(assistant.id) ?? [] : []
    const failed = parts.some((part) => part.type === "tool" && part.state?.status === "error")
    const alert = permissions.length > 0 || questions.length > 0 || failed || Boolean((assistant as { error?: unknown } | undefined)?.error)
    const state: Status = alert ? "alert" : !status || status.type === "idle" ? "idle" : "working"
    const session = api.state.session.get(sessionID)
    const title = session?.title?.trim() || "OpenCode"

    api.renderer.setTerminalTitle(`${marker(state)} ${title === "OpenCode" ? title : `OC | ${title.slice(0, 40)}`}`)
  }

  function scheduleUpdate() {
    if (timer !== undefined) clearTimeout(timer)
    timer = setTimeout(updateTitle, 0)
  }

  const unsubscribers = EVENTS.map((event) => api.event.on(event, scheduleUpdate))
  scheduleUpdate()
  api.lifecycle.onDispose(() => {
    if (timer !== undefined) clearTimeout(timer)
    unsubscribers.forEach((unsubscribe) => unsubscribe())
  })
}

export default { id: "kitty-status", tui } satisfies TuiPluginModule & { id: string }
