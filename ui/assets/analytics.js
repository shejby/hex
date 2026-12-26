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
  const load = async () => {
    const message = byId("running-history-message");
    const content = byId("running-history-content");
    try {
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
      const chart = byId("running-month-chart");
      chart.replaceChildren();
      const maxDistance = Math.max(1, ...data.months.map((month) => month.distance_km * factor));
      for (const month of data.months) {
        const column = document.createElement("div");
        column.className = "running-month";
        const barArea = document.createElement("div");
        barArea.className = "running-month-bars";
        const bar = document.createElement("span");
        bar.className = "running-month-bar";
        const value = month.distance_km * factor;
        bar.style.height = Math.max(1, value / maxDistance * 100) + "%";
        bar.title = monthLabel(month.period) + ": " + number(value) + " " + unit + " · " + month.runs + " runs";
        barArea.appendChild(bar);
        const label = document.createElement("small");
        label.textContent = monthLabel(month.period);
        column.append(barArea, label);
        chart.appendChild(column);
      }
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
    } catch (error) {
      message.textContent = error instanceof Error ? error.message : "Could not load training history.";
      message.classList.add("error");
    }
  };
  load();
})();