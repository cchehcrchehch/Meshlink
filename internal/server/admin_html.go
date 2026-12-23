package server

const adminHTML = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Meshlink Admin</title>
<style>
*{box-sizing:border-box}body{margin:0;font-family:system-ui,-apple-system,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;background:#0f172a;color:#e2e8f0}
.wrap{max-width:1100px;margin:0 auto;padding:20px}
header{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:16px}
h1{font-size:20px;margin:0}.muted{color:#94a3b8;font-size:13px}
.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:10px;margin-bottom:16px}
.card{background:#1e293b;border:1px solid #334155;border-radius:12px;padding:14px}
.card .v{font-size:24px;font-weight:700;margin-top:4px}
.tabs{display:flex;gap:8px;margin-bottom:12px;flex-wrap:wrap}
.tabs button{padding:7px 16px;border-radius:999px;border:1px solid #334155;background:transparent;color:#cbd5e1;cursor:pointer}
.tabs button.on{background:#2f6fed;color:#fff;border-color:#2f6fed}
table{width:100%;border-collapse:collapse;background:#1e293b;border-radius:12px;overflow:hidden}
th,td{padding:10px 12px;text-align:left;font-size:13px;border-bottom:1px solid #334155}
th{color:#94a3b8;font-weight:600}tr:last-child td{border-bottom:none}
.badge{display:inline-block;padding:1px 8px;border-radius:999px;font-size:12px}
.on{background:#14532d;color:#86efac}.off{background:#3f3f46;color:#a1a1aa}
button.danger{background:#b91c1c;color:#fff;border:none;padding:5px 10px;border-radius:6px;cursor:pointer}
button.sec{background:#334155;color:#e2e8f0;border:none;padding:6px 12px;border-radius:8px;cursor:pointer}
input{padding:9px 12px;border-radius:8px;border:1px solid #334155;background:#0f172a;color:#e2e8f0;width:100%;margin:6px 0}
#login{padding:40px 20px;text-align:center}.hidden{display:none}.pwd-wrap{position:relative}.pwd-wrap input{padding-right:38px}.pwd-eye{position:absolute;right:6px;top:50%;transform:translateY(-50%);background:rgba(148,163,184,.15);border:none;color:#cbd5e1;cursor:pointer;font-size:12px;padding:4px 8px;border-radius:6px;min-width:38px}.pwd-eye:hover{color:#e2e8f0;background:rgba(255,255,255,.08)}
.head-actions{display:flex;gap:6px;flex-wrap:wrap}
</style></head><body><div class="wrap">
<header><div><h1 data-i18n="title">Meshlink 管理面板</h1><div class="muted" id="sub">-</div></div>
<div class="head-actions"><button class="sec" id="lang-btn" onclick="toggleLang()">EN</button><button class="sec" id="acct-btn" onclick="showPanel('account')" data-i18n="account">账号设置</button><button class="sec" id="refresh-btn" onclick="loadAll()" data-i18n="refresh">刷新</button></div></header>
<div id="setup" class="hidden"><div class="card" style="max-width:400px;margin:0 auto"><h3 data-i18n="setupTitle">注册管理员账号 · 输入一次性登录密钥</h3>
<input id="setupKey" type="text" data-i18n-ph="phKey" placeholder="一次性登录密钥">
<input id="setupUser" type="text" data-i18n-ph="phUser" placeholder="管理员用户名" value="admin">
<div class="pwd-wrap"><input id="setupPass" type="password" data-i18n-ph="phPass" placeholder="管理员密码（至少 6 位）"><button type="button" class="pwd-eye" data-pwd-toggle="setupPass">显示</button></div>
<div class="pwd-wrap"><input id="setupPass2" type="password" data-i18n-ph="phPass2" placeholder="确认密码"><button type="button" class="pwd-eye" data-pwd-toggle="setupPass2">显示</button></div>
<button class="sec" onclick="doSetup()" data-i18n="setupBtn">完成注册</button><div class="muted" id="setupMsg" style="margin-top:8px"></div></div></div>
<div id="login" class="hidden"><div class="card" style="max-width:360px;margin:0 auto"><h3 data-i18n="loginTitle">管理员登录</h3><input id="username" type="text" data-i18n-ph="phUserLogin" placeholder="用户名" value="admin"><div class="pwd-wrap"><input id="password" type="password" data-i18n-ph="phPassLogin" placeholder="密码"><button type="button" class="pwd-eye" data-pwd-toggle="password">显示</button></div><button class="sec" onclick="login()" data-i18n="loginBtn">登录</button><div class="muted" id="loginMsg" style="margin-top:8px"></div></div></div>
<div id="app" class="hidden">
<div class="cards" id="stats"></div>
<div class="tabs"><button id="tab-nodes" class="on" onclick="showTab('nodes')" data-i18n="devices">设备</button><button id="tab-nets" onclick="showTab('nets')" data-i18n="networks">网络</button><button id="tab-account" onclick="showPanel('account')" data-i18n="account">账号设置</button></div>
<div id="panel-nodes"><table><thead><tr><th data-i18n="cName">节点名称</th><th data-i18n="cVip">虚拟 IP</th><th data-i18n="cStatus">状态</th><th data-i18n="cRelay">中继</th><th data-i18n="cRoutes">子网路由</th><th data-i18n="cEndpoint">公网地址</th><th data-i18n="cSeen">最近活跃</th><th></th></tr></thead><tbody id="nodes"></tbody></table></div>
<div id="panel-nets" class="hidden"><table><thead><tr><th data-i18n="nName">网络名</th><th data-i18n="nNodes">设备数</th><th data-i18n="nOnline">在线</th></tr></thead><tbody id="nets"></tbody></table></div>
<div id="panel-account" class="hidden"><div class="card" style="max-width:460px">
<h3 data-i18n="account">账号设置</h3>
<label class="muted" data-i18n="oldPwd">当前密码</label><div class="pwd-wrap"><input id="oldPass" type="password" autocomplete="current-password"><button type="button" class="pwd-eye" data-pwd-toggle="oldPass">显示</button></div>
<label class="muted" data-i18n="newUser">新用户名（留空则不修改）</label><input id="newUser" type="text" autocomplete="username">
<label class="muted" data-i18n="newPwd">新密码（留空则不修改）</label><div class="pwd-wrap"><input id="newPass" type="password" autocomplete="new-password"><button type="button" class="pwd-eye" data-pwd-toggle="newPass">显示</button></div>
<label class="muted" data-i18n="newPwd2">确认新密码</label><div class="pwd-wrap"><input id="newPass2" type="password" autocomplete="new-password"><button type="button" class="pwd-eye" data-pwd-toggle="newPass2">显示</button></div>
<button class="sec" onclick="saveAccount()" data-i18n="save">保存</button>
<div class="muted" id="acctMsg" style="margin-top:8px"></div>
</div></div>
</div></div>
<script>
let lang=localStorage.getItem('ml_admin_lang')||'zh'; let tab='nodes';
const I18N={
zh:{title:'Meshlink 管理面板',account:'账号设置',refresh:'刷新',loginTitle:'管理员登录',loginBtn:'登录',devices:'设备',networks:'网络',cName:'节点名称',cVip:'虚拟 IP',cStatus:'状态',cRelay:'中继',cRoutes:'子网路由',cEndpoint:'公网地址',cSeen:'最近活跃',nName:'网络名',nNodes:'设备数',nOnline:'在线',oldPwd:'当前密码',newUser:'新用户名（留空则不修改）',newPwd:'新密码（留空则不修改）',newPwd2:'确认新密码',save:'保存',setupTitle:'注册管理员账号 · 输入一次性登录密钥',setupBtn:'完成注册',phKey:'一次性登录密钥',phUser:'管理员用户名',phPass:'管理员密码（至少 6 位）',phPass2:'确认密码',phUserLogin:'用户名',phPassLogin:'密码',pwdMismatch:'两次密码不一致',setupFail:'注册失败',total:'设备总数',online:'在线设备',net:'当前网络',up:'运行时长',yes:'是',no:'否',on:'在线',off:'离线',none:'暂无设备',noneNet:'暂无网络',kick:'踢下线',ok:'保存成功',errPwd:'两次新密码不一致',bad:'用户名或密码错误'},
en:{title:'Meshlink Admin',account:'Account',refresh:'Refresh',loginTitle:'Admin Login',loginBtn:'Login',devices:'Devices',networks:'Networks',cName:'Node Name',cVip:'Virtual IP',cStatus:'Status',cRelay:'Relay',cRoutes:'Routes',cEndpoint:'Endpoint',cSeen:'Last Seen',nName:'Network',nNodes:'Devices',nOnline:'Online',oldPwd:'Current Password',newUser:'New Username (blank = keep)',newPwd:'New Password (blank = keep)',newPwd2:'Confirm New Password',save:'Save',setupTitle:'Register Admin · Enter one-time setup key',setupBtn:'Complete Registration',phKey:'One-time setup key',phUser:'Admin username',phPass:'Admin password (min 6 chars)',phPass2:'Confirm password',phUserLogin:'Username',phPassLogin:'Password',pwdMismatch:'Passwords do not match',setupFail:'Registration failed',total:'Total Devices',online:'Online Devices',net:'Network',up:'Uptime',yes:'Yes',no:'No',on:'Online',off:'Offline',none:'No devices',noneNet:'No networks',kick:'Kick',ok:'Saved',errPwd:'Passwords do not match',bad:'Invalid username or password'}};
function togglePwd(id,btn){const el=document.getElementById(id);if(!el)return;const show=el.type==='password';el.type=show?'text':'password';if(btn)btn.textContent=show?'隐藏':'显示';}
function attachPwdToggles(){document.querySelectorAll('[data-pwd-toggle]').forEach(function(b){b.onclick=function(){togglePwd(b.dataset.pwdToggle,b);};});}
function t(k){return (I18N[lang]&&I18N[lang][k])||k;}
function applyLang(){document.documentElement.lang=lang==='zh'?'zh-CN':'en';document.getElementById('lang-btn').textContent=lang==='zh'?'EN':'中文';document.querySelectorAll('[data-i18n]').forEach(e=>e.textContent=t(e.dataset.i18n));document.querySelectorAll('[data-i18n-ph]').forEach(e=>e.placeholder=t(e.dataset.i18nPh));}
function toggleLang(){lang=lang==='zh'?'en':'zh';localStorage.setItem('ml_admin_lang',lang);applyLang();if(!document.getElementById('app').classList.contains('hidden'))loadAll();}
function showTab(x){tab=x;['nodes','nets'].forEach(k=>{document.getElementById('tab-'+k).className=(x===k||x==='account'&&k==='nodes')&&x===k?'on':'';document.getElementById('panel-'+k).classList.toggle('hidden',x!==k);});document.getElementById('panel-account').classList.toggle('hidden',x!=='account');['nodes','nets','account'].forEach(k=>document.getElementById('tab-'+k).classList.toggle('on',x===k));}
function showPanel(x){showTab(x);}
async function api(u,o){const r=await fetch(u,o||{});if(r.status===401){document.getElementById('login').classList.remove('hidden');document.getElementById('app').classList.add('hidden');throw new Error(t('bad'));}const d=await r.json();if(!r.ok)throw new Error(d.error||'error');return d;}
async function checkSetup(){try{const r=await fetch('/api/setup-status');const d=await r.json();if(d.needSetup){document.getElementById('setup').classList.remove('hidden');document.getElementById('login').classList.add('hidden');return true;}}catch(e){}document.getElementById('setup').classList.add('hidden');if(!document.getElementById('app').classList.contains('hidden'))return false;document.getElementById('login').classList.remove('hidden');return false;}
async function doSetup(){const key=document.getElementById('setupKey').value.trim();const username=document.getElementById('setupUser').value.trim();const password=document.getElementById('setupPass').value;const p2=document.getElementById('setupPass2').value;const msg=document.getElementById('setupMsg');if(password!==p2){msg.textContent=t('pwdMismatch');return;}const r=await fetch('/api/setup',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({key,username,password})});const d=await r.json().catch(()=>({}));if(!r.ok){msg.textContent=d.error||t('setupFail');return;}document.getElementById('setup').classList.add('hidden');document.getElementById('app').classList.remove('hidden');loadAll();}
async function login(){const username=document.getElementById('username').value.trim();const password=document.getElementById('password').value;const r=await fetch('/api/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username,password})});if(!r.ok){document.getElementById('loginMsg').textContent=t('bad');return;}document.getElementById('login').classList.add('hidden');document.getElementById('app').classList.remove('hidden');document.getElementById('loginMsg').textContent='';loadAll();}
async function loadAll(){try{const s=await api('/api/status');document.getElementById('sub').textContent=s.name+' · '+(s.network||'open');document.getElementById('stats').innerHTML=[[t('total'),s.nodes],[t('online'),s.online],[t('net'),s.network||'-'],[t('up'),Math.floor(s.uptimeSec/3600)+'h '+Math.floor(s.uptimeSec%3600/60)+'m']].map(x=>'<div class="card"><div class="muted">'+x[0]+'</div><div class="v">'+x[1]+'</div></div>').join('');const n=await api('/api/nodes');document.getElementById('nodes').innerHTML=(n.items||[]).map(x=>'<tr><td>'+x.name+'</td><td>'+x.vip+(x.vip6?' <span class="muted">'+x.vip6+'</span>':'')+'</td><td><span class="badge '+(x.online?'on':'off')+'">'+(x.online?t('on'):t('off'))+'</span></td><td>'+(x.relay?t('yes'):t('no'))+'</td><td>'+((x.routes||[]).join(', ')||'-')+'</td><td>'+(x.endpoint||'-')+'</td><td>'+(x.lastSeen||'-')+'</td><td><button class="danger" onclick="kick('+x.fnvId+',\''+x.name+'\')">'+t('kick')+'</button></td></tr>').join('')||'<tr><td colspan="8" class="muted">'+t('none')+'</td></tr>';const w=await api('/api/networks');document.getElementById('nets').innerHTML=(w.items||[]).map(x=>'<tr><td>'+x.name+'</td><td>'+x.nodes+'</td><td>'+x.online+'</td></tr>').join('')||'<tr><td colspan="3" class="muted">'+t('noneNet')+'</td></tr>';}catch(e){}}
async function kick(id,name){if(!confirm(name+' ?'))return;await api('/api/nodes/kick',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:id})});loadAll();}
async function saveAccount(){const msg=document.getElementById('acctMsg');msg.textContent='';const oldPass=document.getElementById('oldPass').value;const newUser=document.getElementById('newUser').value.trim();const newPass=document.getElementById('newPass').value;const newPass2=document.getElementById('newPass2').value;if(newPass!==newPass2){msg.textContent=t('errPwd');return;}try{await api('/api/account/update',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({old_password:oldPass,new_username:newUser,new_password:newPass})});msg.textContent=t('ok');document.getElementById('oldPass').value='';document.getElementById('newUser').value='';document.getElementById('newPass').value='';document.getElementById('newPass2').value='';}catch(e){msg.textContent=e.message;}}
attachPwdToggles();applyLang();checkSetup().then(need=>{if(!need)loadAll();});
</script></body></html>`
