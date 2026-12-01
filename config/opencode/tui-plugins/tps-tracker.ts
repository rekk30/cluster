// Tracker from @jimicze-opencode/opencode-tps 0.1.0 (MIT).
// Local source avoids OpenCode's node_modules JSX runtime resolution failure.
import { createSignal } from "solid-js"

interface TpsState {
  isGenerating: boolean
  isPrefilling: boolean
  startTime: number | null
  firstTokenTime: number | null
  liveOutputChars: number
  ppSpeed: number | null
  tgSpeed: number | null
  sessionInputTokens: number
  sessionOutputTokens: number
  sessionCacheTokens: number
  sessionReasoningTokens: number
}

export const createTracker = (options: { liveIntervalMs?: number } = {}) => {
  const rawIntervalMs = options.liveIntervalMs ?? 150
  const intervalMs = Number.isFinite(rawIntervalMs) && rawIntervalMs >= 50 ? rawIntervalMs : 50
  const [state, setState] = createSignal<TpsState>({
    isGenerating: false,
    isPrefilling: false,
    startTime: null,
    firstTokenTime: null,
    liveOutputChars: 0,
    ppSpeed: null,
    tgSpeed: null,
    sessionInputTokens: 0,
    sessionOutputTokens: 0,
    sessionCacheTokens: 0,
    sessionReasoningTokens: 0,
  })
  const [liveTgSpeed, setLiveTgSpeed] = createSignal<number | null>(null)
  let intervalId: ReturnType<typeof setInterval> | null = null

  const startGeneration = () => {
    if (state().isGenerating) return
    if (intervalId) {
      clearInterval(intervalId)
      intervalId = null
    }
    setState(prev => ({
      ...prev,
      isGenerating: true,
      isPrefilling: true,
      startTime: Date.now(),
      firstTokenTime: null,
      liveOutputChars: 0,
      ppSpeed: null,
      tgSpeed: null,
    }))
    intervalId = setInterval(() => {
      const s = state()
      if (!s.isGenerating || !s.firstTokenTime) {
        setLiveTgSpeed(null)
        return
      }
      const elapsed = (Date.now() - s.firstTokenTime) / 1000
      if (elapsed > 0 && s.liveOutputChars > 0) {
        // Upstream uses characters as an approximate live token count.
        setLiveTgSpeed(s.liveOutputChars / elapsed)
      }
    }, intervalMs)
  }

  const onFirstToken = () => {
    if (state().firstTokenTime !== null) return
    setState(prev => ({ ...prev, isPrefilling: false, firstTokenTime: Date.now() }))
  }

  const addDeltaChars = (count: number) => {
    if (!Number.isFinite(count) || count <= 0 || !state().isGenerating) return
    setState(prev => ({ ...prev, liveOutputChars: prev.liveOutputChars + count }))
  }

  const accumulateTokens = (inputTokens: number, outputTokens: number, cacheRead: number, reasoningTokens?: number) => {
    const safeInput = Number.isFinite(inputTokens) && inputTokens >= 0 ? inputTokens : 0
    const safeOutput = Number.isFinite(outputTokens) && outputTokens >= 0 ? outputTokens : 0
    const safeCache = Number.isFinite(cacheRead) && cacheRead > 0 ? cacheRead : 0
    const safeReasoning = reasoningTokens != null && Number.isFinite(reasoningTokens) && reasoningTokens > 0 ? reasoningTokens : 0
    setState(prev => ({
      ...prev,
      sessionInputTokens: prev.sessionInputTokens + safeInput,
      sessionOutputTokens: prev.sessionOutputTokens + safeOutput,
      sessionCacheTokens: prev.sessionCacheTokens + safeCache,
      sessionReasoningTokens: prev.sessionReasoningTokens + safeReasoning,
    }))
  }

  const endGeneration = (inputTokens: number, outputTokens: number, cacheRead: number, reasoningTokens?: number) => {
    const safeInput = Number.isFinite(inputTokens) && inputTokens >= 0 ? inputTokens : 0
    const safeOutput = Number.isFinite(outputTokens) && outputTokens >= 0 ? outputTokens : 0
    if (!state().isGenerating) {
      accumulateTokens(inputTokens, outputTokens, cacheRead, reasoningTokens)
      return
    }
    const now = Date.now()
    if (intervalId) {
      clearInterval(intervalId)
      intervalId = null
    }
    setState(prev => {
      const prefillSec = ((prev.firstTokenTime ?? now) - (prev.startTime ?? now)) / 1000
      const tgSec = (now - (prev.firstTokenTime ?? now)) / 1000
      return {
        ...prev,
        isGenerating: false,
        isPrefilling: false,
        ppSpeed: prefillSec > 0 && safeInput > 0 ? safeInput / prefillSec : null,
        tgSpeed: tgSec > 0 && safeOutput > 0 ? safeOutput / tgSec : null,
      }
    })
    accumulateTokens(inputTokens, outputTokens, cacheRead, reasoningTokens)
    setLiveTgSpeed(null)
  }

  const formatSpeed = (speed: number | null): string => {
    if (speed === null || !Number.isFinite(speed)) return "--"
    if (Math.abs(speed) >= 1000) return `${(speed / 1000).toFixed(1)}K`
    return speed.toFixed(1)
  }

  return { state, liveTgSpeed, startGeneration, onFirstToken, addDeltaChars, accumulateTokens, endGeneration, formatSpeed }
}
