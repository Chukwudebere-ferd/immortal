// Shared page behaviour: menus, mock forms, password toggle, filters.

const menuBtn = document.querySelector<HTMLButtonElement>(".menu-btn");
const nav = document.querySelector<HTMLElement>("#primary-nav");
menuBtn?.addEventListener("click", () => {
  const open = nav?.classList.toggle("open") ?? false;
  menuBtn.setAttribute("aria-expanded", String(open));
});

const sideBtn = document.querySelector<HTMLButtonElement>(".side-btn");
const shell = document.querySelector<HTMLElement>(".shell");
sideBtn?.addEventListener("click", () => {
  const open = shell?.classList.toggle("side-open") ?? false;
  sideBtn.setAttribute("aria-expanded", String(open));
});

const year = document.querySelector("#year");
if (year) year.textContent = String(new Date().getFullYear());

function setStatus(form: HTMLFormElement, text: string): void {
  const status = document.querySelector<HTMLElement>(
    `[data-form-status="${form.id}"]`,
  );
  if (status) status.textContent = text;
}

// Mockup forms (Step 2): loader on the action button, then an honest status line.
document.querySelectorAll<HTMLFormElement>("form[data-mock]").forEach((form) => {
  form.addEventListener("submit", (event: SubmitEvent) => {
    event.preventDefault();
    const button = form.querySelector<HTMLButtonElement>("button[type='submit']");
    if (!button || button.classList.contains("loading")) return;
    button.classList.add("loading");
    button.disabled = true;
    setStatus(form, "");
    window.setTimeout(() => {
      button.classList.remove("loading");
      button.disabled = false;
      setStatus(form, form.dataset.done ?? "Design mockup — this connects in the functions step.");
    }, 900);
  });
});

// Password visibility toggle (eye button next to password fields).
document.querySelectorAll<HTMLButtonElement>("[data-toggle-password]").forEach((btn) => {
  btn.addEventListener("click", () => {
    const input = btn.closest(".password-wrap")?.querySelector<HTMLInputElement>("input");
    if (!input) return;
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    btn.setAttribute("aria-pressed", String(show));
    btn.setAttribute("aria-label", show ? "Hide password" : "Show password");
  });
});

// OAuth outcomes redirect back to /auth with ?error=... — surface them honestly.
const oauthError = new URLSearchParams(window.location.search).get("error");
if (oauthError) {
  const messages: Record<string, string> = {
    oauth_not_configured: "That sign-in provider isn't configured yet.",
    oauth_state: "Sign-in expired. Try again.",
    oauth_email: "No verified email was returned by that provider.",
    oauth_failed: "Provider sign-in failed. Try again or use email.",
  };
  const loginForm = document.querySelector<HTMLFormElement>("#login-form");
  if (loginForm) setStatus(loginForm, messages[oauthError] ?? "Provider sign-in failed. Try again.");
}

// OTP boxes: auto-advance, backspace to previous, paste fills the code.
const otpBoxes = document.querySelectorAll<HTMLInputElement>(".otp-box");
otpBoxes.forEach((box, index) => {
  box.addEventListener("input", () => {
    box.value = box.value.replace(/\D/g, "").slice(-1);
    if (box.value !== "" && index < otpBoxes.length - 1) {
      otpBoxes[index + 1]?.focus();
    }
  });
  box.addEventListener("keydown", (event: KeyboardEvent) => {
    if (event.key === "Backspace" && box.value === "" && index > 0) {
      otpBoxes[index - 1]?.focus();
    }
  });
  box.addEventListener("paste", (event: ClipboardEvent) => {
    const digits = (event.clipboardData?.getData("text") ?? "").replace(/\D/g, "");
    if (digits.length === 0) return;
    event.preventDefault();
    digits.slice(0, otpBoxes.length).split("").forEach((digit, i) => {
      const target = otpBoxes[i];
      if (target) target.value = digit;
    });
    otpBoxes[Math.min(digits.length, otpBoxes.length) - 1]?.focus();
  });
});

// OTP resend: ask the server for a fresh code, then a 30s countdown before another.
const resendBtn = document.querySelector<HTMLButtonElement>("#resend-btn");
const resendNote = document.querySelector<HTMLElement>("#resend-note");
function startResendCountdown(): void {
  if (!resendBtn) return;
  let seconds = 30;
  resendBtn.disabled = true;
  if (resendNote) resendNote.textContent = `— new code in ${seconds}s`;
  const timer = window.setInterval(() => {
    seconds -= 1;
    if (seconds <= 0) {
      window.clearInterval(timer);
      resendBtn.disabled = false;
      resendBtn.textContent = "Resend code";
      if (resendNote) resendNote.textContent = "— sent";
      return;
    }
    resendBtn.textContent = `Resend in ${seconds}s`;
  }, 1000);
  resendBtn.textContent = `Resend in ${seconds}s`;
}
resendBtn?.addEventListener("click", async () => {
  const email = new URLSearchParams(window.location.search).get("email") ?? "";
  resendBtn.disabled = true;
  if (resendNote) resendNote.textContent = "— sending…";
  try {
    const res = await postAuthJSON("/api/auth/otp/send", { email });
    if (!res.ok) {
      if (resendNote) resendNote.textContent = `— ${res.data.error ?? "couldn't send a new code"}`;
      resendBtn.disabled = false;
      return;
    }
    startResendCountdown();
  } catch (err) {
    if (resendNote) {
      resendNote.textContent =
        err instanceof DOMException && err.name === "AbortError"
          ? "— timed out, try again"
          : "— network error, try again";
    }
    resendBtn.disabled = false;
  }
});

// Dashboard: filter monitor rows by status select.
const statusFilter = document.querySelector<HTMLSelectElement>("#status-filter");
statusFilter?.addEventListener("change", () => {
  const value = statusFilter.value;
  document.querySelectorAll<HTMLElement>("[data-status-row]").forEach((row) => {
    row.style.display =
      value === "all" || row.dataset.status === value ? "" : "none";
  });
});

// Search inputs filtering rows: data-filter-target="#monitor-rows li"
document.querySelectorAll<HTMLInputElement>("[data-filter-target]").forEach((input) => {
  input.addEventListener("input", () => {
    const query = input.value.trim().toLowerCase();
    const selector = input.dataset.filterTarget ?? "";
    document.querySelectorAll<HTMLElement>(selector).forEach((row) => {
      row.style.display =
        query === "" || row.textContent.toLowerCase().includes(query) ? "" : "none";
    });
  });
});

// --- Auth API (login/create, OTP verify, forgot/reset, logout, session email) ---
async function postAuthJSON(
  url: string,
  body: unknown,
): Promise<{ ok: boolean; data: Record<string, string> }> {
  // 15s timeout so a hung network can't leave the button spinning forever.
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), 15000);
  try {
    const res = await fetch(url, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
      signal: controller.signal,
    });
    const data = (await res.json().catch(() => ({}))) as Record<string, string>;
    return { ok: res.ok, data };
  } finally {
    window.clearTimeout(timer);
  }
}

function networkErrorText(err: unknown): string {
  return err instanceof DOMException && err.name === "AbortError"
    ? "Request timed out — check your connection and try again."
    : "Network error — check your connection and try again.";
}

function setBusy(button: HTMLButtonElement | null, busy: boolean): void {
  if (!button) return;
  button.classList.toggle("loading", busy);
  button.disabled = busy;
}

function wireAuthForm(
  selector: string,
  submit: () => Promise<{ ok: boolean; data: Record<string, string> }>,
  failText: string,
): void {
  const form = document.querySelector<HTMLFormElement>(selector);
  form?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const button = form.querySelector<HTMLButtonElement>("button[type='submit']");
    if (button?.disabled) return;
    setBusy(button, true);
    setStatus(form, "");
    try {
      const res = await submit();
      if (!res.ok) {
        setStatus(form, res.data.error ?? failText);
        return;
      }
      if (res.data.redirect) window.location.href = res.data.redirect;
      else if (res.data.message) setStatus(form, res.data.message);
    } catch (err) {
      setStatus(form, networkErrorText(err));
    } finally {
      setBusy(button, false);
    }
  });
}

wireAuthForm(
  "#login-form",
  () =>
    postAuthJSON("/api/auth/login", {
      email: document.querySelector<HTMLInputElement>("#login-email")?.value ?? "",
      password: document.querySelector<HTMLInputElement>("#login-password")?.value ?? "",
    }),
  "Sign-in failed. Try again.",
);

wireAuthForm(
  "#otp-form",
  () => {
    const email = new URLSearchParams(window.location.search).get("email") ?? "";
    const code = Array.from(document.querySelectorAll<HTMLInputElement>(".otp-box"))
      .map((box) => box.value)
      .join("");
    return postAuthJSON("/api/auth/otp/verify", { email, code });
  },
  "Verification failed. Try again.",
);

wireAuthForm(
  "#forgot-form",
  async () => {
    const res = await postAuthJSON("/api/auth/forgot", {
      email: document.querySelector<HTMLInputElement>("#forgot-email")?.value ?? "",
    });
    if (!res.ok) return res;
    // Same honest message whether or not the account exists.
    return {
      ok: true,
      data: { message: "If an account exists for that email, a reset link is on its way." },
    };
  },
  "Request failed. Try again.",
);

wireAuthForm(
  "#reset-form",
  () =>
    postAuthJSON("/api/auth/reset", {
      token: new URLSearchParams(window.location.search).get("token") ?? "",
      newPassword: document.querySelector<HTMLInputElement>("#reset-password")?.value ?? "",
    }),
  "Reset failed. Try again.",
);

// Show the signed-in email in dashboard/admin sidebars (pages are server-gated too).
void fetch("/api/auth/me", { credentials: "same-origin" })
  .then((res) => (res.ok ? res.json() : null))
  .then((data: { email?: string } | null) => {
    if (data?.email) {
      document.querySelectorAll<HTMLElement>("[data-user-email]").forEach((el) => {
        el.textContent = data.email ?? "";
      });
    }
  })
  .catch(() => {});

// Provider buttons: show the spinner while the browser heads to GitHub/Google
// (navigation still proceeds; the class only blocks double-clicks meanwhile).
document.querySelectorAll<HTMLAnchorElement>(".provider-btn").forEach((link) => {
  link.addEventListener("click", () => {
    link.classList.add("loading");
  });
});

// Sign out links (dashboard/admin sidebars).
document.querySelectorAll<HTMLAnchorElement>("[data-logout]").forEach((link) => {
  link.addEventListener("click", async (event) => {
    event.preventDefault();
    await postAuthJSON("/api/auth/logout", {}).catch(() => null);
    window.location.href = "/auth/";
  });
});
