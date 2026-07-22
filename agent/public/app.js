const logEl = document.getElementById("log");
const form = document.getElementById("form");
const input = document.getElementById("input");
const sendBtn = document.getElementById("send");
const statusEl = document.getElementById("status");
const siteInfoEl = document.getElementById("site-info");

function append(role, text, opts = {}) {
  const el = document.createElement("div");
  el.className = `msg ${role}${opts.error ? " error" : ""}`;
  el.textContent = text;

  if (opts.steps?.length) {
    const details = document.createElement("details");
    details.className = "steps";
    const summary = document.createElement("summary");
    summary.textContent = `${opts.steps.length} tool step(s)`;
    details.appendChild(summary);

    for (const step of opts.steps) {
      const block = document.createElement("div");
      block.className = `step ${step.ok ? "ok" : "fail"}`;
      const name = document.createElement("div");
      name.className = "name";
      name.textContent = `${step.ok ? "✓" : "✗"} ${step.tool}`;
      const args = document.createElement("pre");
      args.textContent = JSON.stringify(step.args ?? {}, null, 2);
      const result = document.createElement("pre");
      result.textContent = String(step.result ?? "").slice(0, 4000);
      block.append(name, args, result);
      details.appendChild(block);
    }
    el.appendChild(details);
  }

  logEl.appendChild(el);
  logEl.scrollTop = logEl.scrollHeight;
  return el;
}

function chip(label, value, opts = {}) {
  const wrap = document.createElement("div");
  wrap.className = "site-chip";
  const l = document.createElement("div");
  l.className = "label";
  l.textContent = label;
  const v = document.createElement("div");
  v.className = "value";
  if (opts.href && value) {
    const a = document.createElement("a");
    a.href = opts.href;
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    a.textContent = value;
    v.appendChild(a);
  } else {
    v.textContent = value ?? "—";
  }
  wrap.append(l, v);
  return wrap;
}

async function refreshSiteInfo() {
  try {
    const res = await fetch("/v1/site-info");
    const data = await res.json();
    if (!res.ok) {
      siteInfoEl.innerHTML = "";
      const err = document.createElement("div");
      err.className = "site-info-error";
      err.textContent = data.error || `Site info failed (${res.status})`;
      siteInfoEl.appendChild(err);
      return;
    }

    siteInfoEl.innerHTML = "";
    const themeLabel = data.theme_name
      ? `${data.theme_name} (${data.selected_theme || "—"})`
      : data.selected_theme || "none selected";

    siteInfoEl.append(
      chip("Theme", themeLabel),
      chip("Hugo", data.hugo_version || "—"),
      chip("Site root", data.site_root || "—"),
      chip("Build output", data.public_dir || "—"),
      chip(
        "Preview",
        data.preview_url
          ? `${data.preview_status || "ready"} · ${data.preview_files ?? "?"} files`
          : data.preview_status || "—",
        { href: data.preview_url || undefined },
      ),
      chip("Preview dir", data.preview_dir || "—"),
      chip("Theme library", data.themes_dir || "—"),
      chip("SQLite DB", data.db_path || "—"),
      chip(
        "Schemas",
        data.schema_count == null ? "—" : String(data.schema_count),
      ),
      chip("API", data.api_status || "—"),
    );

    const sub = document.querySelector(".sub");
    if (sub) {
      const themeBit = data.selected_theme
        ? `theme “${data.theme_name || data.selected_theme}”`
        : "no theme selected";
      sub.textContent = `Local Ollama + Hugo MCP · ${themeBit} · Hugo ${data.hugo_version || "?"}`;
    }
  } catch (error) {
    siteInfoEl.innerHTML = "";
    const err = document.createElement("div");
    err.className = "site-info-error";
    err.textContent =
      error instanceof Error ? error.message : "Failed to load site info";
    siteInfoEl.appendChild(err);
  }
}

async function refreshStatus() {
  try {
    const res = await fetch("/health");
    const data = await res.json();
    if (data.ollama === "ok") {
      statusEl.textContent = `${data.ollama_model} · ollama ok`;
      statusEl.className = "status ok";
    } else {
      statusEl.textContent = `${data.ollama_model} · ollama unreachable`;
      statusEl.className = "status bad";
    }
  } catch {
    statusEl.textContent = "agent unreachable";
    statusEl.className = "status bad";
  }
}

function createThinking() {
  const el = document.createElement("div");
  el.className = "msg meta thinking";

  const top = document.createElement("div");
  top.className = "thinking-top";
  const pulse = document.createElement("div");
  pulse.className = "pulse";
  const phase = document.createElement("div");
  phase.className = "thinking-phase";
  phase.textContent = "Starting…";
  top.append(pulse, phase);

  const metrics = document.createElement("div");
  metrics.className = "thinking-metrics";
  const elapsedEl = document.createElement("span");
  const ticksEl = document.createElement("span");
  const roundEl = document.createElement("span");
  elapsedEl.textContent = "0.0s";
  ticksEl.textContent = "0 ticks";
  roundEl.textContent = "round —";
  metrics.append(elapsedEl, ticksEl, roundEl);

  const tools = document.createElement("ul");
  tools.className = "thinking-tools";

  el.append(top, metrics, tools);
  logEl.appendChild(el);
  logEl.scrollTop = logEl.scrollHeight;

  const started = performance.now();
  let ticks = 0;
  const timer = setInterval(() => {
    ticks += 1;
    const secs = ((performance.now() - started) / 1000).toFixed(1);
    elapsedEl.textContent = `${secs}s elapsed`;
    ticksEl.textContent = `${ticks} activity ticks`;
  }, 100);

  return {
    el,
    setPhase(text) {
      phase.textContent = text;
    },
    setRound(n) {
      roundEl.textContent = `round ${n}`;
    },
    addToolStart(name) {
      const li = document.createElement("li");
      li.className = "active";
      li.dataset.tool = name;
      li.textContent = `→ ${name}`;
      tools.appendChild(li);
      logEl.scrollTop = logEl.scrollHeight;
    },
    addToolEnd(name, ok) {
      const items = [...tools.querySelectorAll("li")];
      const li =
        [...items].reverse().find((item) => item.dataset.tool === name) ||
        items[items.length - 1];
      if (!li) return;
      li.className = ok ? "ok" : "fail";
      li.textContent = `${ok ? "✓" : "✗"} ${name}`;
    },
    stop() {
      clearInterval(timer);
      el.remove();
    },
  };
}

async function readChatStream(response, thinking) {
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let finalResult = null;
  let streamError = null;

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });

    let sep;
    while ((sep = buffer.indexOf("\n\n")) >= 0) {
      const raw = buffer.slice(0, sep);
      buffer = buffer.slice(sep + 2);
      const lines = raw.split("\n");
      let event = "message";
      const dataLines = [];
      for (const line of lines) {
        if (line.startsWith("event:")) event = line.slice(6).trim();
        if (line.startsWith("data:")) dataLines.push(line.slice(5).trim());
      }
      if (!dataLines.length) continue;
      let payload;
      try {
        payload = JSON.parse(dataLines.join("\n"));
      } catch {
        continue;
      }

      if (event === "status") {
        thinking.setPhase(payload.message || "Working…");
      } else if (event === "round") {
        thinking.setRound(payload.round);
      } else if (event === "tool_start") {
        thinking.addToolStart(payload.tool);
        thinking.setPhase(`Running tool: ${payload.tool}`);
      } else if (event === "tool_end") {
        thinking.addToolEnd(payload.tool, payload.ok);
        thinking.setPhase(
          payload.ok
            ? `Finished ${payload.tool}`
            : `Tool failed: ${payload.tool}`,
        );
      } else if (event === "done") {
        finalResult = payload;
      } else if (event === "error") {
        streamError = payload.error || "Stream error";
      }
    }
  }

  if (streamError) throw new Error(streamError);
  if (!finalResult) throw new Error("No final reply from agent");
  return finalResult;
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  const message = input.value.trim();
  if (!message) return;

  append("user", message);
  input.value = "";
  sendBtn.disabled = true;

  const thinking = createThinking();

  try {
    const res = await fetch("/v1/chat", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Accept: "text/event-stream",
      },
      body: JSON.stringify({ message, stream: true }),
    });

    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      thinking.stop();
      append("assistant", data.error || `HTTP ${res.status}`, { error: true });
      return;
    }

    const data = await readChatStream(res, thinking);
    thinking.stop();
    append("assistant", data.reply || "(no reply)", { steps: data.steps });
  } catch (error) {
    thinking.stop();
    append("assistant", error instanceof Error ? error.message : String(error), {
      error: true,
    });
  } finally {
    sendBtn.disabled = false;
    input.focus();
    refreshStatus();
    refreshSiteInfo();
  }
});

input.addEventListener("keydown", (event) => {
  if (event.key === "Enter" && !event.shiftKey) {
    event.preventDefault();
    form.requestSubmit();
  }
});

refreshStatus();
refreshSiteInfo();
setInterval(refreshStatus, 15000);
setInterval(refreshSiteInfo, 30000);
