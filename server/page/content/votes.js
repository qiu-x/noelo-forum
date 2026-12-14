document.addEventListener("submit", async (event) => {
  const form = event.target;
  if (!form.matches("form.vote")) return;
  const button = event.submitter;
  if (!button || !window.fetch || !window.AbortSignal?.timeout) return;

  event.preventDefault();
  if (button.disabled) return;

  const buttons = form.querySelectorAll("button");
  const status = form.closest(".post").querySelector(".vote-status");
  const body = new URLSearchParams(new FormData(form));
  body.set(button.name, button.value);
  for (const control of buttons) control.disabled = true;
  status.textContent = "Voting…";

  try {
    const response = await fetch(form.action, {
      method: "POST",
      headers: { Accept: "text/plain" },
      body,
      signal: AbortSignal.timeout(15_000),
    });
    if (response.redirected && new URL(response.url).pathname === "/login") {
      location.assign("/login");
      return;
    }
    if (!response.ok || !response.headers.get("Content-Type")?.startsWith("text/plain")) {
      throw new Error("Missing vote score");
    }
    const direction = response.headers.get("Vote-Direction");
    if (!["+", "-", "0"].includes(direction)) throw new Error("Invalid vote direction");
    const score = await response.text();
    if (!/^-?\d{1,19}$/.test(score)) throw new Error("Invalid vote score");
    form.querySelector(".score").textContent = score;
    for (const control of buttons) {
      const pressed = control.dataset.direction === direction;
      control.setAttribute("aria-pressed", String(pressed));
      control.value = pressed ? "0" : control.dataset.direction;
    }
    status.textContent = "";
  } catch {
    status.textContent = "Couldn’t confirm your vote. Try again.";
  } finally {
    for (const control of buttons) control.disabled = false;
  }
});
