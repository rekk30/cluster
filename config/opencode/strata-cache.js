import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";

// Preserve instructions and order; stabilize only duplicate, byte-identical
// skill-location metadata. Strata verifies checkpoint hints against actual
// prompt tokens. Other providers are untouched.
export default async function StrataCachePlugin() {
  const sessions = new Map();
  const target = (model) => String(model?.id ?? model?.modelID ?? model?.api?.id ?? "").toLowerCase().includes("strata");
  return {
    "experimental.chat.system.transform": async (input, output) => {
      if (!target(input.model) || !input.sessionID || typeof output.system?.[0] !== "string") return;
      for (let i = 0; i < output.system.length; i++) output.system[i] = output.system[i].replace(/<available_skills>[\s\S]*?<\/available_skills>/g, (catalog) => catalog.replace(/<location>([^<\n]+\/SKILL\.md)<\/location>/g, (full, location) => {
        const aliasRoot = join(homedir(), ".config", "opencode", "skills") + "/";
        if (!location.startsWith(aliasRoot)) return full;
        const relative = location.slice(aliasRoot.length);
        if (!/^[a-zA-Z0-9_-]+\/SKILL\.md$/.test(relative)) return full;
        const canonical = join(homedir(), ".agents", "skills", relative);
        try {
          return readFileSync(location).equals(readFileSync(canonical)) ? `<location>${canonical}</location>` : full;
        } catch {
          return full;
        }
      }));
      const text = output.system[0];
      const positions = new Set();
      for (const marker of ["Here is some useful information about the environment", "Instructions from:", "<available_skills>", "<mcp_instructions>"]) {
        const at = text.indexOf(marker);
        if (at >= 0 && Buffer.byteLength(text.slice(0, at), "utf8") >= 4096) positions.add(at);
      }
      const hints = [...positions].sort((a, b) => a - b).slice(0, 4).map((at) => {
        const prefix = Buffer.from(text.slice(0, at), "utf8");
        return { bytes: prefix.length, sha256: createHash("sha256").update(prefix).digest("hex") };
      });
      // A concurrent short utility prompt must not erase the main request's
      // verified system-prefix hints. Stale hints remain harmless: server checks hashes.
      if (!hints.length) return;
      sessions.delete(input.sessionID);
      sessions.set(input.sessionID, hints);
      while (sessions.size > 256) sessions.delete(sessions.keys().next().value);
    },
    "chat.params": async (input, output) => {
      if (!target(input.model) || input.agent === "title") return;
      const hints = sessions.get(input.sessionID);
      if (!hints?.length) return;
      const extra = output.options.extra_body;
      output.options.extra_body = {
        ...(extra && typeof extra === "object" && !Array.isArray(extra) ? extra : {}),
        strata_cache_hints: hints,
      };
    },
  };
}
