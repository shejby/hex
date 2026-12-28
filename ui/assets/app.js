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

  const profileForm = byId("profile-form");
  let currentProfile = null;
  let activeSettingsSection = "profile";
  let profileSavedSnapshot = "";
  const profileValues = () => JSON.stringify({
    name: byId("profile-name").value, distance_unit: byId("profile-unit").value,
    timezone: byId("profile-timezone").value, weekly_run_goal: Number(byId("goal-runs").value),
    weekly_distance_goal_km: Number(byId("goal-weekly").value), long_run_goal_km: Number(byId("goal-long-run").value), annual_distance_goal_km: Number(byId("goal-annual").value),
    annual_milestone_km: Number(byId("goal-milestone").value)
  });
  const validViews = new Set(["overview", "stats", "workouts", "import", "settings"]);
  const parseRoute = () => {
    const parts = window.location.hash.replace(/^#\/?/, "").split("/");
    const view = parts[0];
    if (!validViews.has(view)) return { view: "overview", section: "profile" };
    return { view, section: view === "settings" && ["connection", "updates"].includes(parts[1]) ? parts[1] : "profile" };
  };
  const writeRoute = (route, replace = false) => {
    const hash = route.view === "settings" ? "#/settings/" + (route.section || activeSettingsSection) : "#/" + route.view;
    if (window.location.hash === hash) return;
    if (replace) history.replaceState(null, "", hash);
    else history.pushState(null, "", hash);
  };
  const setSettingsSection = (section, options = {}) => {
    activeSettingsSection = ["connection", "updates"].includes(section) ? section : "profile";
    document.querySelectorAll("[data-settings-section]").forEach((panel) => { panel.hidden = panel.dataset.settingsSection !== activeSettingsSection; });
    document.querySelectorAll("[data-settings-target]").forEach((button) => {
      const active = button.dataset.settingsTarget === activeSettingsSection;
      button.classList.toggle("active", active);
      if (active) button.setAttribute("aria-current", "page"); else button.removeAttribute("aria-current");
    });
    if (activeSettingsSection === "connection") {
      refreshIngestTokenStatus();
    } else {
      byId("ingest-token-output").hidden = true;
      byId("ingest-token-value").textContent = "";
      if (activeSettingsSection === "updates") {
        if (!updateCheckStarted) {
          updateCheckStarted = true;
          checkForUpdates();
        } else {
          loadUpdateStatus();
        }
      }
    }
    if (options.syncUrl !== false) writeRoute({ view: "settings", section: activeSettingsSection }, options.replace === true);
  };
  const setAppView = (view, options = {}) => {
    if (!validViews.has(view)) view = "overview";
    document.querySelectorAll("[data-app-view]").forEach((section) => { section.hidden = section.dataset.appView !== view || (section.id === "workout-detail-section" && section.dataset.open !== "true"); });
    document.querySelectorAll("[data-view-target]").forEach((button) => {
      const active = button.dataset.viewTarget === view;
      button.classList.toggle("active", active);
      if (active) button.setAttribute("aria-current", "page"); else button.removeAttribute("aria-current");
    });
    if (view === "settings") setSettingsSection(activeSettingsSection, { syncUrl: false });
    else if (activeSettingsSection === "connection") {
      byId("ingest-token-output").hidden = true;
      byId("ingest-token-value").textContent = "";
    }
    if (view === "stats") window.dispatchEvent(new Event("hex:stats-view"));
    if (options.syncUrl !== false) writeRoute({ view, section: activeSettingsSection }, options.replace === true);
  };
  const applyRoute = () => {
    const route = parseRoute();
    if (route.view === "settings") activeSettingsSection = route.section;
    setAppView(route.view, { syncUrl: false });
  };
  window.addEventListener("popstate", applyRoute);
  const showOnboardingProfile = () => {
    byId("intro-panel").hidden = true;
    byId("primary-nav").hidden = true;
    byId("settings-nav").hidden = true;
    byId("onboarding-connect-panel").hidden = true;
    setAppView("settings");
    byId("settings-nav").hidden = true;
    byId("profile-panel").hidden = false;
    byId("token-settings-panel").hidden = true;
  };
  const showOnboardingConnect = () => {
    byId("intro-panel").hidden = true;
    byId("primary-nav").hidden = true;
    byId("settings-nav").hidden = true;
    setAppView("settings");
    byId("settings-nav").hidden = true;
    byId("profile-panel").hidden = true;
    byId("token-settings-panel").hidden = true;
    byId("onboarding-connect-panel").hidden = false;
  };
  const showMainApp = (route = parseRoute()) => {
    byId("intro-panel").hidden = true;
    byId("onboarding-connect-panel").hidden = true;
    byId("primary-nav").hidden = false;
    byId("settings-nav").hidden = false;
    if (route.view === "settings") activeSettingsSection = route.section;
    setAppView(route.view, { syncUrl: false });
    writeRoute(route, true);
  };
  const copyText = async (target, messageElement, label) => {
    const value = target.textContent.trim();
    try {
      if (!navigator.clipboard || !navigator.clipboard.writeText) throw new Error("Clipboard API unavailable");
      await navigator.clipboard.writeText(value);
      messageElement.textContent = label + " copied to clipboard.";
    } catch (_error) {
      const selection = window.getSelection();
      const range = document.createRange();
      range.selectNodeContents(target);
      selection.removeAllRanges();
      selection.addRange(range);
      messageElement.textContent = label + " selected. Press " + (/Mac|iPhone|iPad/.test(navigator.platform) ? "⌘" : "Ctrl") + "+C to copy it manually.";
    }
  };
  const createIngestToken = async (onboarding) => {
    const message = byId(onboarding ? "onboarding-token-message" : "ingest-token-message");
    const output = byId(onboarding ? "onboarding-token-output" : "ingest-token-output");
    const value = byId(onboarding ? "onboarding-token-value" : "ingest-token-value");
    const actionButtons = onboarding ? [byId("onboarding-create-token"), byId("onboarding-finish")] : [byId("create-ingest-token"), byId("revoke-ingest-token")];
    actionButtons.forEach((button) => { if (button) button.disabled = true; });
    output.hidden = true;
    value.textContent = "";
    message.textContent = "Generating a new token…";
    try {
      const response = await fetch("/api/ingest-token", { method: "POST", cache: "no-store" });
      const payload = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(payload.error || "Could not create ingest token.");
      value.textContent = "Authorization: Bearer " + payload.token;
      byId(onboarding ? "onboarding-ingest-endpoint" : "ingest-endpoint").textContent = window.location.origin + "/api/ingest";
      output.hidden = false;
      message.textContent = "Copy this header into HealthExport now. HEX stores only its hash, so the secret cannot be shown again.";
    } catch (error) {
      message.textContent = error.message || "Could not create ingest token.";
    } finally {
      actionButtons.forEach((button) => { if (button) button.disabled = false; });
      if (!onboarding) await refreshIngestTokenStatus();
    }
  };
  const refreshIngestTokenStatus = async () => {
    try {
      const status = await requestJSON("/api/ingest-token");
      byId("ingest-token-status").textContent = status.configured ? "Connected · a token is active." : "Not connected · no active token.";
      byId("revoke-ingest-token").disabled = !status.configured;
    } catch (error) { byId("ingest-token-status").textContent = error.message || "Could not check connection."; }
  };
  const completeOnboarding = async () => {
    const response = await fetch("/api/onboarding/complete", { method: "POST" });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(payload.error || "Could not finish setup.");
    if (currentProfile) currentProfile.onboarding_complete = true;
    showMainApp({ view: "overview", section: "profile" });
    byId("onboarding-token-output").hidden = true;
    byId("onboarding-token-value").textContent = "";
    await Promise.all([loadRunningSummary(), loadRecoveryReadiness(), loadRunningRecords(), loadRunningEfforts(), loadRunningDiagnostics(), loadWorkouts(), loadImports(), refreshIngestTokenStatus()]);
  };
  if (profileForm) {
    profileForm.addEventListener("submit", async (event) => {
      event.preventDefault();
      const controls = Array.from(profileForm.querySelectorAll("input, select, button"));
      controls.forEach((control) => { control.disabled = true; });
      byId("profile-message").hidden = false;
      byId("profile-message").textContent = "Saving profile…";
      byId("profile-message").classList.remove("error");
      try {
        const response = await fetch("/api/profile", {
          method: "PUT", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            name: byId("profile-name").value, distance_unit: byId("profile-unit").value,
            timezone: byId("profile-timezone").value, weekly_run_goal: Number(byId("goal-runs").value),
            weekly_distance_goal_km: Number(byId("goal-weekly").value), long_run_goal_km: Number(byId("goal-long-run").value), annual_distance_goal_km: Number(byId("goal-annual").value), annual_milestone_km: Number(byId("goal-milestone").value)
          })
        });
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(payload.error || "Could not save profile.");
        invalidateOverviewCache();
        currentProfile = payload;
        profileSavedSnapshot = profileValues();
        window.dispatchEvent(new Event("hex:data-invalidated"));
        if (!payload.onboarding_complete) {
          showOnboardingConnect();
          await createIngestToken(true);
        } else {
          byId("profile-message").hidden = false;
          byId("profile-message").textContent = "Saved · profile and running goals updated.";
          byId("profile-message").classList.remove("error");
          await loadRunningSummary();
        }
      } catch (error) {
        byId("profile-message").hidden = false;
        byId("profile-message").textContent = "Save failed · " + (error.message || "Could not save profile.");
        byId("profile-message").classList.add("error");
      } finally { controls.forEach((control) => { control.disabled = false; }); }
    });
    profileForm.addEventListener("input", () => {
      if (profileSavedSnapshot && profileValues() !== profileSavedSnapshot) {
        byId("profile-message").hidden = false;
        byId("profile-message").textContent = "Unsaved changes";
        byId("profile-message").classList.remove("error");
      } else if (profileSavedSnapshot) byId("profile-message").hidden = true;
    });
  }
  const initializeApp = async () => {
    try {
      currentProfile = await requestJSON("/api/profile");
      byId("profile-name").value = currentProfile.name || "";
      byId("profile-unit").value = currentProfile.distance_unit || "km";
      byId("profile-timezone").value = currentProfile.timezone || "Europe/Prague";
      byId("goal-runs").value = currentProfile.weekly_run_goal;
      byId("goal-weekly").value = currentProfile.weekly_distance_goal_km;
      byId("goal-long-run").value = currentProfile.long_run_goal_km ?? 12;
      byId("goal-annual").value = currentProfile.annual_distance_goal_km;
      byId("goal-milestone").value = currentProfile.annual_milestone_km ?? 100;
      profileSavedSnapshot = profileValues();
      byId("profile-message").textContent = "";
      byId("profile-message").hidden = true;
      byId("profile-title").textContent = currentProfile.name ? "Your profile" : "Make HEX yours";
      if (!currentProfile.onboarding_complete) {
        if (!currentProfile.name) { showOnboardingProfile(); return; }
        showOnboardingConnect();
        const status = await requestJSON("/api/ingest-token");
        if (status.configured) {
          byId("onboarding-token-message").textContent = "A token is already active. If you did not save it, generate a new one to reveal a replacement.";
        } else { await createIngestToken(true); }
        return;
      }
      showMainApp();
      await Promise.all([loadRunningSummary(), loadRecoveryReadiness(), loadRunningRecords(), loadRunningEfforts(), loadRunningDiagnostics(), loadWorkouts(), loadImports(), refreshIngestTokenStatus()]);
    } catch (error) {
      showOnboardingProfile();
      byId("profile-message").textContent = error.message || "Could not load HEX profile.";
    }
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

  const hoursMinutesLabel = (seconds) => {
    if (seconds == null || !Number.isFinite(Number(seconds))) return "—";
    const totalMinutes = Math.round(Number(seconds) / 60);
    const hours = Math.floor(totalMinutes / 60);
    const minutes = totalMinutes % 60;
    return hours ? hours + "h " + minutes + "m" : minutes + "m";
  };


  const distanceDisplay = (distance, unit) => {
    const value = Number(distance);
    if (!Number.isFinite(value)) return "—";
    if (["m", "meter", "meters"].includes(unit)) return value >= 1000 ? formatNumber(value / 1000, 2) + " km" : formatNumber(value, 0) + " m";
    if (unit === "km") return formatNumber(value, 2) + " km";
    if (unit === "mi") return formatNumber(value, 2) + " mi";
    return formatNumber(value, 2) + (unit ? " " + unit : "");
  };

  const paceLabel = (distance, duration, unit, activityType) => {
    if (!String(activityType || "").toLowerCase().includes("run")) return "—";
    const d = Number(distance), t = Number(duration);
    if (!Number.isFinite(d) || d <= 0 || !Number.isFinite(t) || t <= 0) return "—";
    const factor = ["m", "meter", "meters"].includes(unit) ? 1000 : 1;
    if (!["m", "meter", "meters", "km", "mi"].includes(unit)) return "—";
    const perUnit = Math.round(t / (d / factor));
    return Math.floor(perUnit / 60) + ":" + String(perUnit % 60).padStart(2, "0") + (unit === "mi" ? " /mi" : " /km");
  };

  // Keep overview data in this page's memory for its entire lifetime.
  const overviewCache = new Map();
  const overviewCachePaths = new Set([
    "/api/profile", "/api/running/summary", "/api/running/records",
    "/api/running/efforts", "/api/running/diagnostics", "/api/running/analytics", "/api/recovery/readiness"
  ]);
  const invalidateOverviewCache = () => overviewCache.clear();
  const requestJSON = async (url) => {
    const cacheKey = url.split("?")[0];
    const shouldCache = overviewCachePaths.has(cacheKey);
    if (shouldCache && overviewCache.has(url)) return overviewCache.get(url);
    const request = (async () => {
      const response = await fetch(url, { cache: "no-store" });
      const payload = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(payload.error || "Request failed with HTTP " + response.status);
      return payload;
    })();
    if (shouldCache) {
      overviewCache.set(url, request);
      try { return await request; }
      catch (error) { overviewCache.delete(url); throw error; }
    }
    return request;
  };

  const uploadFile = (file, onProgress) => new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/imports");
    xhr.setRequestHeader("Content-Type", "application/json");
    xhr.upload.addEventListener("progress", (event) => {
      if (event.lengthComputable) onProgress(event.loaded, event.total);
    });
    xhr.addEventListener("load", () => {
      let payload = {};
      try { payload = JSON.parse(xhr.responseText || "{}"); }
      catch (_error) { reject(new Error("HEX returned an unreadable import response.")); return; }
      if (xhr.status < 200 || xhr.status >= 300) {
        reject(new Error(payload.error || "Import failed with HTTP " + xhr.status));
        return;
      }
      resolve(payload);
    });
    xhr.addEventListener("error", () => reject(new Error("Network error while uploading the export.")));
    xhr.addEventListener("abort", () => reject(new Error("Upload was interrupted.")));
    xhr.send(file);
  });

  const refreshVersion = async () => {
    try {
      const response = await fetch("/metrics", { cache: "no-store" });
      if (!response.ok) return;
      const info = parseBuildInfo(await response.text());
      if (info && byId("app-version")) byId("app-version").textContent = info.version;
      if (info && byId("app-build-time") && info.buildTime && info.buildTime !== "unknown") {
        byId("app-build-time").textContent = "built " + formatDate(info.buildTime, true);
        byId("app-build-time").title = "Build time: " + info.buildTime + " (shown in your local timezone)";
      }
      if (info && byId("update-installed-version")) byId("update-installed-version").textContent = info.version;
    } catch (_error) {
      // Build metadata is informational.
    }
  };

  let updatePollTimer = null;
  let updateCheckStarted = false;
  let updateCheckResult = null;
  let updateRequestQueued = false;
  let updateInProgress = false;
  let waitingForUpdateStart = false;
  const updateInProgressStates = new Set(["checking", "downloading", "verifying", "installing"]);

  const renderUpdateStatus = (status) => {
    const message = byId("update-status-message");
    message.hidden = status.state === "idle";
    message.classList.toggle("error", status.state === "failed");
    message.textContent = status.message || status.state;
    const active = updateInProgressStates.has(status.state);
    updateInProgress = active;
    if (active) {
      waitingForUpdateStart = false;
      updateRequestQueued = false;
    } else if (!waitingForUpdateStart && (status.state === "succeeded" || status.state === "failed")) {
      updateRequestQueued = false;
    }
    byId("apply-update").disabled = active || updateRequestQueued;
    byId("check-updates").disabled = active || updateRequestQueued;
    if (status.state === "succeeded") {
      byId("reload-after-update").hidden = false;
      byId("update-installed-version").textContent = status.version || "Updated";
      if (updateCheckResult && status.version === updateCheckResult.latest_version) {
        byId("apply-update").hidden = true;
        byId("update-message").textContent = "Update installed. Reload HEX to load the matching application version.";
      }
    }
    if (status.state === "failed") {
      byId("update-message").textContent = "The update did not complete. Check the service journal for details; the installer attempts to restore the previous working binary and service unit.";
    }
  };

  const pollUpdateStatus = async (attempt = 0, waitingForStart = false) => {
    try {
      const status = await requestJSON("/api/updates/status");
      const active = updateInProgressStates.has(status.state);
      if (active) waitingForStart = false;
      if (active || !waitingForStart || attempt >= 20) renderUpdateStatus(status);
      if (active || (waitingForStart && attempt < 20)) {
        updatePollTimer = window.setTimeout(() => pollUpdateStatus(attempt + 1, waitingForStart), 2500);
      } else {
        if (waitingForStart) {
          waitingForUpdateStart = false;
          updateRequestQueued = false;
          byId("update-message").textContent = "The update request did not start. Check that the HEX update service is enabled.";
          byId("apply-update").disabled = false;
        }
        updatePollTimer = null;
      }
    } catch (error) {
      if (attempt < 60) updatePollTimer = window.setTimeout(() => pollUpdateStatus(attempt + 1, waitingForStart), 2500);
      else {
        byId("update-status-message").hidden = false;
        byId("update-status-message").textContent = error.message || "Update status is temporarily unavailable.";
      }
    }
  };

  const loadUpdateStatus = async () => {
    if (updatePollTimer !== null) window.clearTimeout(updatePollTimer);
    updatePollTimer = null;
    await pollUpdateStatus();
  };

  const checkForUpdates = async () => {
    const button = byId("check-updates");
    button.disabled = true;
    byId("update-message").classList.remove("error");
    byId("update-message").textContent = "Checking the official HEX release feed…";
    byId("update-release").hidden = true;
    byId("update-confirmation").hidden = true;
    byId("apply-update").hidden = true;
    try {
      const info = await requestJSON("/api/updates");
      updateCheckResult = info;
      byId("update-installed-version").textContent = info.installed_version || "Unknown";
      byId("update-latest-version").textContent = info.latest_version || "Unknown";
      byId("update-release-name").textContent = info.name || ("HEX " + info.latest_version);
      byId("update-release-link").href = info.release_url;
      byId("update-release-date").textContent = info.published_at ? "Published " + formatDate(info.published_at) : "";
      byId("update-release-notes").textContent = info.notes || "No release notes were provided.";
      byId("update-release").hidden = false;
      if (info.update_available) {
        byId("update-confirmation").hidden = true;
        byId("update-message").textContent = "A newer stable release is available.";
        byId("apply-update").hidden = false;
      } else {
        byId("update-confirmation").hidden = true;
        byId("update-message").textContent = "HEX is up to date.";
      }
      await loadUpdateStatus();
    } catch (error) {
      byId("update-message").textContent = error.message || "Could not check for updates.";
      byId("update-message").classList.add("error");
    } finally {
      button.disabled = updateInProgress || updateRequestQueued;
    }
  };

  const applyUpdate = async () => {
    if (!updateCheckResult || !updateCheckResult.update_available) return;
    byId("update-confirmation").hidden = false;
    byId("update-confirmation-copy").textContent = "Install " + updateCheckResult.latest_version + " now? HEX will restart briefly. The verified installer will attempt to roll back if installation fails.";
    byId("apply-update").hidden = true;
    byId("confirm-update").focus();
  };

  const confirmApplyUpdate = async () => {
    if (!updateCheckResult || !updateCheckResult.update_available) return;
    byId("update-confirmation").hidden = true;
    const button = byId("apply-update");
    button.disabled = true;
    byId("update-message").classList.remove("error");
    byId("update-message").textContent = "Queueing the update…";
    try {
      const response = await fetch("/api/updates", { method: "POST", cache: "no-store" });
      const payload = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(payload.error || "Could not queue update (HTTP " + response.status + ").");
      updateRequestQueued = true;
      waitingForUpdateStart = true;
      byId("update-message").textContent = payload.message || "Update queued.";
      await pollUpdateStatus(0, true);
    } catch (error) {
      byId("update-message").textContent = error.message || "Could not queue update.";
      byId("update-message").classList.add("error");
      updateRequestQueued = false;
      waitingForUpdateStart = false;
      button.disabled = false;
    }
  };

  byId("check-updates").addEventListener("click", checkForUpdates);
  byId("apply-update").addEventListener("click", applyUpdate);
  byId("confirm-update").addEventListener("click", confirmApplyUpdate);
  byId("cancel-update").addEventListener("click", () => {
    byId("update-confirmation").hidden = true;
    byId("apply-update").hidden = !updateCheckResult?.update_available;
    byId("apply-update").focus();
  });
  byId("reload-after-update").addEventListener("click", () => window.location.reload());
  byId("app-version").addEventListener("click", (event) => {
    event.preventDefault();
    setAppView("settings");
    setSettingsSection("updates");
  });

  const setMessage = (id, message, isError = false) => {
    const element = byId(id);
    element.hidden = false;
    element.textContent = message;
    element.classList.toggle("error", isError);
  };

  const appendCell = (row, value, className = "") => {
    const cell = document.createElement("td");
    if (className) cell.className = className;
    cell.textContent = value == null || value === "" ? "—" : String(value);
    row.appendChild(cell);
  };

  const detailJSON = (label, value) => {
    if (value == null || value === "" || (Array.isArray(value) && value.length === 0)) return;
    const section = document.createElement("details");
    section.className = "detail-json";
    const summary = document.createElement("summary");
    summary.textContent = label;
    const pre = document.createElement("pre");
    pre.textContent = JSON.stringify(value, null, 2);
    section.append(summary, pre);
    byId("workout-detail-content").appendChild(section);
  };

  const detailStat = (label, value) => {
    const card = document.createElement("div");
    card.className = "detail-stat";
    const caption = document.createElement("span");
    caption.textContent = label;
    const strong = document.createElement("strong");
    strong.textContent = value == null || value === "" ? "—" : String(value);
    card.append(caption, strong);
    byId("workout-detail-content").appendChild(card);
  };

  const leafletLoader = { promise: null };
  const ensureLeaflet = () => {
    if (window.L) return Promise.resolve(window.L);
    if (!leafletLoader.promise) {
      leafletLoader.promise = new Promise((resolve, reject) => {
        const script = document.createElement("script");
        script.src = "https://unpkg.com/leaflet@1.9.4/dist/leaflet.js";
        script.crossOrigin = "";
        script.onload = () => window.L ? resolve(window.L) : reject(new Error("Map library did not initialize."));
        script.onerror = () => reject(new Error("Could not load the map library. Check the network connection."));
        document.head.appendChild(script);
      }).catch((error) => {
        leafletLoader.promise = null;
        throw error;
      });
    }
    return leafletLoader.promise;
  };

  const routeCoordinates = (route) => {
    const points = [];
    const visit = (value, depth = 0, coordinateArray = false) => {
      if (depth > 8 || value == null) return;
      if (Array.isArray(value)) {
        if (coordinateArray && value.length >= 2 && Number.isFinite(Number(value[0])) && Number.isFinite(Number(value[1]))) {
          points.push({ lat: Number(value[1]), lon: Number(value[0]) });
          return;
        }
        for (const item of value) visit(item, depth + 1, coordinateArray);
        return;
      }
      if (typeof value !== "object") return;
      const lat = value.latitude ?? value.lat;
      const lon = value.longitude ?? value.lon ?? value.lng;
      if (lat != null && lon != null && Number.isFinite(Number(lat)) && Number.isFinite(Number(lon))) {
        points.push({ lat: Number(lat), lon: Number(lon) });
        return;
      }
      for (const [key, child] of Object.entries(value)) {
        if (key === "coordinates" && Array.isArray(child)) visit(child, depth + 1, true);
        else if (child && typeof child === "object") visit(child, depth + 1, false);
      }
    };
    visit(route);
    return points.filter((point) => point.lat >= -90 && point.lat <= 90 && point.lon >= -180 && point.lon <= 180);
  };

  const renderWorkoutMap = async (route) => {
    const coordinates = routeCoordinates(route);
    const section = document.createElement("section");
    section.className = "detail-block detail-map-block";
    const heading = document.createElement("div");
    heading.className = "detail-map-heading";
    const title = document.createElement("h3");
    title.textContent = "Route";
    const count = document.createElement("span");
    count.className = "muted";
    count.textContent = coordinates.length.toLocaleString() + " GPS points";
    heading.append(title, count);
    section.appendChild(heading);
    const mapElement = document.createElement("div");
    mapElement.className = "activity-map";
    mapElement.setAttribute("aria-label", "GPS route map");
    section.appendChild(mapElement);
    const attribution = document.createElement("p");
    attribution.className = "map-attribution";
    attribution.textContent = "Map tiles © OpenStreetMap contributors. Viewing this map sends tile requests to the public tile provider.";
    section.appendChild(attribution);
    byId("workout-detail-content").appendChild(section);
    if (coordinates.length < 2) {
      mapElement.textContent = coordinates.length ? "Not enough GPS points to draw this route." : "GPS data is present, but no supported coordinate pairs were found.";
      mapElement.classList.add("activity-map-empty");
      return;
    }
    mapElement.textContent = "Loading map…";
    try {
      const L = await ensureLeaflet();
      if (!mapElement.isConnected) return;
      mapElement.textContent = "";
      const map = L.map(mapElement, { scrollWheelZoom: false, preferCanvas: true });
      L.tileLayer("https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png", {
        maxZoom: 19,
        attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
      }).addTo(map);
      const latLngs = coordinates.map((point) => [point.lat, point.lon]);
      const line = L.polyline(latLngs, { color: "#216b4b", weight: 5, opacity: 0.9, lineCap: "round", lineJoin: "round" }).addTo(map);
      L.circleMarker(latLngs[0], { radius: 6, color: "#fff", weight: 2, fillColor: "#218c5b", fillOpacity: 1 }).addTo(map).bindTooltip("Start");
      L.circleMarker(latLngs[latLngs.length - 1], { radius: 6, color: "#fff", weight: 2, fillColor: "#d45b45", fillOpacity: 1 }).addTo(map).bindTooltip("Finish");
      map.fitBounds(line.getBounds(), { padding: [24, 24] });
      requestAnimationFrame(() => map.invalidateSize());
    } catch (error) {
      mapElement.textContent = error.message || "Could not display this route.";
      mapElement.classList.add("activity-map-empty");
    }
  };

  const loadWorkoutDetail = async (id) => {
    const section = byId("workout-detail-section");
    const content = byId("workout-detail-content");
    const message = byId("workout-detail-message");
    section.hidden = false;
    section.dataset.open = "true";
    content.hidden = true;
    content.replaceChildren();
    message.hidden = false;
    message.classList.remove("error");
    message.textContent = "Loading workout…";
    section.scrollIntoView({ behavior: "smooth", block: "start" });
    try {
      const detail = await requestJSON("/api/workouts/" + encodeURIComponent(id));
      const workout = detail.workout || {};
      const title = workout.display_name || detail.display_name || detail.type || "Workout";
      byId("workout-detail-title").textContent = title;
      detailStat("Activity", detail.type || workout.type);
      detailStat("Started", formatDate(detail.start_date, true));
      detailStat("Distance", detail.distance == null ? "—" : formatNumber(detail.distance, 2) + (detail.distance_unit ? " " + detail.distance_unit : ""));
      detailStat("Duration", durationLabel(detail.duration));
      if (String(detail.type || workout.type || "").toLowerCase().includes("run")) {
        detailStat("Average pace", paceLabel(detail.distance, detail.duration, detail.distance_unit, detail.type || workout.type));
      }
      detailStat("Energy", detail.energy == null ? "—" : formatNumber(detail.energy, 0) + (detail.energy_unit ? " " + detail.energy_unit : ""));
      detailStat("Source", detail.source_name || (workout.source && workout.source.name) || "—");
      const metrics = Array.isArray(workout.metrics) ? workout.metrics : [];
      const metricsSection = document.createElement("section");
      metricsSection.className = "detail-block";
      const metricsTitle = document.createElement("h3");
      metricsTitle.textContent = "Running metrics";
      metricsSection.appendChild(metricsTitle);
      if (metrics.length) {
        const table = document.createElement("table");
        table.className = "data-table detail-metrics-table";
        const head = document.createElement("thead");
        const headRow = document.createElement("tr");
        for (const label of ["Metric", "Average", "Maximum", "Samples"]) {
          const cell = document.createElement("th");
          cell.textContent = label;
          headRow.appendChild(cell);
        }
        head.appendChild(headRow);
        table.appendChild(head);
        const body = document.createElement("tbody");
        for (const metric of metrics) {
          const row = document.createElement("tr");
          appendCell(row, metric.display_name || metric.id || "Metric");
          const average = metric.average == null ? "—" : formatNumber(metric.average, 2) + (metric.unit ? " " + metric.unit : "");
          const maximum = metric.maximum == null ? "—" : formatNumber(metric.maximum, 2) + (metric.unit ? " " + metric.unit : "");
          appendCell(row, average, "numeric");
          appendCell(row, maximum, "numeric");
          appendCell(row, Array.isArray(metric.samples) ? metric.samples.length : "—", "numeric");
          body.appendChild(row);
        }
        table.appendChild(body);
        metricsSection.appendChild(table);
      } else {
        const empty = document.createElement("p");
        empty.className = "muted";
        empty.textContent = "No per-workout metric series were included in this export.";
        metricsSection.appendChild(empty);
      }
      content.appendChild(metricsSection);
      detailJSON("Heart-rate data", workout.heart_rate);
      detailJSON("Reported totals", workout.reported_totals);
      detailJSON("Derived totals", workout.derived_totals);
      detailJSON("Workout events", workout.events);
      const route = workout.route;
      if (route && (Array.isArray(route) || typeof route === "object")) renderWorkoutMap(route);
      detailJSON("Source metadata", workout.source);
      message.hidden = true;
      content.hidden = false;
    } catch (error) {
      message.textContent = error instanceof Error ? error.message : "Could not load workout details.";
      message.classList.add("error");
    }
  };
  const pageControls = (kind, page) => {
    state[kind].total = page.total;
    const prefix = kind === "workouts" ? "workout" : "imports";
    byId(prefix + "-page-label").textContent = page.total
      ? "Showing " + (page.offset + 1) + "–" + Math.min(page.offset + page.limit, page.total) + " of " + page.total
      : "No records";
    byId(prefix + "-prev").disabled = page.offset === 0;
    byId(prefix + "-next").disabled = page.offset + page.limit >= page.total;
    byId(prefix + "-pagination").hidden = page.total <= page.limit;
    byId(kind === "workouts" ? "workout-count" : "import-count").textContent = page.total + (page.total === 1 ? " record" : " records");
  };

  const activityRoutePreview = (route) => {
    const points = routeCoordinates(route);
    if (points.length < 2) return null;
    const minLat = Math.min(...points.map((point) => point.lat));
    const maxLat = Math.max(...points.map((point) => point.lat));
    const minLon = Math.min(...points.map((point) => point.lon));
    const maxLon = Math.max(...points.map((point) => point.lon));
    const latSpan = Math.max(maxLat - minLat, 0.00001);
    const lonSpan = Math.max(maxLon - minLon, 0.00001);
    const scale = Math.min(250 / lonSpan, 116 / latSpan);
    const width = 280, height = 140;
    const xOffset = (width - lonSpan * scale) / 2;
    const yOffset = (height - latSpan * scale) / 2;
    const path = points.map((point, index) => {
      const x = xOffset + (point.lon - minLon) * scale;
      const y = height - yOffset - (point.lat - minLat) * scale;
      return (index ? "L" : "M") + x.toFixed(1) + " " + y.toFixed(1);
    }).join(" ");
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 " + width + " " + height);
    svg.setAttribute("role", "img");
    svg.setAttribute("aria-label", "GPS route preview");
    const line = document.createElementNS("http://www.w3.org/2000/svg", "path");
    line.setAttribute("d", path);
    line.setAttribute("class", "activity-route-line");
    const startDot = document.createElementNS("http://www.w3.org/2000/svg", "circle");
    startDot.setAttribute("cx", String(xOffset + (points[0].lon - minLon) * scale));
    startDot.setAttribute("cy", String(height - yOffset - (points[0].lat - minLat) * scale));
    startDot.setAttribute("r", "4");
    startDot.setAttribute("class", "activity-route-start");
    svg.append(line, startDot);
    return svg;
  };

  const createActivityCard = (workout) => {
    const card = document.createElement("article");
    card.className = "activity-card";
    const main = document.createElement("div");
    main.className = "activity-card-main";
    const header = document.createElement("div");
    header.className = "activity-card-header";
    const identity = document.createElement("div");
    identity.className = "activity-identity";
    const type = document.createElement("span");
    type.className = "activity-type";
    type.textContent = workout.type || "Activity";
    const date = document.createElement("time");
    date.className = "activity-date";
    date.dateTime = workout.start_date || "";
    date.textContent = formatDate(workout.start_date, true);
    identity.append(type, date);
    header.appendChild(identity);
    const title = document.createElement("h3");
    const displayName = String(workout.display_name || "").trim();
    if (displayName && displayName.toLowerCase() !== String(workout.type || "").trim().toLowerCase()) title.textContent = displayName;
    else title.hidden = true;
    const stats = document.createElement("div");
    stats.className = "activity-card-stats";
    const values = [
      ["Distance", distanceDisplay(workout.distance, workout.distance_unit)],
      ["Pace", paceLabel(workout.distance, workout.duration, workout.distance_unit, workout.type || workout.display_name)],
      ["Time", durationLabel(workout.duration)]
    ];
    for (const [label, value] of values) {
      const stat = document.createElement("div");
      stat.className = "activity-card-stat";
      const strong = document.createElement("strong");
      strong.textContent = value;
      const caption = document.createElement("span");
      caption.textContent = label;
      stat.append(strong, caption);
      stats.appendChild(stat);
    }
    const footer = document.createElement("div");
    footer.className = "activity-card-footer";
    const source = document.createElement("span");
    source.textContent = workout.source_name || "Health data";
    const detailButton = document.createElement("button");
    detailButton.type = "button";
    detailButton.className = "activity-open";
    detailButton.textContent = "View activity →";
    detailButton.addEventListener("click", () => loadWorkoutDetail(workout.id));
    footer.append(source, detailButton);
    main.append(header, title, stats, footer);
    card.appendChild(main);
    const preview = document.createElement("div");
    preview.className = "activity-route-preview";
    const route = workout.route || null;
    const routeGraphic = route ? activityRoutePreview(route) : null;
    if (routeGraphic) {
      preview.appendChild(routeGraphic);
      preview.classList.add("has-route");
    } else {
      const label = document.createElement("span");
      label.className = "activity-route-empty";
      label.textContent = "Open activity to view details and GPS route";
      preview.appendChild(label);
    }
    card.appendChild(preview);
    card.dataset.workoutId = workout.id;
    return card;
  };

  const loadWorkouts = async () => {
    const feed = byId("workout-feed");
    feed.hidden = true;
    feed.replaceChildren();
    byId("workout-pagination").hidden = true;
    setMessage("workout-message", "Loading activities…");
    const params = new URLSearchParams({ limit: String(pageSize), offset: String(state.workouts.offset) });
    try {
      const payload = await requestJSON("/api/workouts?" + params.toString());
      const items = payload.items || [];
      for (const workout of items) feed.appendChild(createActivityCard(workout));
      await Promise.all(items.map(async (workout) => {
        try {
          const detail = await requestJSON("/api/workouts/" + encodeURIComponent(workout.id));
          const route = detail.workout && detail.workout.route;
          const card = Array.from(feed.children).find((item) => item.dataset.workoutId === String(workout.id));
          const preview = card && card.querySelector(".activity-route-preview");
          if (!preview || !route) return;
          const graphic = activityRoutePreview(route);
          if (graphic) { preview.replaceChildren(graphic); preview.classList.add("has-route"); }
        } catch (_) {}
      }));
      const page = payload.page || { limit: pageSize, offset: state.workouts.offset, total: 0 };
      pageControls("workouts", page);
      feed.hidden = !payload.items || payload.items.length === 0;
      if (!payload.items || payload.items.length === 0) {
        setMessage("workout-message", page.total ? "No activities on this page." : "No activities yet. Import a HealthExport file to get started.");
      } else {
        byId("workout-message").hidden = true;
        byId("workout-pagination").hidden = page.total <= page.limit;
      }
    } catch (error) {
      byId("workout-count").textContent = "Unavailable";
      setMessage("workout-message", error instanceof Error ? error.message : "Could not load activities.", true);
    }
  };


  // Running heatmap view for GPS-enabled running activities.
  let heatmapInstance = null;
  let heatmapMode = false;
  const loadRunningHeatmap = async () => {
    const message = byId("heatmap-message"), mapElement = byId("running-heatmap-map"), stats = byId("heatmap-stats");
    message.hidden = false; message.classList.remove("error"); message.textContent = "Loading running routes…";
    stats.hidden = true;
    if (heatmapInstance) { heatmapInstance.remove(); heatmapInstance = null; }
    mapElement.replaceChildren();
    try {
      const range = byId("heatmap-range").value, now = new Date();
      let from = "", to = "";
      if (range === "year") from = new Date(now.getFullYear(),0,1).toISOString();
      if (range === "12m") { const d = new Date(now); d.setFullYear(d.getFullYear()-1); from = d.toISOString(); }
      if (range === "custom" && byId("heatmap-from").value) from = new Date(byId("heatmap-from").value+"T00:00:00").toISOString();
      if (range === "custom" && byId("heatmap-to").value) to = new Date(byId("heatmap-to").value+"T23:59:59.999").toISOString();
      const summaries = [];
      for (let offset=0;;offset+=100) {
        const params = new URLSearchParams({limit:"100",offset:String(offset)});
        if (from) params.set("from",from); if (to) params.set("to",to);
        const page = await requestJSON("/api/workouts?"+params.toString());
        summaries.push(...(page.items||[]));
        if (!page.page || offset+page.page.limit>=page.page.total || !(page.items||[]).length) break;
      }
      const running = summaries.filter(item=>/run/i.test(String(item.type||"")));
      const tracks=[]; let distanceKM=0,totalPoints=0;
      for(let i=0;i<running.length;i+=5) {
        const batch=await Promise.all(running.slice(i,i+5).map(async item=>{
          try{return await requestJSON("/api/workouts/"+encodeURIComponent(item.id));}catch(_){return null;}
        }));
        for(const detail of batch) {
          const route=detail&&detail.workout&&detail.workout.route, points=route?routeCoordinates(route):[];
          if(points.length<2) continue;
          tracks.push(points); totalPoints+=points.length;
          distanceKM+=distanceKMForHeatmap(detail.distance,detail.distance_unit);
        }
      }
      if(!tracks.length){message.textContent="No GPS running routes found for this period.";return;}
      const L=await ensureLeaflet(); if(!mapElement.isConnected)return;
      const map=L.map(mapElement,{scrollWheelZoom:false,preferCanvas:true}); heatmapInstance=map;
      L.tileLayer("https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png",{maxZoom:19,attribution:'&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'}).addTo(map);
      const cells=new Map();
      for(const track of tracks) {
        const stride=Math.max(1,Math.ceil(track.length/1800));
        for(let p=0;p<track.length;p+=stride) {
          const point=track[p], key=Math.round(point.lat*1200)+":"+Math.round(point.lon*1200);
          const cell=cells.get(key)||{lat:point.lat,lon:point.lon,weight:0}; cell.weight++; cells.set(key,cell);
        }
      }
      let maxWeight=1; for(const cell of cells.values()) maxWeight=Math.max(maxWeight,cell.weight);
      const bounds=[];
      for(const cell of cells.values()) {
        const intensity=cell.weight/maxWeight;
        L.circleMarker([cell.lat,cell.lon],{radius:3+intensity*9,stroke:false,fillColor:intensity>.65?"#d94c35":intensity>.3?"#e99b38":"#26865b",fillOpacity:.25+intensity*.65}).addTo(map);
        bounds.push([cell.lat,cell.lon]);
      }
      map.fitBounds(bounds,{padding:[24,24]}); requestAnimationFrame(()=>map.invalidateSize());
      byId("heatmap-runs").textContent=String(tracks.length);
      byId("heatmap-distance").textContent=formatNumber(distanceKM,1)+" km";
      byId("heatmap-points").textContent=totalPoints.toLocaleString();
      stats.hidden=false; message.hidden=true;
    } catch(error) {
      message.textContent=error instanceof Error?error.message:"Could not load running heatmap."; message.classList.add("error");
    }
  };
  const distanceKMForHeatmap=(distance,unit)=>{
    const value=Number(distance||0);
    if(unit==="m"||unit==="meters")return value/1000;
    if(unit==="mi"||unit==="miles")return value*1.609344;
    return unit==="km"?value:0;
  };
  const showHeatmap=(enabled)=>{
    heatmapMode=enabled; byId("workout-feed").hidden=enabled; byId("workout-pagination").hidden=true;
    byId("running-heatmap-panel").hidden=!enabled;
    byId("heatmap-view-toggle").classList.toggle("active",enabled);
    byId("activity-view-toggle").classList.toggle("active",!enabled);
    if(enabled)loadRunningHeatmap(); else if(heatmapInstance){heatmapInstance.remove();heatmapInstance=null;}
  };
  byId("heatmap-view-toggle").addEventListener("click",()=>showHeatmap(true));
  byId("activity-view-toggle").addEventListener("click",()=>{showHeatmap(false);loadWorkouts();});
  byId("heatmap-range").addEventListener("change",()=>{
    byId("heatmap-custom-range").hidden=byId("heatmap-range").value!=="custom";
    if(heatmapMode)loadRunningHeatmap();
  });
  byId("heatmap-from").addEventListener("change",()=>{if(heatmapMode)loadRunningHeatmap();});
  byId("heatmap-to").addEventListener("change",()=>{if(heatmapMode)loadRunningHeatmap();});

  const loadImports = async () => {
    const wrap = byId("imports-table-wrap");
    const rows = byId("import-rows");
    wrap.hidden = true;
    byId("imports-pagination").hidden = true;
    setMessage("imports-message", "Loading import history…");
    const params = new URLSearchParams({ limit: String(pageSize), offset: String(state.imports.offset) });
    try {
      const payload = await requestJSON("/api/imports?" + params.toString());
      rows.replaceChildren();
      for (const item of payload.items || []) {
        const row = document.createElement("tr");
        appendCell(row, formatDate(item.imported_at, true));
        appendCell(row, formatDate(item.range_start) + " – " + formatDate(item.range_end));
        appendCell(row, item.workout_count, "numeric");
        appendCell(row, item.sha256 ? item.sha256.slice(0, 12) + "…" : "—", "hash");
        rows.appendChild(row);
      }
      const page = payload.page || { limit: pageSize, offset: state.imports.offset, total: 0 };
      pageControls("imports", page);
      wrap.hidden = !payload.items || payload.items.length === 0;
      if (!payload.items || payload.items.length === 0) {
        setMessage("imports-message", page.total ? "No imports on this page." : "No imports yet. Your accepted exports will appear here.");
      } else {
        byId("imports-message").hidden = true;
        byId("imports-pagination").hidden = page.total <= page.limit;
      }
    } catch (error) {
      byId("import-count").textContent = "Unavailable";
      setMessage("imports-message", error instanceof Error ? error.message : "Could not load import history.", true);
    }
  };

  fileInput.addEventListener("change", () => {
    const file = fileInput.files && fileInput.files[0];
    result.hidden = true;
    if (!file) {
      fileName.textContent = "Choose a JSON export";
      fileHint.textContent = "Up to 512 MiB · Full export format";
      importButton.disabled = true;
      return;
    }
    fileName.textContent = file.name;
    fileHint.textContent = (file.size / (1024 * 1024)).toFixed(2) + " MiB";
    importButton.disabled = file.size > 512 * 1024 * 1024 || file.size === 0;
    if (file.size > 512 * 1024 * 1024) showResult("This file exceeds the 512 MiB import limit.", true);
  });

  importForm.addEventListener("submit", async (event) => {
    event.preventDefault();
    const file = fileInput.files && fileInput.files[0];
    if (!file || importButton.disabled) return;
    importButton.disabled = true;
    importButton.textContent = "Importing…";
    showResult("Uploading and validating the export. Keep this page open…");
    try {
      const progress = byId("import-progress");
      const progressLabel = byId("import-progress-label");
      byId("import-progress-wrap").hidden = false;
      progress.hidden = false;
      progress.value = 0;
      progressLabel.textContent = "Uploading… 0%";
      invalidateOverviewCache();
      const payload = await uploadFile(file, (loaded, total) => {
        const percent = Math.min(100, Math.round(loaded / total * 100));
        progress.value = percent;
        progressLabel.textContent = percent >= 100
          ? "Upload sent · waiting for HEX to finish indexing…"
          : "Uploading… " + percent + "%";
      });
      progress.value = 100;
      progressLabel.textContent = "Import complete.";
      const message = payload.duplicate
        ? "This exact export was already imported. No duplicate import was created."
        : "Import accepted. HEX stored the source export and indexed " + payload.workout_count + " workout(s), plus available sleep and recovery data.";
      showResult(message + " Import ID: " + payload.id + ".");
      window.dispatchEvent(new Event("hex:data-invalidated"));
      state.imports.offset = 0;
      state.workouts.offset = 0;
      await Promise.all([loadImports(), loadWorkouts(), loadRunningSummary(), loadRecoveryReadiness(), loadRunningRecords(), loadRunningEfforts(), loadRunningDiagnostics()]);
    } catch (error) {
      showResult(error instanceof Error ? error.message : "Import failed.", true);
    } finally {
      importButton.disabled = false;
      importButton.innerHTML = 'Import export <span aria-hidden="true">→</span>';
    }
  });

  byId("workout-detail-close").addEventListener("click", () => {
    byId("workout-detail-section").hidden = true;
    byId("workout-detail-section").dataset.open = "false";
    byId("workout-detail-content").replaceChildren();
  });

  byId("export-workouts-csv").addEventListener("click", () => {
    const params = new URLSearchParams();
    const query = params.toString();
    window.location.assign("/api/workouts/export.csv" + (query ? "?" + query : ""));
  });

  for (const kind of ["workouts", "imports"]) {
    const prefix = kind === "workouts" ? "workout" : "imports";
    byId(prefix + "-prev").addEventListener("click", () => {
      state[kind].offset = Math.max(0, state[kind].offset - pageSize);
      kind === "workouts" ? loadWorkouts() : loadImports();
    });
    byId(prefix + "-next").addEventListener("click", () => {
      state[kind].offset += pageSize;
      kind === "workouts" ? loadWorkouts() : loadImports();
    });
  }

  const loadRunningSummary = async () => {
    const message = byId("running-message");
    const content = byId("running-dashboard-content");
    try {
      const summary = await requestJSON("/api/running/summary");
      const factor = summary.unit === "mi" ? 1 / 1.609344 : 1;
      const unit = summary.unit || "km";
      const distance = summary.current_week.distance_km * factor;
      const goal = summary.weekly_distance_goal_km * factor;
      byId("running-week-label").textContent = "Week of " + summary.current_week.start_date;
      byId("running-distance").textContent = formatNumber(distance, 1) + " " + unit;
      byId("running-distance-goal").textContent = goal > 0
        ? formatNumber(distance, 1) + " of " + formatNumber(goal, 1) + " " + unit
        : "No weekly distance goal set";
      byId("running-distance-progress").style.width = goal > 0 ? Math.min(100, distance / goal * 100) + "%" : "0%";
      byId("running-runs").textContent = String(summary.current_week.runs);
      byId("running-runs-goal").textContent = summary.current_week.runs + " of " + summary.weekly_run_goal + " runs";
      byId("running-runs-progress").style.width = Math.min(100, summary.current_week.runs / summary.weekly_run_goal * 100) + "%";
      byId("running-streak").textContent = summary.streak_weeks + (summary.streak_weeks === 1 ? " week" : " weeks");
      const annualDistance = Number(summary.annual_distance_km || 0) * factor;
      const annualGoal = Number(summary.annual_distance_goal_km || 0) * factor;
      const annualMilestone = Number(summary.annual_milestone_km || 0) * factor;
      const annualPercent = annualGoal > 0 ? annualDistance / annualGoal * 100 : 0;
      byId("annual-year").textContent = summary.year || String(new Date().getFullYear());
      byId("annual-distance").textContent = formatNumber(annualDistance, 1) + " " + unit;
      byId("annual-goal").textContent = formatNumber(annualGoal, 1) + " " + unit;
      byId("annual-progress-fill").style.width = Math.min(100, annualPercent) + "%";
      byId("annual-progress-track").setAttribute("aria-valuenow", String(Math.min(100, annualPercent)));
      byId("annual-progress-meta").textContent = annualGoal > 0
        ? formatNumber(Math.max(0, annualGoal - annualDistance), 1) + " " + unit + " to go · " + formatNumber(annualPercent, 1) + "% complete"
        : "Set an annual distance goal in Settings to track progress.";
      const nextMilestone = annualGoal > 0 && annualMilestone > 0 && annualDistance < annualGoal
        ? Math.min(annualGoal, Math.ceil((annualDistance + 0.000001) / annualMilestone) * annualMilestone) : null;
      byId("annual-progress-milestone").textContent = nextMilestone != null
        ? "Next milestone: " + formatNumber(nextMilestone, 1) + " " + unit + " · " + formatNumber(Math.max(0, nextMilestone - annualDistance), 1) + " " + unit + " to go"
        : annualGoal > 0 && annualDistance >= annualGoal ? "Annual goal reached. Great work!" : "";

      const longRunTarget = summary.long_run_goal_km * factor;
      byId("running-longest-week").textContent = formatNumber(summary.longest_run_this_week_km * factor, 1) + " " + unit;
      byId("running-longest-week-meta").textContent = longRunTarget > 0 ? "Target " + formatNumber(longRunTarget, 1) + " " + unit : "Current Monday–Sunday week";
      byId("running-longest-8w").textContent = formatNumber(summary.longest_run_8_weeks_km * factor, 1) + " " + unit;
      byId("running-longest-8w-meta").textContent = summary.longest_run_8_weeks_date ? formatDate(summary.longest_run_8_weeks_date) : "No runs recorded";
      byId("running-latest-long").textContent = summary.latest_long_run_km == null ? "—" : formatNumber(summary.latest_long_run_km * factor, 1) + " " + unit;
      byId("running-latest-long-meta").textContent = summary.latest_long_run_date ? formatDate(summary.latest_long_run_date) : (longRunTarget > 0 ? "No run has reached " + formatNumber(longRunTarget, 1) + " " + unit : "Long-run target disabled");
      byId("running-7d-distance").textContent = formatNumber(summary.last_7_days.distance_km * factor, 1) + " " + unit;
      byId("running-7d-runs").textContent = summary.last_7_days.runs + (summary.last_7_days.runs === 1 ? " run" : " runs");
      byId("running-28d-distance").textContent = formatNumber(summary.last_28_days.distance_km * factor, 1) + " " + unit;
      byId("running-28d-runs").textContent = summary.last_28_days.runs + (summary.last_28_days.runs === 1 ? " run" : " runs");
      byId("running-days-since").textContent = summary.days_since_last_run == null ? "—" : String(summary.days_since_last_run);
      byId("running-last-run").textContent = summary.days_since_last_run == null ? "No runs yet" : summary.days_since_last_run === 0 ? "Last run today" : "Last run " + summary.days_since_last_run + "d ago";
      renderRunningChart(summary.weeks.slice(-12), factor, unit);
      message.hidden = true;
      content.hidden = false;
    } catch (error) {
      content.hidden = true;
      message.textContent = error instanceof Error ? error.message : "Could not load running summary.";
      message.classList.add("error");
    }
  };

  const loadRecoveryReadiness = async () => {
    const message = byId("recovery-message");
    const content = byId("recovery-content");
    try {
      const [data, summary, profile] = await Promise.all([
        requestJSON("/api/recovery/readiness"),
        requestJSON("/api/running/summary"),
        requestJSON("/api/profile")
      ]);
      const unit = profile.distance_unit || "km";
      const factor = unit === "mi" ? 1 / 1.609344 : 1;
      byId("recovery-updated").textContent = data.updated_at ? "Data through " + data.updated_at : "No recovery data";
      byId("recovery-recommendation").textContent = data.recommendation || "EASY";
      byId("recovery-score").textContent = data.readiness_score == null ? "—" : data.readiness_score + " / 100";
      byId("recovery-confidence").textContent = "Confidence " + (data.confidence ?? 0) + "%";
      byId("recovery-sleep").textContent = data.latest_sleep_hours == null ? "—" : hoursMinutesLabel(data.latest_sleep_hours * 3600);
      const sleepScore = data.sleep_score == null ? "" : "Sleep score " + data.sleep_score + "/100 · ";
      byId("recovery-sleep-baseline").textContent = sleepScore + (data.baseline_sleep_hours == null
        ? "Building your personal baseline" : "Baseline " + hoursMinutesLabel(data.baseline_sleep_hours * 3600));
      const sleep = data.latest_sleep;
      byId("recovery-stages").textContent = sleep
        ? "Deep " + hoursMinutesLabel(sleep.deep_seconds) + " · REM " + hoursMinutesLabel(sleep.rem_seconds) +
          " · Core " + hoursMinutesLabel(sleep.core_seconds) + " · Awake " + hoursMinutesLabel(sleep.awake_seconds)
        : "Sleep stages will appear after the next import.";
      const signals = [];
      if (data.latest_hrv != null) signals.push("HRV " + formatNumber(data.latest_hrv, 1) + " ms" + (data.baseline_hrv == null ? "" : " (baseline " + formatNumber(data.baseline_hrv, 1) + ")"));
      if (data.latest_resting_heart_rate != null) signals.push("Resting HR " + formatNumber(data.latest_resting_heart_rate, 0) + " bpm" + (data.baseline_resting_heart_rate == null ? "" : " (baseline " + formatNumber(data.baseline_resting_heart_rate, 0) + ")"));
      if (data.training_load_ratio != null) signals.push("7-day load " + formatNumber(data.training_load_ratio, 2) + "× usual");
      byId("recovery-signals").textContent = signals.length ? signals.join(" · ") : "HRV, resting heart rate and training load appear here as data becomes available.";
      const reasons = byId("recovery-reasons");
      reasons.replaceChildren();
      for (const reason of data.reasons || []) { const item = document.createElement("li"); item.textContent = reason; reasons.appendChild(item); }

      const completedWeeks = (summary.weeks || []).slice(0, -1).slice(-4);
      const recentRuns = completedWeeks.reduce((total, week) => total + Number(week.runs || 0), 0);
      const recentDistanceKM = completedWeeks.reduce((total, week) => total + Number(week.distance_km || 0), 0);
      const routeBox = byId("route-recommendation");
      const routeDistance = byId("route-recommendation-distance");
      const routeDetail = byId("route-recommendation-detail");
      if (completedWeeks.length >= 3 && recentRuns >= 3 && recentDistanceKM > 0) {
        const typicalRunKM = recentDistanceKM / recentRuns;
        const sleepRatio = data.latest_sleep_hours != null && data.baseline_sleep_hours > 0
          ? Math.min(1, data.latest_sleep_hours / data.baseline_sleep_hours) : 0.85;
        const score = data.readiness_score == null ? 60 : data.readiness_score;
        const recommendation = String(data.recommendation || "EASY").toUpperCase();
        let multiplier = recommendation === "LONG" ? 1.15 : recommendation === "HARD" ? 0.95 : recommendation === "SKIP" ? 0 : 0.75;
        multiplier *= Math.min(1, Math.max(0.55, 0.65 + (score / 100) * 0.35));
        if (recommendation !== "SKIP") multiplier *= Math.min(1, Math.max(0.6, sleepRatio));
        const suggestedKM = Math.max(0, typicalRunKM * multiplier);
        routeBox.hidden = false;
        routeDistance.textContent = recommendation === "SKIP"
          ? "Rest day · 0 " + unit
          : formatNumber(suggestedKM * factor, 1) + " " + unit;
        routeDetail.textContent = recommendation === "SKIP"
          ? "Recovery signals suggest skipping the run today. Reassess tomorrow."
          : "Suggested route based on your average run over the last " + completedWeeks.length +
            " completed weeks, adjusted for today's recovery and sleep. Typical run: " +
            formatNumber(typicalRunKM * factor, 1) + " " + unit + ".";
      } else {
        routeBox.hidden = true;
      }
      content.hidden = false;
      message.hidden = true;
    } catch (error) {
      content.hidden = true;
      message.textContent = error instanceof Error ? error.message : "Recovery guidance is temporarily unavailable.";
      message.classList.add("error");
    }
  };

  const loadRunningRecords = async () => {
    try {
      const [records, profile] = await Promise.all([
        requestJSON("/api/running/records"),
        requestJSON("/api/profile")
      ]);
      const unit = profile.distance_unit || "km";
      const factor = unit === "mi" ? 1 / 1.609344 : 1;
      byId("running-record-count").textContent = records.total_runs + " recorded runs";
      byId("running-record-distance").textContent = records.longest_distance_km == null
        ? "—" : formatNumber(records.longest_distance_km * factor, 2) + " " + unit;
      byId("running-record-distance-date").textContent = records.longest_distance_date ? formatDate(records.longest_distance_date) : "No distance data";
      if (records.fastest_pace_seconds_per_km == null) {
        byId("running-record-pace").textContent = "—";
        byId("running-record-pace-date").textContent = "No pace data";
      } else {
        const paceSeconds = Math.round(records.fastest_pace_seconds_per_km * (unit === "mi" ? 1.609344 : 1));
        byId("running-record-pace").textContent = Math.floor(paceSeconds / 60) + ":" + String(paceSeconds % 60).padStart(2, "0") + " / " + unit;
        byId("running-record-pace-date").textContent = formatDate(records.fastest_pace_date);
      }
      byId("running-record-duration").textContent = records.longest_duration_seconds == null
        ? "—" : durationLabel(records.longest_duration_seconds);
      byId("running-record-duration-date").textContent = records.longest_duration_date ? formatDate(records.longest_duration_date) : "No duration data";
    } catch (_recordsError) {
      byId("running-record-count").textContent = "All-time records are temporarily unavailable.";
    }
  };

  const loadRunningEfforts = async () => {
    const message = byId("running-efforts-message");
    const wrap = byId("running-efforts-wrap");
    const rows = byId("running-efforts-rows");
    try {
      const [efforts, profile] = await Promise.all([
        requestJSON("/api/running/efforts"),
        requestJSON("/api/profile")
      ]);
      const unit = profile.distance_unit || "km";
      rows.replaceChildren();
      for (const effort of efforts) {
        const row = document.createElement("tr");
        appendCell(row, effort.label);
        appendCell(row, durationLabel(effort.duration_seconds), "numeric");
        const paceSeconds = Math.round(effort.pace_seconds_per_km * (unit === "mi" ? 1.609344 : 1));
        const pace = Math.floor(paceSeconds / 60) + ":" + String(paceSeconds % 60).padStart(2, "0") + " / " + unit;
        appendCell(row, pace, "numeric");
        appendCell(row, formatDate(effort.date));
        rows.appendChild(row);
      }
      wrap.hidden = efforts.length === 0;
      message.hidden = efforts.length > 0;
      if (efforts.length === 0) message.textContent = "No complete GPS efforts found yet. Routes need timestamped location samples.";
    } catch (_error) {
      wrap.hidden = true;
      message.textContent = "Best efforts are temporarily unavailable.";
    }
  };

  const loadRunningDiagnostics = async () => {
    const message = byId("running-diagnostics-message");
    const summary = byId("running-diagnostics-summary");
    const wrap = byId("running-diagnostics-wrap");
    const rows = byId("running-diagnostics-rows");
    try {
      const data = await requestJSON("/api/running/diagnostics");
      byId("gps-total-samples").textContent = formatNumber(data.total_samples, 0);
      byId("gps-workout-count").textContent = data.total_workouts + " routes";
      byId("gps-median-interval").textContent = data.median_interval_seconds + " s";
      byId("gps-p90-interval").textContent = "P90 " + data.p90_interval_seconds + " s";
      byId("gps-longest-gap").textContent = durationLabel(data.longest_gap_seconds);
      byId("gps-p99-interval").textContent = "P99 interval " + data.p99_interval_seconds + " s";
      rows.replaceChildren();
      for (const workout of data.workouts || []) {
        const row = document.createElement("tr");
        appendCell(row, formatDate(workout.date));
        appendCell(row, formatNumber(workout.total_samples, 0), "numeric");
        appendCell(row, workout.median_interval_seconds + " / " + workout.p90_interval_seconds + " s", "numeric");
        appendCell(row, workout.longest_gap_seconds + " s", "numeric");
        appendCell(row, workout.rejected_accuracy + " / " + workout.rejected_jumps + " / " + workout.gap_breaks, "numeric");
        appendCell(row, formatNumber(workout.reconstructed_distance_meters / 1000, 2) + " km", "numeric");
        appendCell(row, formatNumber(workout.longest_continuous_meters / 1000, 2) + " km", "numeric");
        rows.appendChild(row);
      }
      summary.hidden = false;
      wrap.hidden = data.workouts.length === 0;
      message.hidden = data.workouts.length > 0;
      if (!data.workouts.length) message.textContent = "No timestamped GPS routes found.";
    } catch (error) {
      summary.hidden = true;
      wrap.hidden = true;
      message.textContent = error instanceof Error ? error.message : "GPS diagnostics are temporarily unavailable.";
      message.classList.add("error");
    }
  };

  const renderRunningChart = (weeks, factor, unit) => {
    const chart = byId("running-chart");
    chart.replaceChildren();
    const maxDistance = Math.max(1,
      ...weeks.map((week) => week.distance_km * factor),
      ...weeks.map((week) => (week.average_4_week_km || 0) * factor),
      ...weeks.map((week) => (week.average_8_week_km || 0) * factor));
    const axis = document.createElement("div");
    axis.className = "running-chart-axis";
    for (const value of [maxDistance, maxDistance / 2, 0]) {
      const label = document.createElement("span");
      label.textContent = formatNumber(value, 0) + " " + unit;
      axis.appendChild(label);
    }
    const plot = document.createElement("div");
    plot.className = "running-chart-plot";
    const columns = document.createElement("div");
    columns.className = "running-chart-columns";
    const svgNS = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(svgNS, "svg");
    svg.setAttribute("class", "running-average-line");
    svg.setAttribute("viewBox", "0 0 1200 100");
    svg.setAttribute("preserveAspectRatio", "none");
    svg.setAttribute("aria-hidden", "true");
    const coords = [];
    const coords8 = [];
    weeks.forEach((week, index) => {
      const column = document.createElement("div");
      column.className = "running-week";
      const bars = document.createElement("div");
      bars.className = "running-bars";
      bars.title = week.start_date + ": " + formatNumber(week.distance_km * factor, 1) + " " + unit;
      const bar = document.createElement("span");
      bar.className = "running-bar";
      bar.style.height = Math.max(1, week.distance_km * factor / maxDistance * 100) + "%";
      bars.appendChild(bar);
      if (week.average_4_week_km != null) {
        const average = week.average_4_week_km * factor;
        const x = weeks.length === 1 ? 600 : index / (weeks.length - 1) * 1200;
        const y = 100 - average / maxDistance * 100;
        coords.push((coords.length ? "L" : "M") + x + " " + y);
      }
      if (week.average_8_week_km != null) {
        const average8 = week.average_8_week_km * factor;
        const x8 = weeks.length === 1 ? 600 : index / (weeks.length - 1) * 1200;
        const y8 = 100 - average8 / maxDistance * 100;
        coords8.push((coords8.length ? "L" : "M") + x8 + " " + y8);
      }
      const label = document.createElement("small");
      const date = new Date(week.start_date + "T12:00:00");
      label.textContent = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short" }).format(date);
      column.append(bars, label);
      columns.appendChild(column);
    });
    if (coords.length > 1) {
      const path = document.createElementNS(svgNS, "path");
      path.setAttribute("d", coords.join(" "));
      path.setAttribute("class", "running-average-path");
      svg.appendChild(path);
    }
    if (coords8.length > 1) {
      const path8 = document.createElementNS(svgNS, "path");
      path8.setAttribute("d", coords8.join(" "));
      path8.setAttribute("class", "running-average-8-path");
      svg.appendChild(path8);
    }
    plot.append(columns, svg);
    chart.append(axis, plot);
  };

  document.querySelectorAll("[data-view-target]").forEach((button) => {
    button.addEventListener("click", () => setAppView(button.dataset.viewTarget));
  });
  document.querySelectorAll("[data-settings-target]").forEach((button) => {
    button.addEventListener("click", () => setSettingsSection(button.dataset.settingsTarget));
  });
  byId("create-ingest-token").addEventListener("click", () => {
    if (!window.confirm("Rotate the HealthExport token? The current token will stop working immediately. Update HealthExport with the new header after it is generated.")) return;
    createIngestToken(false);
  });
  byId("revoke-ingest-token").addEventListener("click", async () => {
    if (!window.confirm("Revoke the active HealthExport token? Future uploads will fail until you create a new one.")) return;
    const revokeButton = byId("revoke-ingest-token");
    revokeButton.disabled = true;
    byId("create-ingest-token").disabled = true;
    byId("ingest-token-message").textContent = "Revoking token…";
    try {
      const response = await fetch("/api/ingest-token", { method: "DELETE", cache: "no-store" });
      const payload = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(payload.error || "Could not revoke token.");
      byId("ingest-token-output").hidden = true;
      byId("ingest-token-value").textContent = "";
      byId("ingest-token-message").textContent = "Token revoked. HealthExport uploads remain disconnected until a new token is generated.";
    } catch (error) {
      byId("ingest-token-message").textContent = error.message || "Could not revoke token.";
    } finally {
      revokeButton.disabled = false;
      byId("create-ingest-token").disabled = false;
      await refreshIngestTokenStatus();
    }
  });
  byId("copy-ingest-token").addEventListener("click", () => copyText(byId("ingest-token-value"), byId("ingest-token-message"), "Authorization header"));
  byId("copy-ingest-endpoint").addEventListener("click", () => copyText(byId("ingest-endpoint"), byId("ingest-token-message"), "Ingestion URL"));
  byId("onboarding-copy-token").addEventListener("click", () => copyText(byId("onboarding-token-value"), byId("onboarding-token-message"), "Authorization header"));
  byId("onboarding-copy-endpoint").addEventListener("click", () => copyText(byId("onboarding-ingest-endpoint"), byId("onboarding-token-message"), "Ingestion URL"));
  byId("onboarding-create-token").addEventListener("click", () => createIngestToken(true));
  byId("onboarding-finish").addEventListener("click", () => completeOnboarding().catch((error) => { byId("onboarding-token-message").textContent = error.message; }));
  byId("onboarding-skip").addEventListener("click", () => completeOnboarding().catch((error) => { byId("onboarding-token-message").textContent = error.message; }));

  refreshVersion();
  initializeApp();
})();
