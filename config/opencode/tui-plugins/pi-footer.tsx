/** @jsxImportSource @opentui/solid */
import type { TuiPlugin, TuiPluginModule } from "@opencode-ai/plugin/tui"
// OpenCode's TUI loader resolves local runtime imports through dynamic import.
const { createTracker } = await import("./tps-tracker.ts")

const EVENTS = [
  "session.status",
  "session.idle",
  "session.error",
  "session.created",
  "session.updated",
  "session.next.prompted",
  "message.updated",
  "message.removed",
  "message.part.updated",
  "message.part.delta",
  "permission.asked",
  "permission.replied",
  "question.asked",
  "question.replied",
  "todo.updated",
  "vcs.branch.updated",
] as const

function compact(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return "0"
  if (value < 1_000) return Math.round(value).toString()
  if (value < 10_000) return `${(value / 1_000).toFixed(1)}k`
  if (value < 1_000_000) return `${Math.round(value / 1_000)}k`
  if (value < 10_000_000) return `${(value / 1_000_000).toFixed(1)}M`
  return `${Math.round(value / 1_000_000)}M`
}

function shorten(value: string, limit: number): string {
  const clean = value.replace(/\p{Cc}/gu, " ").replace(/\s+/g, " ").trim()
  return clean.length <= limit ? clean : `${clean.slice(0, Math.max(1, limit - 1))}…`
}

function shortCwd(cwd: string): string {
  const value = cwd
  if (value.length <= 24) return value
  const parts = value.split("/").filter(Boolean)
  return `${value.startsWith("~") ? "~/" : ""}…/${parts.slice(-2).join("/")}`
}

type RenderableNode = {
  parent?: RenderableNode | null
  visible?: boolean
  plainText?: string
  setText?: (value: string) => void
  getChildren?: () => RenderableNode[]
}

function nodeText(root: RenderableNode): string {
  const own = typeof root.plainText === "string" ? root.plainText.trim() : ""
  if (own) return own
  return (root.getChildren?.() ?? []).map(nodeText).filter(Boolean).join(" ")
}

function promptMetadata(root: RenderableNode | undefined): string | undefined {
  if (!root) return
  const stack = [root]
  while (stack.length > 0) {
    const node = stack.pop()!
    const children = node.getChildren?.() ?? []
    if (typeof node.setText === "function" && "plainText" in node) {
      const siblings = node.parent?.getChildren?.() ?? []
      const metadata = siblings.find((item) => item !== node)
      if (!metadata) return
      const text = nodeText(metadata)
      if (metadata.visible !== false) metadata.visible = false
      const prompt = node.parent?.parent?.parent
      const status = prompt?.getChildren?.().at(-1)
      if (status && status !== node.parent?.parent && status.visible !== false) status.visible = false
      return text || undefined
    }
    stack.push(...children)
  }
}

const tui: TuiPlugin = async (api) => {
  let left: { content: string } | undefined
  let right: { content: string } | undefined
  let promptRoot: RenderableNode | undefined
  let promptAgent: string | undefined
  let promptModelText: string | undefined
  let lastMetadata: string | undefined
  let cachedModelText: string | undefined
  let cachedPromptModel: { id: string; providerID: string; variant?: string } | undefined
  let dirty = true
  const selectedAgents = new Map<string, string>()
  const selectedModels = new Map<string, { id: string; providerID: string; variant?: string }>()
  const trackers = new Map<string, ReturnType<typeof createTracker>>()
  const partTypes = new Map<string, string>()
  const finishedSteps = new Set<string>()

  function trackerFor(id: string) {
    let tracker = trackers.get(id)
    if (!tracker) {
      tracker = createTracker()
      trackers.set(id, tracker)
    }
    return tracker
  }

  function resolvePromptModel() {
    if (!promptModelText) return
    if (promptModelText === cachedModelText) return cachedPromptModel

    cachedModelText = promptModelText
    cachedPromptModel = undefined
    const text = promptModelText.toLowerCase()
    let longestName = -1

    for (const provider of api.state.provider) {
      for (const [id, info] of Object.entries(provider.models)) {
        if (
          info.name.length > longestName &&
          (text.includes(info.name.toLowerCase()) || text.includes(id.toLowerCase()))
        ) {
          longestName = info.name.length
          cachedPromptModel = { id, providerID: provider.id, variant: undefined }
        }
      }
    }

    return cachedPromptModel
  }

  function values() {
    const route = api.route.current
    const id = "params" in route && typeof route.params?.sessionID === "string" ? route.params.sessionID : undefined
    if (route.name !== "session" || !id) return { left: "BUILD", right: "OpenCode" }

    const session = api.state.session.get(id)
    const messages = api.state.session.messages(id)
    const assistants = messages.filter((message) => message.role === "assistant")
    const latest = assistants.at(-1)
    const latestUsage = assistants.findLast((message) => message.tokens.output > 0) ?? latest
    const latestUser = messages.findLast((message) => message.role === "user")
    const totals = session?.tokens ?? assistants.reduce(
      (sum, message) => {
        sum.input += message.tokens.input
        sum.output += message.tokens.output
        sum.cache.read += message.tokens.cache.read
        sum.cache.write += message.tokens.cache.write
        return sum
      },
      { input: 0, output: 0, reasoning: 0, cache: { read: 0, write: 0 } },
    )

    const promptModel = resolvePromptModel()
    const userModel = latestUser ? {
      id: latestUser.model.modelID,
      providerID: latestUser.model.providerID,
      variant: latestUser.model.variant,
    } : undefined
    const model = promptModel ?? selectedModels.get(id) ?? userModel ?? session?.model ?? (latest ? { id: latest.modelID, providerID: latest.providerID, variant: latest.variant } : undefined)
    const contextProvider = latestUsage
      ? api.state.provider.find((item) => item.id === latestUsage.providerID)
      : model ? api.state.provider.find((item) => item.id === model.providerID) : undefined
    const contextModel = latestUsage?.modelID ?? model?.id
    const modelInfo = contextModel ? contextProvider?.models[contextModel] : undefined
    const window = modelInfo?.limit.context ?? 0
    const prompt = latestUsage
      ? latestUsage.tokens.input + latestUsage.tokens.output + latestUsage.tokens.reasoning + latestUsage.tokens.cache.read + latestUsage.tokens.cache.write
      : 0
    const percent = window > 0 ? Math.round((prompt / window) * 100) : undefined
    const cachePrompt = latestUsage ? latestUsage.tokens.input + latestUsage.tokens.cache.read + latestUsage.tokens.cache.write : 0
    const cacheHit = cachePrompt > 0 && latestUsage ? `${((latestUsage.tokens.cache.read / cachePrompt) * 100).toFixed(1)}%` : "—"
    const todos = api.state.session.todo(id)
    const done = todos.filter((todo) => todo.status === "completed").length
    const tracker = trackers.get(id)
    const speed = tracker?.state()
    const pp = speed?.isPrefilling ? "…" : tracker?.formatSpeed(speed?.ppSpeed ?? null) ?? "--"
    const tg = speed?.isGenerating
      ? `${tracker?.formatSpeed(tracker.liveTgSpeed()) ?? "--"}~`
      : tracker?.formatSpeed(speed?.tgSpeed ?? null) ?? "--"
    const agent = promptAgent ?? selectedAgents.get(id) ?? latestUser?.agent ?? session?.agent ?? "build"
    const mode = shorten(agent.toUpperCase(), 16)
    const branch = api.state.vcs?.branch ?? "-"
    const title = shorten(session?.title?.trim() || `new#${id.slice(-4)}`, 32)
    const modelName = shorten(model?.id ?? "no-model", 28)
    const thinking = model?.variant ?? latest?.variant ?? ""

    return {
      left: `${mode} │ ${shortCwd(session?.directory ?? api.state.path.directory)} │ ${shorten(branch, 18)} │ ${title}`,
      right: `${modelName}${thinking ? ` ${thinking}` : ""} │ ${percent ?? "?"}%/${compact(window)} │ ↑${compact(totals.input)} ↓${compact(totals.output)} R${compact(totals.cache.read)} CH${cacheHit} │ PP ${pp} TG ${tg} tok/s │ ✓${done}/${todos.length}`,
    }
  }

  function update() {
    const metadata = promptMetadata(promptRoot)
    if (metadata !== lastMetadata) {
      lastMetadata = metadata
      if (metadata) {
        const agent = metadata.split(/\s*·\s*/, 1)[0]?.trim()
        if (agent) promptAgent = agent
        promptModelText = metadata
      }
      dirty = true
    }
    if (!dirty && ![...trackers.values()].some((tracker) => tracker.state().isGenerating)) return

    dirty = false
    const value = values()
    if (left && left.content !== value.left) left.content = value.left
    if (right && right.content !== value.right) right.content = value.right
  }

  function schedule() {
    dirty = true
  }

  api.slots.register({
    slots: {
      session_prompt(_ctx, value) {
        const Prompt = api.ui.Prompt
        return (
          <box ref={(root: RenderableNode) => { promptRoot = root; schedule() }} width="100%">
            <Prompt
              sessionID={value.session_id}
              visible={value.visible}
              disabled={value.disabled}
              onSubmit={value.on_submit}
              ref={value.ref}
            />
          </box>
        )
      },
      app_bottom(ctx) {
        const colors = ctx.theme.current
        const initial = values()
        return (
          <box width="100%" flexDirection="row" justifyContent="space-between" flexShrink={0} paddingLeft={1} paddingRight={1}>
            <text ref={(value: { content: string }) => { left = value }} fg={colors.textMuted} flexShrink={1}>{initial.left}</text>
            <text ref={(value: { content: string }) => { right = value }} fg={colors.textMuted} flexShrink={0}>{initial.right}</text>
          </box>
        )
      },
    },
  })

  const unsubscribers = EVENTS.map((event) => api.event.on(event, schedule))
  unsubscribers.push(
    api.event.on("message.part.updated", (event) => {
      const part = event.properties.part
      partTypes.set(part.id, part.type)
      if (part.type === "step-start") trackerFor(part.sessionID).startGeneration()
      if (part.type === "step-finish" && !finishedSteps.has(part.id)) {
        finishedSteps.add(part.id)
        trackerFor(part.sessionID).endGeneration(
          part.tokens.input, part.tokens.output, part.tokens.cache.read, part.tokens.reasoning,
        )
      }
      schedule()
    }),
    api.event.on("message.part.delta", (event) => {
      const { sessionID, partID, field, delta } = event.properties
      if (field !== "text" || partTypes.get(partID) !== "text") return
      const tracker = trackerFor(sessionID)
      if (!tracker.state().isGenerating) return
      tracker.onFirstToken()
      tracker.addDeltaChars(delta.length)
      schedule()
    }),
    api.event.on("message.updated", (event) => {
      const info = event.properties.info
      if (info.role !== "assistant" || !info.time.completed) return
      const tracker = trackers.get(info.sessionID)
      if (!tracker?.state().isGenerating) return
      tracker.endGeneration(info.tokens.input, info.tokens.output, info.tokens.cache.read, info.tokens.reasoning)
      schedule()
    }),
    api.event.on("session.status", (event) => {
      const { sessionID, status } = event.properties
      // ponytail: step-start owns timing; idle only stops a missing finish.
      const tracker = trackers.get(sessionID)
      if (status.type === "idle" && tracker?.state().isGenerating) {
        tracker.endGeneration(0, tracker.state().liveOutputChars, 0)
      }
      schedule()
    }),
    api.event.on("session.next.agent.switched", (event) => {
      selectedAgents.set(event.properties.sessionID, event.properties.agent)
      schedule()
    }),
    api.event.on("session.next.model.switched", (event) => {
      selectedModels.set(event.properties.sessionID, event.properties.model)
      schedule()
    }),
  )
  const refresh = setInterval(update, 100)
  schedule()
  api.lifecycle.onDispose(() => {
    clearInterval(refresh)
    unsubscribers.forEach((unsubscribe) => unsubscribe())
    trackers.forEach((tracker) => {
      if (tracker.state().isGenerating) tracker.endGeneration(0, 0, 0)
    })
  })
}

export default { id: "pi-footer", tui } satisfies TuiPluginModule & { id: string }
