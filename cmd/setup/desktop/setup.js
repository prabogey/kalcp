"use strict";

const byId = id => document.getElementById(id);
const field = byId("keyID");
const copy = byId("copy");
const socket = new WebSocket("ws://" + location.host + "/connect", document.currentScript.dataset.session);
document.currentScript.removeAttribute("data-session");
let token;
let finished = false;

function setBusy(busy, message = "") {
  for (const item of [field, byId("verify"), byId("cancel")]) item.disabled = busy;
  byId("progress").textContent = message;
}

function outcome(title, detail, next = "", verified = false) {
  finished = true;
  field.value = "";
  byId("setup").remove();
  byId("title").textContent = title;
  byId("detail").textContent = detail;
  byId("next").textContent = next;
  byId("check").toggleAttribute("hidden", !verified);
  byId("outcome").hidden = false;
  byId("title").focus();
}

socket.onmessage = ({data}) => {
  const reply = JSON.parse(data);
  switch (reply.state) {
    case "connected":
      return outcome("Kalshi connected successfully",
        "Signed mode is ready. Kalcp verified read-only access, your account’s read allowance and the drafting tool.",
        "Return to chat. If it still shows public mode, restart your client and start a new chat.", true);
    case "pending":
      return outcome("Read-only access verified",
        "Your assistant still needs to finish client registration. Return to chat to continue.");
    case "cancelled":
      return outcome("Connection cancelled",
        "Your previous access is unchanged. If you registered this key, revoke it under API Keys on Kalshi.");
    case "stopped":
      return outcome("Setup stopped", reply.error);
  }
  token = reply.token;
  if (reply.public) {
    byId("pem").textContent = reply.public;
    copy.disabled = false;
  }
  setBusy(false);
  if (reply.error) showError(reply.error);
};

socket.onclose = () => {
  if (!finished) outcome("Setup session ended",
    "Ask your assistant to check the connection on this computer. If verification didn’t finish, you can resume with the same public key.");
};
window.addEventListener("pagehide", () => {
  field.value = "";
  socket.close();
});

copy.onclick = async () => {
  const pem = byId("pem");
  try {
    await navigator.clipboard.writeText(pem.textContent);
    byId("copyStatus").textContent = "Copied";
  } catch {
    const range = document.createRange();
    range.selectNodeContents(pem);
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    byId("copyStatus").textContent = "Key selected. Use Copy on your device.";
  }
};

function showError(message) {
  byId("error").textContent = message;
  field.setAttribute("aria-invalid", "true");
  field.focus();
}

function submit(action) {
  if (!token || socket.readyState !== WebSocket.OPEN) return;
  const id = action === "verify" ? field.value.trim() : "";
  field.value = "";
  if (action === "verify" && !id) return showError("Paste the API Key ID from Kalshi first.");
  if (id.length > 128) return showError("This is too long for an API Key ID. Copy just the ID from Kalshi.");
  field.removeAttribute("aria-invalid");
  byId("error").textContent = "";
  setBusy(true, action === "verify" ? "Checking permissions, read allowance and client registration…" : "Cancelling…");
  socket.send(JSON.stringify({action, id, token}));
  token = null;
}

field.onkeydown = event => {
  if (event.key === "Enter" && !event.isComposing) submit("verify");
};
byId("verify").onclick = () => submit("verify");
byId("cancel").onclick = () => submit("cancel");
byId("done").onclick = () => {
  byId("done").hidden = true;
  byId("next").textContent = "Setup has ended. You can close this tab.";
  window.close();
};
