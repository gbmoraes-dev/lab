const REFRESH_MS = 2000;
const STALE_MS = 15000;
const LABELS = {
  stopped: "desligado",
  pending: "pendente",
  starting: "subindo",
  running: "rodando",
  failing: "falhando",
  stopping: "desligando",
};

const ERRORS = {
  400: "Dados inválidos: use letras minúsculas, números e hífen, e um intervalo de pelo menos 1s.",
  404: "Equipamento não encontrado.",
  409: "Esse equipamento já está cadastrado.",
};

const rows = document.getElementById("rows");
const summary = document.getElementById("summary");
const alertBox = document.getElementById("alert");
let confirming = null;
let actionError = "";

async function request(method, path, body) {
  const response = await fetch(path, {
    method,
    headers: body ? { "Content-Type": "application/json" } : {},
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await response.text();
  const data = text ? JSON.parse(text) : null;
  if (!response.ok) throw new Error(ERRORS[response.status] ?? data?.error ?? response.statusText);
  return data;
}

async function act(method, path, body) {
  try {
    await request(method, path, body);
    actionError = "";
  } catch (error) {
    actionError = error.message;
  }
  await refresh();
}

function cell(text, className) {
  const td = document.createElement("td");
  td.textContent = text;
  if (className) td.className = className;
  return td;
}

function button(label, onClick) {
  const element = document.createElement("button");
  element.type = "button";
  element.textContent = label;
  element.addEventListener("click", onClick);
  return element;
}

function row(equipment) {
  const tr = document.createElement("tr");
  const path = `/equipments/${encodeURIComponent(equipment.id)}`;

  const status = document.createElement("span");
  status.className = `status ${equipment.status}`;
  status.textContent = LABELS[equipment.status] ?? equipment.status;
  const statusCell = document.createElement("td");
  statusCell.append(status);

  const actions = cell("", "actions");
  actions.append(
    button("Logs", () => openLogs(equipment.id)),
    button("Editar", () => openEdit(equipment)),
    equipment.enabled
      ? button("Desligar", () => act("POST", `${path}/stop`))
      : button("Ligar", () => act("POST", `${path}/start`)),
    button(confirming === equipment.id ? "Confirmar?" : "Remover", () => {
      if (confirming !== equipment.id) {
        confirming = equipment.id;
        return refresh();
      }
      confirming = null;
      return act("DELETE", path);
    }),
  );

  tr.append(
    cell(equipment.id),
    cell(equipment.interval),
    statusCell,
    cell(equipment.restarts),
    cell(equipment.reason ?? ""),
    actions,
  );
  return tr;
}

function showAlert(message) {
  alertBox.textContent = message;
  alertBox.hidden = !message;
}

async function refresh() {
  let list;
  try {
    list = await request("GET", "/equipments");
  } catch (error) {
    showAlert(`API sem resposta: ${error.message}`);
    return;
  }

  rows.replaceChildren(...list.map(row));

  const running = list.filter((e) => e.status === "running").length;
  summary.textContent = `${list.length} cadastrados, ${running} rodando`;

  const reports = list.filter((e) => e.reported_at).map((e) => Date.parse(e.reported_at));
  const stale = reports.length > 0 && Date.now() - Math.max(...reports) > STALE_MS;
  showAlert(stale ? "O orquestrador parou de informar o status." : actionError);
}

document.getElementById("register").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.target;
  const data = new FormData(form);
  await act("POST", "/equipments", { id: data.get("id").trim(), interval: data.get("interval").trim() });
  if (!actionError) form.reset();
});

const editDialog = document.getElementById("edit");
const editForm = document.getElementById("edit-form");
const editError = document.getElementById("edit-error");
let editing = null;

function openEdit(equipment) {
  editing = equipment;
  document.getElementById("edit-title").textContent = `Editar ${equipment.id}`;
  editForm.elements.id.value = equipment.id;
  editForm.elements.interval.value = equipment.interval;
  editError.hidden = true;
  editDialog.showModal();
}

editForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const id = editForm.elements.id.value.trim();
  const interval = editForm.elements.interval.value.trim();
  const change = {};
  if (id !== editing.id) change.id = id;
  if (interval !== editing.interval) change.interval = interval;

  if (Object.keys(change).length === 0) {
    editDialog.close();
    return;
  }

  try {
    await request("PATCH", `/equipments/${encodeURIComponent(editing.id)}`, change);
  } catch (error) {
    editError.textContent = error.message;
    editError.hidden = false;
    return;
  }
  editDialog.close();
  await refresh();
});

document.getElementById("edit-cancel").addEventListener("click", () => editDialog.close());

const MAX_LOG_LINES = 2000;
const logsDialog = document.getElementById("logs");
const logsOutput = document.getElementById("logs-output");
const logsNote = document.getElementById("logs-note");
const logsFollow = document.getElementById("logs-follow");
const logsPrevious = document.getElementById("logs-previous");
let logsSource = null;
let logsId = "";

const HIDDEN_FIELDS = new Set([
  "time", "level", "msg", "event", "worker_id", "equipment_id", "interval", "fail_after", "startup_delay",
]);

function formatLog(entry) {
  const clock = String(entry.time ?? "").slice(11, 19);
  const extras = Object.entries(entry)
    .filter(([key]) => !HIDDEN_FIELDS.has(key))
    .map(([key, value]) => `${key}=${value}`);
  return [clock, String(entry.event ?? "").padEnd(9), entry.msg, ...extras].join("  ");
}

function logLine(text) {
  const line = document.createElement("div");
  try {
    const entry = JSON.parse(text);
    line.textContent = formatLog(entry);
    if (entry.event) line.className = `log-${entry.event}`;
  } catch {
    line.textContent = text;
    line.className = "log-raw";
  }
  return line;
}

function appendLog(text) {
  logsOutput.append(logLine(text));
  while (logsOutput.childElementCount > MAX_LOG_LINES) logsOutput.firstChild.remove();
  if (logsFollow.checked) logsOutput.scrollTop = logsOutput.scrollHeight;
}

function closeStream() {
  logsSource?.close();
  logsSource = null;
}

function streamLogs() {
  closeStream();
  logsOutput.replaceChildren();
  logsNote.textContent = "";

  const previous = logsPrevious.checked;
  const source = new EventSource(`/equipments/${encodeURIComponent(logsId)}/logs?previous=${previous}`);
  logsSource = source;

  source.onopen = () => logsOutput.replaceChildren();
  source.onmessage = (message) => {
    logsNote.textContent = "";
    appendLog(message.data);
  };
  source.addEventListener("info", (message) => {
    logsNote.textContent = message.data;
  });
  source.addEventListener("end", (message) => {
    closeStream();
    if (message.data) logsNote.textContent = message.data;
  });
}

function openLogs(id) {
  logsId = id;
  logsPrevious.checked = false;
  document.getElementById("logs-title").textContent = `Logs de ${id}`;
  logsDialog.showModal();
  streamLogs();
}

logsPrevious.addEventListener("change", streamLogs);
logsDialog.addEventListener("close", closeStream);
document.getElementById("logs-close").addEventListener("click", () => logsDialog.close());

document.getElementById("start-all").addEventListener("click", () => act("POST", "/equipments/start"));
document.getElementById("stop-all").addEventListener("click", () => act("POST", "/equipments/stop"));

async function poll() {
  await refresh();
  setTimeout(poll, REFRESH_MS);
}

poll();
