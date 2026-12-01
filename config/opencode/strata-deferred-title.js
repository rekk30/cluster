// OpenCode starts titles in the background, but Strata has one inference slot.
// Hold only title requests until the originating session becomes idle.
export default async function StrataDeferredTitlePlugin({ client }) {
  const pending = new Map();
  const release = (sessionID, allowed) => pending.get(sessionID)?.(allowed);
  return {
    event: async ({ event }) => {
      const properties = event.properties;
      if (event.type === "session.status" && properties.status.type === "idle")
        release(properties.sessionID, true);
      if (event.type === "session.deleted") release(properties.info.id, false);
    },
    dispose: async () => {
      for (const resolve of pending.values()) resolve(false);
      pending.clear();
    },
    "chat.params": async (input, output) => {
      const model = String(input.model?.id ?? input.model?.modelID ?? "").toLowerCase();
      if (input.agent !== "title" || !model.includes("strata")) return;
      let resolve;
      const idle = new Promise((done) => { resolve = done; });
      // Register first: completion during the status lookup must not be missed.
      pending.set(input.sessionID, resolve);
      try {
        const status = await client.session.status({ throwOnError: true });
        if (!status.data) throw new Error("Unable to check session status for deferred title");
        if (!status.data[input.sessionID] || status.data[input.sessionID].type === "idle")
          resolve(true);
        if (!(await idle)) throw new Error("Deferred title cancelled during session disposal");
      } finally {
        if (pending.get(input.sessionID) === resolve) pending.delete(input.sessionID);
      }
      output.options.reasoningEffort = "none";
      output.options.chat_template_kwargs = {
        ...output.options.chat_template_kwargs, enable_thinking: false,
      };
      const extra = output.options.extra_body ?? {};
      output.options.extra_body = {
        ...extra,
        reasoning_effort: "none",
        chat_template_kwargs: { ...extra.chat_template_kwargs, enable_thinking: false },
      };
      // The existing cache plugin stores hints by session; a concurrent main
      // request may have replaced them with hints for a different system prompt.
      delete output.options.extra_body.strata_cache_hints;
    },
  };
}
