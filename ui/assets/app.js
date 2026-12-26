(() => {
  const byId = (id) => document.getElementById(id);
  const fileInput = byId("export-file");
  const fileName = byId("file-name");
  const fileHint = byId("file-hint");
  const importButton = byId("import-button");
  const importForm = byId("import-form");
  const result = byId("import-result");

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

  const refreshStatus = async () => {
    const dot = byId("service-dot");
    try {
      const [healthResponse, metricsResponse] = await Promise.all([
        fetch("/healthz", { cache: "no-store" }),
        fetch("/metrics", { cache: "no-store" })
      ]);
      if (!healthResponse.ok) throw new Error("Health check returned " + healthResponse.status);
      const health = await healthResponse.json();
      if (health.status !== "ok") throw new Error("Service is not healthy");
      dot.className = "status-dot ok";
      byId("service-status").textContent = "Service online";
      byId("health-value").textContent = "Operational";
      byId("health-detail").textContent = "HEX API is responding.";
      if (metricsResponse.ok) {
        const info = parseBuildInfo(await metricsResponse.text());
        if (info) byId("app-version").textContent = info.version;
      }
    } catch (_error) {
      dot.className = "status-dot error";
      byId("service-status").textContent = "Service unavailable";
      byId("health-value").textContent = "Unavailable";
      byId("health-detail").textContent = "Could not reach the HEX API through this web server.";
    }
  };

  fileInput.addEventListener("change", () => {
    const file = fileInput.files && fileInput.files[0];
    result.hidden = true;
    if (!file) {
      fileName.textContent = "Choose a JSON export";
      fileHint.textContent = "Up to 16 MiB · Full export format";
      importButton.disabled = true;
      return;
    }
    fileName.textContent = file.name;
    fileHint.textContent = (file.size / (1024 * 1024)).toFixed(2) + " MiB";
    importButton.disabled = file.size > 16 * 1024 * 1024 || file.size === 0;
    if (file.size > 16 * 1024 * 1024) showResult("This file exceeds the 16 MiB import limit.", true);
  });

  importForm.addEventListener("submit", async (event) => {
    event.preventDefault();
    const file = fileInput.files && fileInput.files[0];
    if (!file || importButton.disabled) return;
    importButton.disabled = true;
    importButton.textContent = "Importing…";
    showResult("Uploading and validating the export. Keep this page open…");
    try {
      const response = await fetch("/api/imports", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: file
      });
      const payload = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(payload.error || "Import failed with HTTP " + response.status);
      const message = payload.duplicate
        ? "This exact export was already imported. No duplicate import was created."
        : "Import accepted. HEX stored the source export and indexed " + payload.workout_count + " workout(s).";
      showResult(message + " Import ID: " + payload.id + ".");
    } catch (error) {
      showResult(error instanceof Error ? error.message : "Import failed.", true);
    } finally {
      importButton.disabled = false;
      importButton.innerHTML = 'Import export <span aria-hidden="true">→</span>';
    }
  });

  refreshStatus();
})();
