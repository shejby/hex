(() => {
  const byId = (id) => document.getElementById(id);
  const number = (value) => new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 }).format(value);
  const distance = (km, unit) => unit === "mi" ? km / 1.609344 : km;
  const monthLabel = (value) => {
    const date = new Date(value + "-01T12:00:00");
    return new Intl.DateTimeFormat(undefined, { month: "short", year: "2-digit" }).format(date);
  };
  const cell = (row, value, numeric) => {
    const td = document.createElement("td");
    td.textContent = value;
    if (numeric) td.className = "numeric";
    row.appendChild(td);
  };
  const renderAnnualProgress = (data, profile, unit) => {
    const year = new Intl.DateTimeFormat("en", { timeZone: data.timezone || "UTC", year: "numeric" }).format(new Date());
    const current = (data.years || []).find((item) => item.period === year);
    const totalKM = current ? current.distance_km : 0;
    const total = distance(totalKM, unit);
    const goalKM = Number(profile.annual_distance_goal_km || 0);
    const goal = distance(goalKM, unit);
    const remaining = Math.max(0, goal - total);
    const percent = goal > 0 ? total / goal * 100 : 0;
    byId("annual-year").textContent = year;
    byId("annual-distance").textContent = number(total) + " " + unit;
    byId("annual-goal").textContent = number(goal) + " " + unit;
    byId("annual-progress-fill").style.width = Math.min(100, percent) + "%";
    byId("annual-progress-track").setAttribute("aria-valuenow", String(Math.min(100, percent)));
    byId("annual-progress-meta").textContent = goal > 0
      ? number(remaining) + " " + unit + " to go · " + number(percent) + "% complete"
      : "Set an annual distance goal in Settings to track progress.";
    const interval = Number(profile.annual_milestone_km ?? 100);
    const milestone = goal > 0 && interval > 0 && total < goal ? Math.min(goal, Math.ceil((total + 0.000001) / interval) * interval) : null;
    byId("annual-progress-milestone").textContent = milestone != null
      ? "Next milestone: " + number(milestone) + " " + unit + " · " + number(Math.max(0, milestone - total)) + " " + unit + " to go"
      : goal > 0 && total >= goal ? "Annual goal reached. Great work!" : "";
  };
  const loadData = async () => {
    const message = byId("running-history-message");
    const content = byId("running-history-content");
      const [analyticsResponse, profileResponse] = await Promise.all([
        fetch("/api/running/analytics", { cache: "no-store" }),
        fetch("/api/profile", { cache: "no-store" })
      ]);
      if (!analyticsResponse.ok) throw new Error("Could not load training history.");
      const data = await analyticsResponse.json();
      const profile = profileResponse.ok ? await profileResponse.json() : {};
      const unit = profile.distance_unit || "km";
      const factor = unit === "mi" ? 1 / 1.609344 : 1;
      renderAnnualProgress(data, profile, unit);
      const renderHistoryChart = (chartId, items, labelFor, description) => {
        const chart = byId(chartId);
        chart.replaceChildren();
        const values = items.map((item) => distance(item.distance_km, unit));
        const maxValue = Math.max(1, ...values);
        const step = Math.max(1, Math.ceil(maxValue / 4 / 5) * 5);
        const axisMax = step * 4;
        const axis = document.createElement("div");
        axis.className = "history-chart-axis";
        axis.setAttribute("aria-hidden", "true");
        for (let tick = 4; tick >= 0; tick -= 1) {
          const label = document.createElement("span");
          label.textContent = number(step * tick);
          axis.appendChild(label);
        }
        const plot = document.createElement("div");
        plot.className = "history-chart-plot";
        plot.style.setProperty("--chart-ticks", "5");
        const grid = document.createElement("div");
        grid.className = "history-chart-grid";
        const bars = document.createElement("div");
        bars.className = "history-chart-bars";
        for (const item of items) {
          const value = distance(item.distance_km, unit);
          const column = document.createElement("div");
          column.className = "history-chart-column";
          const bar = document.createElement("span");
          bar.className = "history-chart-bar";
          bar.style.height = Math.max(value > 0 ? 1 : 0, value / axisMax * 100) + "%";
          bar.title = labelFor(item) + ": " + number(value) + " " + unit + " · " + item.runs + " runs";
          const label = document.createElement("small");
          label.textContent = labelFor(item);
          column.append(bar, label);
          bars.appendChild(column);
        }
        plot.append(grid, bars);
        chart.append(axis, plot);
        chart.setAttribute("aria-label", description + ". Vertical axis: distance in " + unit + ".");
      };
      renderHistoryChart("running-month-chart", data.months, (item) => monthLabel(item.period), "Monthly running distance");
      const quarters = new Map();
      for (const month of data.months) {
        const year = Number(month.period.slice(0, 4));
        const monthNumber = Number(month.period.slice(5, 7));
        const quarter = Math.floor((monthNumber - 1) / 3) + 1;
        const key = year + "-Q" + quarter;
        const aggregate = quarters.get(key) || { period: key, distance_km: 0, runs: 0 };
        aggregate.distance_km += Number(month.distance_km) || 0;
        aggregate.runs += Number(month.runs) || 0;
        quarters.set(key, aggregate);
      }
      const quarterItems = [...quarters.values()];
      renderHistoryChart("running-quarter-chart", quarterItems, (item) => item.period, "Quarterly running distance");
      renderHistoryChart("running-year-chart", data.years, (item) => item.period, "Yearly running distance");
      const rows = byId("running-year-rows");
      rows.replaceChildren();
      for (const year of [...data.years].reverse()) {
        const row = document.createElement("tr");
        cell(row, year.period);
        cell(row, number(distance(year.distance_km, unit)) + " " + unit, true);
        cell(row, String(year.runs), true);
        cell(row, String(year.active_weeks), true);
        cell(row, String(year.goal_weeks), true);
        rows.appendChild(row);
      }
      if (!data.years.length) {
        const row = document.createElement("tr");
        const empty = document.createElement("td");
        empty.colSpan = 5;
        empty.textContent = "No running history yet. Import a HealthExport file to get started.";
        row.appendChild(empty);
        rows.appendChild(row);
      }
      message.hidden = true;
      content.hidden = false;
  };

  let loadPromise = null;
  const load = () => {
    if (loadPromise) return loadPromise;
    loadPromise = loadData().catch((error) => {
      const message = byId("running-history-message");
      message.textContent = error instanceof Error ? error.message : "Could not load training history.";
      message.classList.add("error");
      loadPromise = null;
    });
    return loadPromise;
  };

  window.addEventListener("hex:stats-view", load);
  window.addEventListener("hex:data-invalidated", () => {
    loadPromise = null;
    const statsView = document.querySelector('[data-app-view="stats"]');
    if (statsView && !statsView.hidden) load();
  });

  const statsView = document.querySelector('[data-app-view="stats"]');
  if (statsView && !statsView.hidden) load();
})();