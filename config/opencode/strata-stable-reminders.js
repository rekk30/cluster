// Keep the exact mode reminder where it was first sent. OpenCode 1.18.34's
// transient reminders otherwise disappear from history on every new user turn.
// Historical instructions stay historical; the newest reminder sets current mode.
export default async function StrataStableRemindersPlugin({ client, directory }) {
  const recognized = (part) => part.type === "text" && !part.ignored && part.synthetic === true && (
    part.text.startsWith("<system-reminder>\n# Plan Mode - System Reminder\n") ||
    part.text === "<system-reminder>\nYour operational mode has changed from plan to build.\nYou are no longer in read-only mode.\nYou are permitted to make file changes, run shell commands, and utilize your arsenal of tools as needed.\n</system-reminder>\n"
  );
  return {
    "experimental.chat.messages.transform": async (_, output) => {
      const user = output.messages.findLast((message) => message.info.role === "user");
      const model = String(user?.info.model?.modelID ?? "").toLowerCase();
      if (!user || !model.includes("strata") || !["plan", "build"].includes(user.info.agent)) return;
      const indices = user.parts.flatMap((part, index) => recognized(part) ? [index] : []);
      const index = indices.at(-1);
      if (index === undefined) return;
      const part = user.parts[index];
      if (part.metadata?.strata_stable_reminder === 1) return;
      const previous = user.parts[indices.at(-2)];
      if (indices.at(-2) === index - 1 && previous?.metadata?.strata_stable_reminder === 1 && previous.text === part.text) {
        // Only remove the newly injected duplicate, never a stored instruction.
        user.parts.splice(index, 1);
        return;
      }
      const persisted = { ...part, metadata: { ...part.metadata, strata_stable_reminder: 1 } };
      // SDK v1 lacks part.update. Its transport retains authenticated headers,
      // directory routing and OpenCode's in-process fetch when no server listens.
      const result = await client._client.patch({
        url: "/session/{sessionID}/message/{messageID}/part/{partID}",
        path: { sessionID: part.sessionID, messageID: part.messageID, partID: part.id },
        query: { directory }, body: persisted, bodySerializer: JSON.stringify,
        headers: { "Content-Type": "application/json" }, throwOnError: true,
      });
      if (result.data?.id !== part.id) throw new Error("Unable to persist Strata mode reminder");
      user.parts[index] = persisted;
    },
  };
}
