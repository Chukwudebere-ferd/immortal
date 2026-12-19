(() => {
  // frontend/app.ts
  var menuBtn = document.querySelector(".menu-btn");
  var nav = document.querySelector("#primary-nav");
  menuBtn?.addEventListener("click", () => {
    const open = nav?.classList.toggle("open") ?? false;
    menuBtn.setAttribute("aria-expanded", String(open));
  });
  var sideBtn = document.querySelector(".side-btn");
  var shell = document.querySelector(".shell");
  sideBtn?.addEventListener("click", () => {
    const open = shell?.classList.toggle("side-open") ?? false;
    sideBtn.setAttribute("aria-expanded", String(open));
  });
  var year = document.querySelector("#year");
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
  document.querySelectorAll("[data-provider]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const status = document.querySelector('[data-form-status="login-form"]');
      if (status) {
        status.textContent = `Design mockup \u2014 Continue with ${btn.dataset.provider ?? "provider"} connects in the functions step.`;
      }
    });
  });
  var otpBoxes = document.querySelectorAll(".otp-box");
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
  var resendBtn = document.querySelector("#resend-btn");
  var resendNote = document.querySelector("#resend-note");
  resendBtn?.addEventListener("click", () => {
    let seconds = 30;
    resendBtn.disabled = true;
    if (resendNote) resendNote.textContent = `\u2014 new code in ${seconds}s`;
    const timer = window.setInterval(() => {
      seconds -= 1;
      if (seconds <= 0) {
        window.clearInterval(timer);
        resendBtn.disabled = false;
        resendBtn.textContent = "Resend code";
        if (resendNote) resendNote.textContent = "\u2014 sent (mockup)";
        return;
      }
      resendBtn.textContent = `Resend in ${seconds}s`;
    }, 1e3);
    resendBtn.textContent = `Resend in ${seconds}s`;
  });
  var statusFilter = document.querySelector("#status-filter");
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
})();
