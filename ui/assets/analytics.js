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