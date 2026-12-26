(() => {
  const byId = (id) => document.getElementById(id);
  const fileInput = byId("export-file");
  const fileName = byId("file-name");
  const fileHint = byId("file-hint");
  const importButton = byId("import-button");
  const importForm = byId("import-form");
  const result = byId("import-result");
  const pageSize = 25;
  const state = {
    workouts: { offset: 0, total: 0 },
    imports: { offset: 0, total: 0 },
    filters: { from: "", to: "" }
  };

  const showResult = (message, isError = false) => {
    result.hidden = false;
    result.classList.toggle("error", isError);
    result.textContent = message;
  };

  const parseBuildInfo = (metrics) => {
    const line = metrics.split("\n").find((item) => item.startsWith("hex_build_info{"));
    if (!line) return null;
    const match = line.match(/version="((?:\\.|[^"])*)".*commit="((?:\\.|[^"])*)".*build_time="((?:\\.|[^"])*)"/);
    return match ? { version: match[1], commit: match[2], buildTime: match[3] } : null;
  };

  const formatDate = (value, includeTime = false) => {
    if (!value) return "—";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    return new Intl.DateTimeFormat(undefined, includeTime
      ? { dateStyle: "medium", timeStyle: "short" }
      : { dateStyle: "medium" }).format(date);
  };

  const formatNumber = (value, digits = 1) => new Intl.NumberFormat(undefined, {
    maximumFractionDigits: digits
  }).format(value);

  const durationLabel = (seconds) => {
    if (seconds == null || !Number.isFinite(Number(seconds))) return "—";
    const total = Math.round(Number(seconds));
    const hours = Math.floor(total / 3600);
    const minutes = Math.floor((total % 3600) / 60);
    const secs = total % 60;
    return hours ? hours + "h " + minutes + "m" : minutes + "m " + secs + "s";
  };

  const requestJSON = async (url) => {
    const response = await fetch(url, { cache: "no-store" });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(payload.error || "Request failed with HTTP " + response.status);
    return payload;
  };

  const refreshVersion = async () => {
    try {
      const response = await fetch("/metrics", { cache: "no-store" });
      if (!response.ok) return;
      const info = parseBuildInfo(await response.text());
      if (info) byId("app-version").textContent = info.version;
    } catch (_error) {
      // Version metadata is informational; the dashboard remains usable if metrics are unavailable.
    }
  };

