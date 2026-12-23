package server

const adminHTML = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Meshlink 管理面板</title>
<style>
*{box-sizing:border-box}body{margin:0;font-family:system-ui,-apple-system,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;background:#0f172a;color:#e2e8f0}
.wrap{max-width:1100px;margin:0 auto;padding:20px}
header{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:16px}
h1{font-size:20px;margin:0}.muted{color:#94a3b8;font-size:13px}
.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:10px;margin-bottom:16px}
.card{background:#1e293b;border:1px solid #334155;border-radius:12px;padding:14px}
.card .v{font-size:24px;font-weight:700;margin-top:4px}
.tabs{display:flex;gap:8px;margin-bottom:12px}
.tabs button{padding:7px 16px;border-radius:999px;border:1px solid #334155;background:transparent;color:#cbd5e1;cursor:pointer}
.tabs button.on{background:#2f6fed;color:#fff;border-color:#2f6fed}
table{width:100%;border-collapse:collapse;background:#1e293b;border-radius:12px;overflow:hidden}
th,td{padding:10px 12px;text-align:left;font-size:13px;border-bottom:1px solid #334155}
th{color:#94a3b8;font-weight:600}tr:last-child td{border-bottom:none}
.badge{display:inline-block;padding:1px 8px;border-radius:999px;font-size:12px}
.on{background:#14532d;color:#86efac}.off{background:#3f3f46;color:#a1a1aa}
button.danger{background:#b91c1c;color:#fff;border:none;padding:5px 10px;border-radius:6px;cursor:pointer}
button.sec{background:#334155;color:#e2e8f0;border:none;padding:6px 12px;border-radius:8px;cursor:pointer}
input{padding:9px 12px;border-radius:8px;border:1px solid #334155;background:#0f172a;color:#e2e8f0}
#login{padding:40px 20px;text-align:center}.hidden{display:none}
</style></head><body><div class="wrap">
<header><div><h1>Meshlink 管理面板</h1><div class="muted" id="sub">异地组网 · 设备与网络管理</div></div><button class="sec" onclick="loadAll()">刷新</button></header>
<div id="login"><div class="card" style="max-width:360px;margin:0 auto"><h3>管理员登录</h3><input id="username" type="text" placeholder="用户名" style="width:100%;margin:10px 0" value="admin"><input id="password" type="password" placeholder="密码" style="width:100%;margin:0 0 10px"><button class="sec" onclick="login()">登录</button><div class="muted" id="loginMsg" style="margin-top:8px"></div></div></div>
<div id="app" class="hidden">
<div class="cards" id="stats"></div>
<div class="tabs"><button id="tab-nodes" class="on" onclick="showTab('nodes')">设备</button><button id="tab-nets" onclick="showTab('nets')">网络</button></div>
<div id="panel-nodes"><table><thead><tr><th>节点名称</th><th>虚拟 IP</th><th>状态</th><th>中继</th><th>子网路由</th><th>公网地址</th><th>最近活跃</th><th></th></tr></thead><tbody id="nodes"></tbody></table></div>
<div id="panel-nets" class="hidden"><table><thead><tr><th>网络名</th><th>设备数</th><th>在线</th></tr></thead><tbody id="nets"></tbody></table></div>
</div></div>
<script>
let tab='nodes';
function showTab(t){tab=t;document.getElementById('tab-nodes').className=t==='nodes'?'on':'';document.getElementById('tab-nets').className=t==='nets'?'on':'';document.getElementById('panel-nodes').classList.toggle('hidden',t!=='nodes');document.getElementById('panel-nets').classList.toggle('hidden',t!=='nets');}
async function api(u,o){const r=await fetch(u,o||{});if(r.status===401){document.getElementById('login').classList.remove('hidden');document.getElementById('app').classList.add('hidden');throw new Error('未授权');}const d=await r.json();if(!r.ok)throw new Error(d.error||'请求失败');return d;}
async function login(){const username=document.getElementById('username').value.trim();const password=document.getElementById('password').value;const r=await fetch('/api/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username,password})});if(!r.ok){document.getElementById('loginMsg').textContent='用户名或密码错误';return;}document.getElementById('login').classList.add('hidden');document.getElementById('app').classList.remove('hidden');loadAll();}
async function loadAll(){try{const s=await api('/api/status');document.getElementById('sub').textContent='节点 '+s.name+' · 网络 '+(s.network||'开放网络');document.getElementById('stats').innerHTML=[['设备总数',s.nodes],['在线设备',s.online],['当前网络',s.network||'开放网络'],['运行时长',Math.floor(s.uptimeSec/3600)+'h '+Math.floor(s.uptimeSec%3600/60)+'m']].map(x=>'<div class="card"><div class="muted">'+x[0]+'</div><div class="v">'+x[1]+'</div></div>').join('');const n=await api('/api/nodes');document.getElementById('nodes').innerHTML=(n.items||[]).map(x=>'<tr><td>'+x.name+'</td><td>'+x.vip+(x.vip6?' <span class="muted">'+x.vip6+'</span>':'')+'</td><td><span class="badge '+(x.online?'on':'off')+'">'+(x.online?'在线':'离线')+'</span></td><td>'+(x.relay?'是':'否')+'</td><td>'+((x.routes||[]).join(', ')||'-')+'</td><td>'+(x.endpoint||'-')+'</td><td>'+(x.lastSeen||'-')+'</td><td><button class="danger" onclick="kick('+x.fnvId+',\''+x.name+'\')">踢下线</button></td></tr>').join('')||'<tr><td colspan="8" class="muted">暂无设备</td></tr>';const w=await api('/api/networks');document.getElementById('nets').innerHTML=(w.items||[]).map(x=>'<tr><td>'+x.name+'</td><td>'+x.nodes+'</td><td>'+x.online+'</td></tr>').join('')||'<tr><td colspan="3" class="muted">暂无网络</td></tr>';}catch(e){console.log(e)}}
async function kick(id,name){if(!confirm('确定将设备 '+name+' 踢下线吗？'))return;await api('/api/nodes/kick',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:id})});loadAll();}
loadAll();
</script></body></html>`
