// Asks the browser for a passkey, or to make one, and sends the answer along
// with the form it belongs to. Everything else on these pages works without it.
(() => {
  const bytes = (s) => Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
  const text = (b) => btoa(String.fromCharCode(...new Uint8Array(b))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  const form = document.querySelector("form[data-passkey]");
  if (!form) return;
  const say = document.getElementById("wrong");
  const wrong = (why) => { say.textContent = why; say.hidden = false; };
  if (!window.PublicKeyCredential) {
    wrong("This browser can't use passkeys. Open this page in another one.");
    return;
  }
  const ask = JSON.parse(form.dataset.ask);
  ask.challenge = bytes(ask.challenge);
  if (ask.user) ask.user.id = bytes(ask.user.id);
  for (const c of ask.excludeCredentials || []) c.id = bytes(c.id);
  let busy = false;
  form.addEventListener("submit", async (e) => {
    if (e.submitter && e.submitter.value === "deny") return;
    e.preventDefault();
    if (busy) return;
    busy = true;
    say.hidden = true;
    try {
      const c = await navigator.credentials[form.dataset.passkey]({ publicKey: ask });
      const r = c.response;
      const answer = { id: c.id, rawId: text(c.rawId), type: c.type, clientExtensionResults: {}, response: { clientDataJSON: text(r.clientDataJSON) } };
      if (r.attestationObject) {
        answer.response.attestationObject = text(r.attestationObject);
        if (r.getTransports) answer.response.transports = r.getTransports();
      } else {
        answer.response.authenticatorData = text(r.authenticatorData);
        answer.response.signature = text(r.signature);
        if (r.userHandle) answer.response.userHandle = text(r.userHandle);
      }
      form.elements.credential.value = JSON.stringify(answer);
      form.submit();
    } catch (err) {
      busy = false;
      if (err.name === "InvalidStateError") wrong("This device already has a passkey for opsie.");
      else if (err.name === "SecurityError") wrong("The passkey is for another address than this page's.");
      else wrong("The passkey wasn't used. Try again.");
    }
  });
})();
