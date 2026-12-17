// Serves the Orca hub pairing and admin pages.
// Runtime offers can pair either another Orca client or a browser (Orca Web);
// mobile offers show a QR code for Orca Mobile. All offers are single-use.
// The admin page lists paired devices and revokes them through the active CLI.
//
// SECURITY: pairing links grant a shell and agent access on this host as the
// server user. Traefik restricts this service to control-plane-admins addresses.
import http from "node:http";
import { execFile } from "node:child_process";
import { randomBytes, timingSafeEqual } from "node:crypto";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

const args = Object.fromEntries(
  process.argv.slice(2).reduce((acc, arg, i, all) => {
    if (arg.startsWith("--")) acc.push([arg.slice(2), all[i + 1]]);
    return acc;
  }, []),
);

const csrfToken = randomBytes(24).toString("hex");
const maxBodyBytes = 4096;

const esc = (s) =>
  String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

function cliPath() {
  if (args.cli && existsSync(args.cli)) return args.cli;
  if (args["fallback-cli"] && existsSync(args["fallback-cli"])) return args["fallback-cli"];
  return args.cli || args["fallback-cli"] || "orca";
}

function runCli(cliArgs, timeout = 30000) {
  return new Promise((resolve, reject) => {
    execFile(
      cliPath(),
      cliArgs,
      { env: process.env, timeout, maxBuffer: 16 * 1024 * 1024 },
      (error, stdout, stderr) => {
        let parsed = null;
        if (stdout && stdout.trim()) {
          try {
            parsed = JSON.parse(stdout);
          } catch {
            parsed = null;
          }
        }
        if (parsed && parsed.ok === false) {
          return reject(new Error(parsed.error?.message || "Orca CLI command failed"));
        }
        if (parsed) return resolve(parsed.result ?? parsed);
        if (error) {
          const detail = String(stderr || "").trim().split("\n").slice(-3).join(" ");
          return reject(new Error(detail || error.message));
        }
        reject(new Error("Orca CLI returned no JSON output"));
      },
    );
  });
}

async function pairOffer(scope, rotate) {
  const cliArgs = ["pair"];
  if (scope === "mobile") cliArgs.push("--mobile");
  if (rotate) cliArgs.push("--rotate");
  cliArgs.push("--address", args.address, "--json");
  const result = await runCli(cliArgs);
  if (!result || result.available !== true) {
    throw new Error(result?.guidance || result?.reason || "Pairing offer is unavailable.");
  }
  return result;
}

async function serverStatus() {
  const result = await runCli(["status", "--json"], 20000);
  const runtime = result?.runtime ?? result ?? {};
  return {
    appVersion: runtime.appVersion ?? "unknown",
    runtimeId: runtime.runtimeId ?? "unknown",
    state: runtime.state ?? runtime.runtimeState ?? "unknown",
    reachable: runtime.reachable ?? runtime.runtimeReachable ?? null,
    connectionState: runtime.connectionState ?? runtime.runtimeConnectionState ?? null,
    updateSupport: runtime.remoteUpdateSupport ?? null,
    degradations: Array.isArray(runtime.degradations) ? runtime.degradations : [],
  };
}

async function pairedDevices() {
  const result = await runCli(["pair", "devices", "--json"]);
  const devices = Array.isArray(result?.devices) ? result.devices : [];
  return devices;
}

function localVersions() {
  const home = process.env.HOME || "";
  const activePath = join(home, ".orca", ".orca-remote", "orcad-active.json");
  const basePath = "/opt/orca-server/VERSION";
  let activeSlot = "";
  let activeAppVersion = "";
  let baseVersion = "";
  try {
    const record = JSON.parse(readFileSync(activePath, "utf8"));
    if (typeof record.active === "string") activeSlot = record.active;
    if (typeof record.activeAppVersion === "string") activeAppVersion = record.activeAppVersion;
  } catch {}
  try {
    for (const line of readFileSync(basePath, "utf8").split("\n")) {
      const parts = line.trim().split(/\s+/);
      if (parts[0] === "orca" && parts[1]) baseVersion = parts[1];
    }
  } catch {}
  return { activeSlot, activeAppVersion, baseVersion };
}

function qrHtml(qr) {
  const input = String(qr ?? "");
  if (!input) return "";
  let fg = "";
  let bg = "";
  let out = "";
  let last = 0;
  const ansi = /\x1b\[([0-9;]*)m/g;
  const emit = (text) => {
    if (!text) return;
    const style = [];
    if (fg) style.push(`color:${fg}`);
    if (bg) style.push(`background:${bg}`);
    out += style.length ? `<span style="${style.join(";")}">${esc(text)}</span>` : esc(text);
  };
  let match;
  while ((match = ansi.exec(input))) {
    emit(input.slice(last, match.index));
    for (const code of match[1].split(";").map(Number)) {
      if (code === 0) {
        fg = "";
        bg = "";
      } else if (code === 30) fg = "#000";
      else if (code === 37) fg = "#fff";
      else if (code === 40) bg = "#000";
      else if (code === 47) bg = "#fff";
      else if (code === 39) fg = "";
      else if (code === 49) bg = "";
    }
    last = ansi.lastIndex;
  }
  emit(input.slice(last));
  return `<pre class="qr" aria-label="Orca Mobile pairing QR code">${out}</pre>`;
}

const page = (title, body) => `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>${esc(title)}</title>
<style>
:root{color-scheme:dark}body{font:16px/1.5 system-ui,sans-serif;background:#111;color:#eee;margin:0;padding:2rem;max-width:58rem;margin-inline:auto}
a{color:#60a5fa}code{background:#1f2937;padding:.15rem .35rem;border-radius:.3rem;word-break:break-all}
nav{display:flex;gap:1.25rem;border-bottom:1px solid #333;padding-bottom:.75rem;margin-bottom:1.5rem}
section{border:1px solid #333;border-radius:.6rem;padding:1.25rem;margin:1.25rem 0;background:#171717}
h1{margin:.2rem 0 1rem}h2{margin:.2rem 0 .75rem}label{display:block;margin:.15rem 0}
button,.button{display:inline-block;padding:.55rem .85rem;border:0;border-radius:.45rem;background:#3b82f6;color:#fff;font:600 .95rem system-ui,sans-serif;cursor:pointer;text-decoration:none;margin:.25rem .35rem .25rem 0}
button.secondary{background:#374151}button.danger{background:#b91c1c}input[type=hidden]{display:none}
.row{display:flex;flex-wrap:wrap;align-items:center;gap:.5rem}.muted{color:#a3a3a3;font-size:.9rem}.warn{color:#f59e0b;font-size:.9rem}.error{color:#f87171}
pre.qr{display:inline-block;background:#fff;color:#000;padding:10px;border-radius:.4rem;font:11px/0.62 ui-monospace,SFMono-Regular,Menlo,monospace;letter-spacing:0;white-space:pre;overflow:hidden}
table{width:100%;border-collapse:collapse;font-size:.92rem}th,td{text-align:left;border-bottom:1px solid #333;padding:.55rem .4rem;vertical-align:top}
dl{display:grid;grid-template-columns:max-content 1fr;gap:.35rem 1rem;margin:0}dt{color:#a3a3a3}dd{margin:0}
</style></head><body>
<nav><a href="/pair">Pair devices</a><a href="/pair/manage">Manage hub</a></nav>
${body}
</body></html>`;

function renderHome({ runtimeOffer, mobileOffer, errors = [], notice = "" }) {
  const errorBlock = errors.length
    ? `<p class="error">${errors.map(esc).join("<br>")}</p>`
    : "";
  const noticeBlock = notice ? `<p class="warn">${esc(notice)}</p>` : "";

  let runtimeBlock = "";
  if (runtimeOffer) {
    runtimeBlock = `
<p><button data-copy="${esc(runtimeOffer.pairingUrl)}">Copy runtime pairing link</button></p>
<p><code>${esc(runtimeOffer.pairingUrl)}</code></p>
${runtimeOffer.webClientUrl ? `<p><a class="button" href="${esc(runtimeOffer.webClientUrl)}" target="_blank" rel="noreferrer">Open Orca Web in this browser</a></p><p class="muted">Browser pairing link: <code>${esc(runtimeOffer.webClientUrl)}</code></p>` : `<p class="muted">No browser pairing link advertised. The web client bundle may be missing or not ready yet.</p>`}
${runtimeOffer.endpoint ? `<p class="muted">Client endpoint: <code>${esc(runtimeOffer.endpoint)}</code></p>` : ""}
<p class="muted">Use one device per link. Opening Orca Web or adding this link in another Orca consumes the same single-use offer. Generate a new runtime link for each extra laptop or browser.</p>`;
  } else {
    runtimeBlock = `<p class="error">${esc(errors.find((e) => e.startsWith("Runtime pairing:")) || "Runtime pairing offer unavailable.")}</p>`;
  }

  let mobileBlock = "";
  if (mobileOffer) {
    mobileBlock = `
${qrHtml(mobileOffer.qr)}
<p><button data-copy="${esc(mobileOffer.pairingUrl)}">Copy mobile pairing link</button></p>
<p><code>${esc(mobileOffer.pairingUrl)}</code></p>
${mobileOffer.endpoint ? `<p class="muted">Phone endpoint: <code>${esc(mobileOffer.endpoint)}</code></p>` : ""}
<p class="muted">Open Orca Mobile, choose Pair, then scan the QR code or paste the link. Link is single-use.</p>`;
  } else {
    mobileBlock = `<p class="error">${esc(errors.find((e) => e.startsWith("Mobile pairing:")) || "Mobile pairing offer unavailable.")}</p>`;
  }

  return page(
    "Orca hub",
    `<h1>Orca hub</h1>
<p class="warn">Anyone who can open this page can pair a device and gets a shell on the server host. Links are single-use; do not share them.</p>
${errorBlock}${noticeBlock}
<section>
<h2>Laptop or browser</h2>
${runtimeBlock}
<form method="post" action="/pair/rotate/runtime"><input type="hidden" name="_csrf" value="${csrfToken}"><button class="secondary" type="submit">Generate new runtime link</button></form>
</section>
<section>
<h2>Orca Mobile</h2>
${mobileBlock}
<form method="post" action="/pair/rotate/mobile"><input type="hidden" name="_csrf" value="${csrfToken}"><button class="secondary" type="submit">Generate new mobile link</button></form>
</section>
<script>
for (const button of document.querySelectorAll("button[data-copy]")) {
  button.addEventListener("click", async () => {
    const original = button.textContent;
    try {
      await navigator.clipboard.writeText(button.dataset.copy || "");
      button.textContent = "Copied";
      setTimeout(() => { button.textContent = original; }, 1400);
    } catch {
      button.textContent = "Copy failed";
      setTimeout(() => { button.textContent = original; }, 1400);
    }
  });
}
</script>`,
  );
}

function renderManage({ status, devices, versions, errors = [], notice = "" }) {
  const errorBlock = errors.length ? `<p class="error">${errors.map(esc).join("<br>")}</p>` : "";
  const noticeBlock = notice ? `<p class="warn">${esc(notice)}</p>` : "";

  let statusBlock = "";
  if (status) {
    const update = status.updateSupport
      ? `${status.updateSupport.installMode ?? "unknown"} · automatic=${String(status.updateSupport.automatic)} · ${status.updateSupport.reason ?? ""}`
      : "not advertised";
    statusBlock = `<dl>
<dt>App version</dt><dd><code>${esc(status.appVersion)}</code></dd>
<dt>Runtime ID</dt><dd><code>${esc(status.runtimeId)}</code></dd>
<dt>State</dt><dd>${esc(status.state)} · reachable ${esc(String(status.reachable))} · ${esc(status.connectionState ?? "unknown")}</dd>
<dt>Update support</dt><dd>${esc(update)}</dd>
<dt>Active slot</dt><dd><code>${esc(versions.activeSlot || "base tarball")}</code>${versions.activeAppVersion ? ` · app ${esc(versions.activeAppVersion)}` : ""}</dd>
<dt>Base tarball</dt><dd><code>${esc(versions.baseVersion || "unknown")}</code></dd>
${status.degradations.length ? `<dt>Degradations</dt><dd>${esc(status.degradations.map((d) => `${d.capability ?? "unknown"}: ${d.message ?? ""}`).join("; "))}</dd>` : ""}
</dl>`;
  } else {
    statusBlock = `<p class="error">${esc(errors.find((e) => e.startsWith("Status:")) || "Status unavailable.")}</p>`;
  }

  let devicesBlock = "";
  if (devices) {
    if (devices.length === 0) {
      devicesBlock = `<p class="muted">No paired devices or access links.</p>`;
    } else {
      devicesBlock = `<table><thead><tr><th>Device</th><th>Access</th><th>ID</th><th>Paired</th><th>Last seen</th><th></th></tr></thead><tbody>${devices
        .map((device) => {
          const id = String(device.deviceId ?? "");
          const kind = device.scope === "mobile" ? "Mobile" : "Remote Orca";
          return `<tr><td>${esc(device.name ?? "Unnamed")}</td><td>${esc(kind)}</td><td><code>${esc(id)}</code></td><td>${esc(device.pairedAt ?? "")}</td><td>${esc(device.lastSeenAt ?? "Never")}</td><td><form method="post" action="/pair/revoke" onsubmit="return confirm('Revoke access for this device? Active sessions will disconnect immediately.')"><input type="hidden" name="_csrf" value="${csrfToken}"><input type="hidden" name="deviceId" value="${esc(id)}"><button class="danger" type="submit">Revoke</button></form></td></tr>`;
        })
        .join("")}</tbody></table>`;
    }
  } else {
    devicesBlock = `<p class="error">${esc(errors.find((e) => e.startsWith("Devices:")) || "Paired devices unavailable.")}</p>`;
  }

  return page(
    "Orca hub management",
    `<h1>Orca hub management</h1>
${errorBlock}${noticeBlock}
<section><h2>Server</h2>${statusBlock}
<p class="muted">Updates: from a paired Orca desktop open Settings → Remote Orca Servers and update the Rekkserver Hub server. Web client bundle follows the active server version automatically; reload the browser after an update.</p>
</section>
<section><h2>Paired devices</h2>${devicesBlock}
<p class="muted">Revoking a device disconnects its active sessions and removes access through links it created. Existing other pairings stay intact.</p>
</section>
<section><h2>Pair another device</h2><p><a href="/pair">Open pairing page</a></p></section>`,
  );
}

function sendHtml(res, status, html) {
  res.writeHead(status, {
    "content-type": "text/html; charset=utf-8",
    "cache-control": "no-store",
    "referrer-policy": "no-referrer",
    "x-content-type-options": "nosniff",
    "x-frame-options": "DENY",
    "content-security-policy":
      "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'",
  });
  res.end(html);
}

function sendText(res, status, text, type = "text/plain; charset=utf-8") {
  res.writeHead(status, { "content-type": type, "cache-control": "no-store" });
  res.end(text);
}

function readForm(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    let size = 0;
    req.on("data", (chunk) => {
      size += chunk.length;
      if (size > maxBodyBytes) {
        req.destroy();
        reject(new Error("Request body too large"));
        return;
      }
      chunks.push(chunk);
    });
    req.on("end", () => resolve(new URLSearchParams(Buffer.concat(chunks).toString("utf8"))));
    req.on("error", reject);
  });
}

function validCsrf(form) {
  const token = String(form.get("_csrf") || "");
  const expected = Buffer.from(csrfToken);
  const actual = Buffer.from(token);
  return actual.length === expected.length && timingSafeEqual(actual, expected);
}

async function homePage() {
  const [runtimeResult, mobileResult] = await Promise.allSettled([
    pairOffer("runtime", false),
    pairOffer("mobile", false),
  ]);
  const errors = [];
  let runtimeOffer = null;
  let mobileOffer = null;
  if (runtimeResult.status === "fulfilled") runtimeOffer = runtimeResult.value;
  else errors.push(`Runtime pairing: ${runtimeResult.reason?.message || String(runtimeResult.reason)}`);
  if (mobileResult.status === "fulfilled") mobileOffer = mobileResult.value;
  else errors.push(`Mobile pairing: ${mobileResult.reason?.message || String(mobileResult.reason)}`);
  return { runtimeOffer, mobileOffer, errors };
}

async function managePage() {
  const errors = [];
  let status = null;
  let devices = null;
  const [statusResult, devicesResult] = await Promise.allSettled([serverStatus(), pairedDevices()]);
  if (statusResult.status === "fulfilled") status = statusResult.value;
  else errors.push(`Status: ${statusResult.reason?.message || String(statusResult.reason)}`);
  if (devicesResult.status === "fulfilled") devices = devicesResult.value;
  else errors.push(`Devices: ${devicesResult.reason?.message || String(devicesResult.reason)}`);
  return { status, devices, versions: localVersions(), errors };
}

http
  .createServer(async (req, res) => {
    try {
      const url = new URL(req.url, "http://localhost");
      const method = req.method || "GET";

      if (url.pathname === "/health") {
        return sendText(res, 200, "ok");
      }

      if (method === "GET" && (url.pathname === "/pair" || url.pathname === "/pair/")) {
        const data = await homePage();
        const notice = url.searchParams.get("new")
          ? "New single-use link generated; the previous unused link for that device type is now invalid."
          : "";
        return sendHtml(res, 200, renderHome({ ...data, notice }));
      }

      if (method === "POST" && (url.pathname === "/pair/rotate/runtime" || url.pathname === "/pair/rotate/mobile")) {
        const form = await readForm(req);
        if (!validCsrf(form)) return sendHtml(res, 403, page("Forbidden", `<h1>Forbidden</h1><p>Missing or invalid form token.</p><p><a href="/pair">Back to pairing</a></p>`));
        const scope = url.pathname.endsWith("/mobile") ? "mobile" : "runtime";
        await pairOffer(scope, true);
        res.writeHead(303, { location: `/pair?new=${scope}`, "cache-control": "no-store" });
        return res.end();
      }

      if (method === "GET" && (url.pathname === "/pair/manage" || url.pathname === "/pair/manage/")) {
        const data = await managePage();
        const notice = url.searchParams.get("revoked")
          ? "Pairing access revoked; affected sessions were disconnected."
          : "";
        return sendHtml(res, 200, renderManage({ ...data, notice }));
      }

      if (method === "POST" && url.pathname === "/pair/revoke") {
        const form = await readForm(req);
        if (!validCsrf(form)) return sendHtml(res, 403, page("Forbidden", `<h1>Forbidden</h1><p>Missing or invalid form token.</p><p><a href="/pair/manage">Back to management</a></p>`));
        const deviceId = String(form.get("deviceId") || "").trim();
        if (!/^[A-Za-z0-9._:-]{4,128}$/.test(deviceId)) {
          return sendHtml(res, 400, page("Bad request", `<h1>Bad request</h1><p>Invalid device ID.</p><p><a href="/pair/manage">Back to management</a></p>`));
        }
        const result = await runCli(["pair", "revoke", deviceId, "--json"]);
        if (result?.status === "not_found") throw new Error("Device not found.");
        if (result?.status === "cleanup_failed") throw new Error("Could not finish revoking access; retry.");
        res.writeHead(303, { location: "/pair/manage?revoked=1", "cache-control": "no-store" });
        return res.end();
      }

      return sendHtml(res, 404, page("Not found", `<h1>Not found</h1><p><a href="/pair">Pairing page</a></p>`));
    } catch (error) {
      console.error("orca-pairpage: request failed:", error instanceof Error ? error.message : String(error));
      const status = res.statusCode && res.statusCode >= 400 ? res.statusCode : 500;
      return sendHtml(
        res,
        status,
        page("Orca hub error", `<h1>Orca hub error</h1><p class="error">${esc(error instanceof Error ? error.message : String(error))}</p><p><a href="/pair">Pairing page</a> · <a href="/pair/manage">Management</a></p>`),
      );
    }
  })
  .listen(Number(args.port), args.bind, () => {
    console.log(`orca-pairpage: listening on ${args.bind}:${args.port}`);
  });
