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

// Social provider buttons (mockup): report which provider was chosen.
document.querySelectorAll<HTMLButtonElement>("[data-provider]").forEach((btn) => {
  btn.addEventListener("click", () => {
    const status = document.querySelector<HTMLElement>('[data-form-status="login-form"]');
    if (status) {
      status.textContent =
        `Design mockup — Continue with ${btn.dataset.provider ?? "provider"} connects in the functions step.`;
    }
  });
});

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

// OTP resend (mockup): 30s countdown before another code can be requested.
const resendBtn = document.querySelector<HTMLButtonElement>("#resend-btn");
const resendNote = document.querySelector<HTMLElement>("#resend-note");
resendBtn?.addEventListener("click", () => {
  let seconds = 30;
  resendBtn.disabled = true;
  if (resendNote) resendNote.textContent = `— new code in ${seconds}s`;
  const timer = window.setInterval(() => {
    seconds -= 1;
    if (seconds <= 0) {
      window.clearInterval(timer);
      resendBtn.disabled = false;
      resendBtn.textContent = "Resend code";
      if (resendNote) resendNote.textContent = "— sent (mockup)";
      return;
    }
    resendBtn.textContent = `Resend in ${seconds}s`;
  }, 1000);
  resendBtn.textContent = `Resend in ${seconds}s`;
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
