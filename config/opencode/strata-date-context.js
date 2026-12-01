import { createHash } from "node:crypto";

// Keep the stable system prefix independent of today's date. Date transitions
// remain system messages, anchored to user turns, with the exact current value
// from OpenCode always taking precedence. No tool permissions are changed.
export default async function StrataDateContextPlugin() {
  const sessions = new Map();
  const target = (model) => String(model?.id ?? model?.modelID ?? model ?? "").toLowerCase().includes("strata");
  const sha = (bytes) => createHash("sha256").update(bytes).digest("hex");
  return {
    "experimental.chat.messages.transform": async (_, output) => {
      const user = output.messages.findLast((m) => m.info.role === "user");
      if (!user || !target(user.info.model?.modelID)) return;
      const dates = output.messages.filter((m) => m.info.role === "user" && m.parts.some((p) =>
        (p.type === "text" && !p.ignored && p.text !== "") ||
        (p.type === "file" && !["text/plain", "application/x-directory"].includes(p.mime)) ||
        ["compaction", "subtask"].includes(p.type))).map((m) => {
          const created = m.info.time?.created;
          if (!Number.isFinite(created)) return null;
          const date = new Date(created);
          return Number.isFinite(date.getTime()) ? date.toDateString() : null;
        });
      sessions.delete(user.info.sessionID);
      sessions.set(user.info.sessionID, dates);
      while (sessions.size > 256) sessions.delete(sessions.keys().next().value);
    },
    "chat.headers": async (input, output) => {
      if (target(input.model) && ["plan", "build"].includes(input.agent) && sessions.has(input.sessionID))
        output.headers["x-strata-date-context"] = input.sessionID;
    },
    event: async ({ event }) => {
      if (event.type === "session.deleted") sessions.delete(event.properties.info.id);
    },
    dispose: async () => { sessions.clear(); },
    config: async (config) => {
      for (const provider of Object.values(config.provider ?? {})) {
        if (!Object.keys(provider.models ?? {}).some(target)) continue;
        const options = provider.options ??= {};
        const originalFetch = options.fetch ?? globalThis.fetch;
        options.fetch = async (input, init) => {
          const headers = new Headers(input instanceof Request ? input.headers : undefined);
          new Headers(init?.headers).forEach((value, key) => headers.set(key, value));
          const dates = sessions.get(headers.get("x-strata-date-context"));
          if (!dates?.length || dates.some((date) => !date)) return originalFetch(input, init);
          const raw = typeof init?.body === "string" ? init.body :
            input instanceof Request && input.method === "POST" ? await input.clone().text() : null;
          if (!raw) return originalFetch(input, init);
          let body;
          try { body = JSON.parse(raw); } catch { return originalFetch(input, init); }
          const system = body.messages?.[0];
          const users = body.messages?.filter((m) => m.role === "user");
          // Extra media/user messages or unknown formats retain OpenCode's original
          // date placement rather than guessing which historical turn they belong to.
          if (!target(body.model) || system?.role !== "system" || typeof system.content !== "string" || users?.length !== dates.length)
            return originalFetch(input, init);
          const environment = system.content.match(/Here is some useful information about the environment you are running in:\n<env>\n[\s\S]*?<\/env>/);
          const line = environment?.[0].match(/^[ \t]*Today's date: ([^\r\n]+)\r?\n/m);
          if (!line || !/^(Sun|Mon|Tue|Wed|Thu|Fri|Sat) (Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) \d{2} \d{4}$/.test(line[1]))
            return originalFetch(input, init);
          const original = system.content;
          const start = environment.index + environment[0].indexOf(line[0]);
          system.content = original.slice(0, start) + original.slice(start + line[0].length);
          const before = Buffer.byteLength(original.slice(0, start));
          const removed = Buffer.byteLength(line[0]);
          const oldBytes = Buffer.from(original);
          const newBytes = Buffer.from(system.content);
          // Existing verified hints must describe the actual modified system prefix.
          for (const holder of [body, body.extra_body]) {
            if (!holder || !Array.isArray(holder.strata_cache_hints)) continue;
            holder.strata_cache_hints = holder.strata_cache_hints.slice(0, 4).flatMap((hint) => {
              if (!Number.isInteger(hint?.bytes) || hint.bytes <= 0 || hint.bytes > oldBytes.length || sha(oldBytes.subarray(0, hint.bytes)) !== hint.sha256)
                return [];
              const bytes = hint.bytes <= before ? hint.bytes : hint.bytes >= before + removed ? hint.bytes - removed : before;
              return [{ bytes, sha256: sha(newBytes.subarray(0, bytes)) }];
            });
          }
          let index = 0, previous;
          body.messages = body.messages.flatMap((message) => {
            if (message.role !== "user") return [message];
            const date = index === dates.length - 1 ? line[1] : dates[index];
            index++;
            if (date === previous) return [message];
            previous = date;
            return [message, { role: "system", content: `Today's date: ${date}` }];
          });
          headers.delete("x-strata-date-context");
          headers.delete("content-length");
          return originalFetch(input, { ...init, headers, body: JSON.stringify(body) });
        };
      }
    },
  };
}
