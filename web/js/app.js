const menuBtn = document.querySelector(".menu-btn");
const nav = document.querySelector("#primary-nav");
menuBtn?.addEventListener("click", () => {
  const open = nav?.classList.toggle("open") ?? false;
  menuBtn.setAttribute("aria-expanded", String(open));
});
const sideBtn = document.querySelector(".side-btn");
const shell = document.querySelector(".shell");
sideBtn?.addEventListener("click", () => {
  const open = shell?.classList.toggle("side-open") ?? false;
  sideBtn.setAttribute("aria-expanded", String(open));
});
const year = document.querySelector("#year");
if (year) year.textContent = String((/* @__PURE__ */ new Date()).getFullYear());
function setStatus(form, text) {
  const status = document.querySelector(
    `[data-form-status="${form.id}"]`
  );
  if (status) status.textContent = text;
}
document.querySelectorAll("form[data-mock]").forEach((form) => {
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const button = form.querySelector("button[type='submit']");
    if (!button || button.classList.contains("loading")) return;
    button.classList.add("loading");
    button.disabled = true;
    setStatus(form, "");
    window.setTimeout(() => {
      button.classList.remove("loading");
      button.disabled = false;
      setStatus(form, form.dataset.done ?? "Design mockup \u2014 this connects in the functions step.");
    }, 900);
  });
});
document.querySelectorAll("[data-toggle-password]").forEach((btn) => {
  btn.addEventListener("click", () => {
    const input = btn.closest(".password-wrap")?.querySelector("input");
    if (!input) return;
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    btn.setAttribute("aria-pressed", String(show));
    btn.setAttribute("aria-label", show ? "Hide password" : "Show password");
  });
});
const oauthError = new URLSearchParams(window.location.search).get("error");
if (oauthError) {
  const messages = {
    oauth_not_configured: "That sign-in provider isn't configured yet.",
    oauth_state: "Sign-in expired. Try again.",
    oauth_email: "No verified email was returned by that provider.",
    oauth_failed: "Provider sign-in failed. Try again or use email."
  };
  const loginForm = document.querySelector("#login-form");
  if (loginForm) setStatus(loginForm, messages[oauthError] ?? "Provider sign-in failed. Try again.");
}
const otpBoxes = document.querySelectorAll(".otp-box");
otpBoxes.forEach((box, index) => {
  box.addEventListener("input", () => {
    box.value = box.value.replace(/\D/g, "").slice(-1);
    if (box.value !== "" && index < otpBoxes.length - 1) {
      otpBoxes[index + 1]?.focus();
    }
  });
  box.addEventListener("keydown", (event) => {
    if (event.key === "Backspace" && box.value === "" && index > 0) {
      otpBoxes[index - 1]?.focus();
    }
  });
  box.addEventListener("paste", (event) => {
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
const resendBtn = document.querySelector("#resend-btn");
const resendNote = document.querySelector("#resend-note");
function startResendCountdown() {
  if (!resendBtn) return;
  let seconds = 30;
  resendBtn.disabled = true;
  if (resendNote) resendNote.textContent = `\u2014 new code in ${seconds}s`;
  const timer = window.setInterval(() => {
    seconds -= 1;
    if (seconds <= 0) {
      window.clearInterval(timer);
      resendBtn.disabled = false;
      resendBtn.textContent = "Resend code";
      if (resendNote) resendNote.textContent = "\u2014 sent";
      return;
    }
    resendBtn.textContent = `Resend in ${seconds}s`;
  }, 1e3);
  resendBtn.textContent = `Resend in ${seconds}s`;
}
resendBtn?.addEventListener("click", async () => {
  const email = new URLSearchParams(window.location.search).get("email") ?? "";
  resendBtn.disabled = true;
  if (resendNote) resendNote.textContent = "\u2014 sending\u2026";
  try {
    const res = await postAuthJSON("/api/auth/otp/send", { email });
    if (!res.ok) {
      if (resendNote) resendNote.textContent = `\u2014 ${res.data.error ?? "couldn't send a new code"}`;
      resendBtn.disabled = false;
      return;
    }
    startResendCountdown();
  } catch (err) {
    if (resendNote) {
      resendNote.textContent = err instanceof DOMException && err.name === "AbortError" ? "\u2014 timed out, try again" : "\u2014 network error, try again";
    }
    resendBtn.disabled = false;
  }
});
const statusFilter = document.querySelector("#status-filter");
statusFilter?.addEventListener("change", () => {
  const value = statusFilter.value;
  document.querySelectorAll("[data-status-row]").forEach((row) => {
    row.style.display = value === "all" || row.dataset.status === value ? "" : "none";
  });
});
document.querySelectorAll("[data-filter-target]").forEach((input) => {
  input.addEventListener("input", () => {
    const query = input.value.trim().toLowerCase();
    const selector = input.dataset.filterTarget ?? "";
    document.querySelectorAll(selector).forEach((row) => {
      row.style.display = query === "" || row.textContent.toLowerCase().includes(query) ? "" : "none";
    });
  });
});
async function postAuthJSON(url, body) {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), 15e3);
  try {
    const res = await fetch(url, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
      signal: controller.signal
    });
    const data = await res.json().catch(() => ({}));
    return { ok: res.ok, data };
  } finally {
    window.clearTimeout(timer);
  }
}
function networkErrorText(err) {
  return err instanceof DOMException && err.name === "AbortError" ? "Request timed out \u2014 check your connection and try again." : "Network error \u2014 check your connection and try again.";
}
function setBusy(button, busy) {
  if (!button) return;
  button.classList.toggle("loading", busy);
  button.disabled = busy;
}
function wireAuthForm(selector, submit, failText) {
  const form = document.querySelector(selector);
  form?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const button = form.querySelector("button[type='submit']");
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
  () => postAuthJSON("/api/auth/login", {
    email: document.querySelector("#login-email")?.value ?? "",
    password: document.querySelector("#login-password")?.value ?? ""
  }),
  "Sign-in failed. Try again."
);
wireAuthForm(
  "#otp-form",
  () => {
    const email = new URLSearchParams(window.location.search).get("email") ?? "";
    const code = Array.from(document.querySelectorAll(".otp-box")).map((box) => box.value).join("");
    return postAuthJSON("/api/auth/otp/verify", { email, code });
  },
  "Verification failed. Try again."
);
wireAuthForm(
  "#forgot-form",
  async () => {
    const res = await postAuthJSON("/api/auth/forgot", {
      email: document.querySelector("#forgot-email")?.value ?? ""
    });
    if (!res.ok) return res;
    return {
      ok: true,
      data: { message: "If an account exists for that email, a reset link is on its way." }
    };
  },
  "Request failed. Try again."
);
wireAuthForm(
  "#reset-form",
  () => postAuthJSON("/api/auth/reset", {
    token: new URLSearchParams(window.location.search).get("token") ?? "",
    newPassword: document.querySelector("#reset-password")?.value ?? ""
  }),
  "Reset failed. Try again."
);
void fetch("/api/auth/me", { credentials: "same-origin" }).then((res) => res.ok ? res.json() : null).then((data) => {
  if (data?.email) {
    document.querySelectorAll("[data-user-email]").forEach((el) => {
      el.textContent = data.email ?? "";
    });
  }
}).catch(() => {
});
document.querySelectorAll(".provider-btn").forEach((link) => {
  link.addEventListener("click", () => {
    link.classList.add("loading");
  });
});
document.querySelectorAll("[data-logout]").forEach((link) => {
  link.addEventListener("click", async (event) => {
    event.preventDefault();
    await postAuthJSON("/api/auth/logout", {}).catch(() => null);
    window.location.href = "/auth/";
  });
});
