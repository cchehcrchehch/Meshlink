const STORAGE = "meshlink.profile";
const DEFAULT_PROFILE = {
  version: 1,
  name: "",
  servers: "",
  relay: false,
  network_name: "",
  network_secret: "",
  advertise: []
};

const $ = (s) => document.querySelector(s);
let profile = load();
let pendingPermission = null;

function load() {
  try {
    const raw = localStorage.getItem(STORAGE);
    if (!raw) return { ...DEFAULT_PROFILE };
    return { ...DEFAULT_PROFILE, ...JSON.parse(raw) };
  } catch (e) {
    return { ...DEFAULT_PROFILE };
  }
}

function save() {
  localStorage.setItem(STORAGE, JSON.stringify(profile));
}

function setup() {
  $("#name").value = profile.name || "";
  $("#servers").value = profile.servers || "";
  $("#name").addEventListener("input", () => {
    profile.name = $("#name").value.trim();
    save();
    syncProfileText();
  });
  $("#servers").addEventListener("input", () => {
    profile.servers = $("#servers").value.trim();
    save();
    syncProfileText();
  });

  document.querySelectorAll(".bottom button").forEach((btn) => {
    btn.addEventListener("click", () => switchTab(btn.dataset.tab));
  });

  $("#connect").addEventListener("click", connect);
  $("#permRow").addEventListener("click", togglePerms);
  $("#copy").addEventListener("click", copyProfile);
  $("#apply").addEventListener("click", applyProfile);
  $("#reset").addEventListener("click", () => {
    profile = { ...DEFAULT_PROFILE };
    save();
    $("#name").value = "";
    $("#servers").value = "";
    syncProfileText();
    $("#profileMsg").textContent = "已重置";
  });

  syncProfileText();
  refreshPermissions();
  updateStats();
}

function updateStats() {
  if (!$("#vip")) return;
  $("#vip").textContent = "—";
  $("#traffic").textContent = "—";
  $("#peers").textContent = "0";
}

function switchTab(tab) {
  document.querySelectorAll(".bottom button").forEach((b) => {
    b.classList.toggle("active", b.dataset.tab === tab);
  });
  document.querySelectorAll(".tab").forEach((s) => {
    s.classList.toggle("active", s.id === "tab-" + tab);
  });
  const titles = { connect: "连接", nodes: "节点", settings: "设置" };
  $("#pageTitle").textContent = titles[tab] || "Meshlink";
  if (tab === "settings") refreshPermissions();
}

function syncProfileText() {
  const p = { ...profile, version: 1 };
  $("#profile").value = JSON.stringify(p, null, 2);
}

function connect() {
  if (connected) {
    stopNetwork();
    return;
  }
  const name = $("#name").value.trim();
  if (!name) {
    setStatus("请填写节点名称");
    return;
  }
  if (!window.KYC || !KYC.requestPermission) {
    setStatus("当前环境不支持权限接口，请通过科元创打开");
    return;
  }
  setStatus("正在申请 VPN 权限…");
  KYC.requestPermission("vpn", "meshlink-vpn");
}

let pollTimer = null;
let connected = false;

window.__kycCallback = function (id, granted) {
  if (id !== "meshlink-vpn") return;
  if (!granted) {
    setStatus("未获得 VPN 授权，无法建立隧道");
    return;
  }
  startNetwork();
};

function startNetwork() {
  try {
    profile.name = $("#name").value.trim();
    profile.servers = $("#servers").value.trim();
    save();
    const res = JSON.parse(KYC.networkStart(JSON.stringify({ ...profile, version: 1 })));
    if (!res.ok) {
      setStatus("启动失败：" + (res.error === "permission_required" ? "需要 VPN 授权" : res.error));
      return;
    }
    connected = true;
    $("#connect").textContent = "断开";
    $("#name").disabled = true;
    $("#servers").disabled = true;
    setStatus("正在连接…");
    startPolling();
  } catch (e) {
    setStatus("启动失败：" + e.message);
  }
}

function stopNetwork() {
  try {
    if (window.KYC && KYC.networkStop) KYC.networkStop();
  } catch (e) {}
  connected = false;
  stopPolling();
  $("#connect").textContent = "连接";
  $("#name").disabled = false;
  $("#servers").disabled = false;
  setStatus("未连接");
  updateStats();
  renderPeers([]);
}

function startPolling() {
  stopPolling();
  pollTimer = setInterval(refreshNetwork, 1500);
  refreshNetwork();
}

function stopPolling() {
  if (pollTimer) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
}

function refreshNetwork() {
  if (!connected || !window.KYC || !KYC.networkStatus) return;
  let s = {};
  try {
    s = JSON.parse(KYC.networkStatus());
  } catch (e) {
    return;
  }
  if (s.error) {
    setStatus("已停止：" + s.error);
    return;
  }
  const self = s.self;
  if (!self || !self.vip) {
    if (s.connecting) setStatus("正在连接…");
    return;
  }
  setStatus("已连接");
  $("#vip").textContent = self.vip || "—";
  $("#traffic").textContent = "↑" + human(self.bytes_up) + "  ↓" + human(self.bytes_down) +
    " · " + (self.uptime_seconds || 0) + "s";
  const peers = s.peers || [];
  $("#peers").textContent = peers.length;
  renderPeers(peers);
}

function renderPeers(peers) {
  const box = $("#nodeList");
  if (!box) return;
  if (!peers || !peers.length) {
    box.innerHTML = '<p class="muted">暂无在线节点</p>';
    return;
  }
  box.innerHTML = peers.map(function (p) {
    return '<div class="perm"><span>' + esc(p.name || "未命名") + " · " + esc(p.vip || "") +
      '</span><span class="ok">' + esc(pathLabel(p.path)) + "</span></div>";
  }).join("");
}

function pathLabel(path) {
  if (!path || path.startsWith("server")) return "服务器";
  if (path.startsWith("direct")) return "直连";
  if (path.startsWith("relay:")) return "中继";
  return "服务器";
}

function human(n) {
  n = Number(n) || 0;
  if (n < 1024) return n + " B";
  const units = ["KB", "MB", "GB", "TB"];
  let i = -1;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return n.toFixed(1) + " " + units[i];
}

function esc(s) {
  return String(s).replace(/[&<>"]/g, function (c) {
    return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c];
  });
}

function setStatus(text) {
  $("#status").textContent = text;
}

function refreshPermissions() {
  const list = $("#permList");
  const summary = $("#permSummary");
  if (!window.KYC || !KYC.listPermissions) {
    list.innerHTML = '<div class="perm"><span>当前环境不支持 KYC 接口</span></div>';
    summary.textContent = "不可用";
    return;
  }
  let perms = {};
  try {
    perms = JSON.parse(KYC.listPermissions());
  } catch (e) {
    perms = {};
  }
  const labels = {
    vpn: "VPN", notifications: "通知", network_state: "网络状态", internet: "网络"
  };
  const rows = Object.keys(labels).map((key) => {
    const ok = !!perms[key];
    return '<div class="perm"><span>' + labels[key] + '</span><span class="' +
      (ok ? "ok" : "no") + '">' + (ok ? "已授权" : "未授权") + "</span></div>";
  });
  list.innerHTML = rows.join("");
  summary.textContent = perms.vpn ? "VPN 已授权" : "查看 ›";
}

function togglePerms() {
  const list = $("#permList");
  list.hidden = !list.hidden;
  if (!list.hidden) refreshPermissions();
}

function copyProfile() {
  const ta = $("#profile");
  ta.focus();
  ta.select();
  try {
    document.execCommand("copy");
    $("#profileMsg").textContent = "已复制到剪贴板";
  } catch (e) {
    $("#profileMsg").textContent = "复制失败，请手动选择复制";
  }
}

function applyProfile() {
  try {
    const p = JSON.parse($("#profile").value);
    if (!p.name || !String(p.name).trim()) {
      throw new Error("缺少节点名称");
    }
    profile = {
      ...DEFAULT_PROFILE,
      ...p,
      name: String(p.name).trim(),
      version: 1
    };
    save();
    $("#name").value = profile.name;
    $("#servers").value = profile.servers || "";
    syncProfileText();
    $("#profileMsg").textContent = "配置已导入";
  } catch (e) {
    $("#profileMsg").textContent = "导入失败：" + e.message;
  }
}

setup();
