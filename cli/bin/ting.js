#!/usr/bin/env node
import { execFile } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import http from 'node:http';
import { URL } from 'node:url';
import { chmodSync, existsSync, mkdirSync, readFileSync, unlinkSync, writeFileSync } from 'node:fs';
import { homedir, platform } from 'node:os';
import { join } from 'node:path';

const DEFAULT_BASE = process.env.TING_API_BASE || 'http://127.0.0.1:8080/api/system';
const CRED_DIR = join(homedir(), '.ting');
const CRED_FILE = join(CRED_DIR, 'credentials');
const ALLOWED_AGENT_TOOLS = new Set(['docs.list', 'docs.get']);
const MAX_AGENT_STEPS = 2;

function usage(code = 0) {
  console.log(`用法:
  ting login [--api <baseUrl>] [--device]
  ting whoami [--api <baseUrl>]
  ting logout [--api <baseUrl>]
  ting docs list [--api <baseUrl>] [--page <n>] [--size <n>]
  ting docs get <id> [--api <baseUrl>]
  ting docs create --title <标题> [--api <baseUrl>]
  ting docs save <id> --title <标题> --body <正文> --version <n> [--api <baseUrl>]
  ting docs propose <id> --body <正文> --version <n> [--api <baseUrl>]
  ting docs accept <proposalId> [--api <baseUrl>]
  ting docs delete <id> [--api <baseUrl>]
  ting publish <file.html> [--title <标题>] [--slug <短码>] [--api <baseUrl>]
  ting agent "<问题>" [--id <docId>] [--api <baseUrl>]
  ting agent --plan '{"tool":"docs.get","args":{"id":"1"}}' [--api <baseUrl>]

环境变量 TING_API_BASE 默认 ${DEFAULT_BASE}
文档接口默认把 /api/system 换成 /api/doc（可用 TING_DOC_API_BASE 覆盖）
Agent 只执行 docs.list / docs.get，最多 ${MAX_AGENT_STEPS} 步；改文档请用 docs propose。`);
  process.exit(code);
}

function parseArgs(argv) {
  const args = { _: [] };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--api') args.api = argv[++i];
    else if (a === '--title') args.title = argv[++i];
    else if (a === '--body') args.body = argv[++i];
    else if (a === '--version') args.version = argv[++i];
    else if (a === '--page') args.page = argv[++i];
    else if (a === '--size') args.size = argv[++i];
    else if (a === '--id') args.id = argv[++i];
    else if (a === '--slug') args.slug = argv[++i];
    else if (a === '--file') args.file = argv[++i];
    else if (a === '--plan') args.plan = argv[++i];
    else if (a === '--device') args.device = true;
    else if (a === '-h' || a === '--help') args.help = true;
    else args._.push(a);
  }
  return args;
}

function docBase(systemBase) {
  if (process.env.TING_DOC_API_BASE) {
    return process.env.TING_DOC_API_BASE.replace(/\/$/, '');
  }
  return systemBase.replace(/\/$/, '').replace(/\/api\/system$/, '/api/doc');
}

async function api(base, path, { method = 'GET', body, token } = {}) {
  const headers = { Accept: 'application/json' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (token) headers.Authorization = `Bearer ${token}`;
  let res;
  try {
    res = await fetch(`${base.replace(/\/$/, '')}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (e) {
    const err = new Error(e.cause?.code === 'UND_ERR_CONNECT_TIMEOUT' || /timeout/i.test(String(e))
      ? '请求超时，当作失败，不编内容。'
      : e.message || String(e));
    err.timeout = /timeout/i.test(String(e.message || e));
    throw err;
  }
  let json;
  try {
    json = await res.json();
  } catch {
    throw new Error(`请求失败 HTTP ${res.status}`);
  }
  if (json.code !== 0) {
    const err = new Error(json.msg || `请求失败（${json.code}）`);
    err.code = json.code;
    err.msg = json.msg;
    throw err;
  }
  return json.data;
}

function saveToken(token, base) {
  mkdirSync(CRED_DIR, { recursive: true });
  writeFileSync(CRED_FILE, JSON.stringify({ token, apiBase: base }, null, 2), { mode: 0o600 });
  try { chmodSync(CRED_FILE, 0o600); } catch { /* Windows */ }
}

function loadCred() {
  if (!existsSync(CRED_FILE)) return null;
  return JSON.parse(readFileSync(CRED_FILE, 'utf8'));
}

function clearToken() {
  if (existsSync(CRED_FILE)) unlinkSync(CRED_FILE);
}

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

function openBrowser(url) {
  const p = platform();
  try {
    if (p === 'win32') {
      // start 是 shell 命令；用 cmd /c start 空标题 + URL
      execFile('cmd', ['/c', 'start', '', url], { windowsHide: true });
    } else if (p === 'darwin') {
      execFile('open', [url]);
    } else {
      execFile('xdg-open', [url]);
    }
    return true;
  } catch {
    return false;
  }
}

/** 无 Token 或已失效时，打开浏览器登录（飞书式本机回跳）。 */
async function ensureAuth(base) {
  const cred = loadCred();
  if (cred?.token) {
    try {
      await api(base, '/auth/me', { token: cred.token });
      return cred;
    } catch (e) {
      if (e.code !== 401) throw e;
      console.error('登录已失效，重新打开浏览器登录…');
      clearToken();
    }
  } else {
    console.log('未登录：即将打开浏览器，登录后自动授权 CLI。');
  }
  await cmdLogin(base, false);
  const next = loadCred();
  if (!next?.token) {
    throw new Error('授权未完成');
  }
  return next;
}

/**
 * 飞书式：本机起临时 HTTP 服务收 callback，浏览器登录后跳回拿 code，再换 Token。
 */
async function cmdLoginBrowser(base) {
  const state = randomBytes(16).toString('hex');
  const server = http.createServer();
  await new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(0, '127.0.0.1', resolve);
  });
  const { port } = server.address();
  const redirectUri = `http://127.0.0.1:${port}/callback`;

  const codePromise = new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      try { server.close(); } catch { /* ignore */ }
      reject(new Error('登录超时（5 分钟），请重试 ting login'));
    }, 5 * 60 * 1000);
    server.on('request', (req, res) => {
      try {
        const url = new URL(req.url || '/', redirectUri);
        if (url.pathname !== '/callback') {
          res.writeHead(404, { 'Content-Type': 'text/plain; charset=utf-8' });
          res.end('Not Found');
          return;
        }
        const code = url.searchParams.get('code');
        const returnedState = url.searchParams.get('state');
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
        res.end('<!DOCTYPE html><html><body style="font-family:sans-serif;padding:2rem"><h1>登录成功</h1><p>可以关闭此页，回到终端继续。</p></body></html>');
        clearTimeout(timer);
        resolve({ code, state: returnedState });
        server.close();
      } catch (e) {
        clearTimeout(timer);
        reject(e);
      }
    });
  });

  const authorizeUrl =
    `${base.replace(/\/$/, '')}/auth/cli/authorize` +
    `?redirect_uri=${encodeURIComponent(redirectUri)}&state=${encodeURIComponent(state)}`;
  console.log('授权页:', authorizeUrl);
  if (openBrowser(authorizeUrl)) {
    console.log('已打开浏览器，请登录账号（已登录会自动跳回）…');
  } else {
    console.log('无法自动打开浏览器，请手动打开上面的链接。');
  }

  const { code, state: returnedState } = await codePromise;
  if (returnedState !== state) {
    throw new Error('state 不匹配，请重试 ting login');
  }
  if (!code) {
    throw new Error('未收到授权码，请重试 ting login');
  }
  const tokenRes = await api(base, '/auth/cli/token', {
    method: 'POST',
    body: { code, state, redirectUri },
  });
  saveToken(tokenRes.token, base);
  console.log('\n登录成功，Token 已写入', CRED_FILE);
}

/** 旧版设备码登录（备用）：网页输入码确认。 */
async function cmdLoginDevice(base) {
  const code = await api(base, '/auth/device/code', { method: 'POST', body: {} });
  const sep = code.verificationUri.includes('?') ? '&' : '?';
  const openUrl = `${code.verificationUri}${sep}userCode=${encodeURIComponent(code.userCode)}`;
  console.log(`设备码: ${code.userCode}`);
  console.log(`授权页: ${openUrl}`);
  if (openBrowser(openUrl)) {
    console.log('已尝试打开浏览器。若未弹出，请手动打开上面的链接。');
  } else {
    console.log('无法自动打开浏览器，请手动打开上面的链接。');
  }
  console.log('请先在网页用对应账号登录，再点「确认授权」。');
  console.log(`等待授权中（每 ${code.interval} 秒轮询一次，${code.expiresIn} 秒内有效）...`);
  const deadline = Date.now() + code.expiresIn * 1000;
  const intervalMs = Math.max(1, code.interval) * 1000;
  while (Date.now() < deadline) {
    await sleep(intervalMs);
    try {
      const tokenRes = await api(base, '/auth/device/token', {
        method: 'POST',
        body: { deviceCode: code.deviceCode },
      });
      saveToken(tokenRes.token, base);
      console.log('\n登录成功，Token 已写入', CRED_FILE);
      return;
    } catch (e) {
      if (e.code === 428 || /pending|authorization_pending/i.test(e.message || '')) continue;
      if (e.code === 429) { await sleep(intervalMs); continue; }
      throw e;
    }
  }
  throw new Error('设备码已过期，请重试 ting login --device');
}

async function cmdLogin(base, useDevice = false) {
  if (useDevice) {
    await cmdLoginDevice(base);
  } else {
    await cmdLoginBrowser(base);
  }
}

async function cmdWhoami(base, token) {
  const data = await api(base, '/auth/me', { token });
  console.log(JSON.stringify(data, null, 2));
}

async function cmdLogout(base, token) {
  try {
    await api(base, '/auth/logout', { method: 'POST', token });
  } catch (e) {
    if (e.code !== 401) console.error(e.message || e);
  }
  clearToken();
  console.log('已退出');
}

async function cmdDocsList(base, token, pageNum, pageSize, { quiet = false } = {}) {
  const q = new URLSearchParams({
    pageNum: String(pageNum || 1),
    pageSize: String(pageSize || 10),
  });
  const data = await api(base, `/docs?${q}`, { token });
  if (!quiet) console.log(JSON.stringify(data, null, 2));
  return data;
}

async function cmdDocsGet(base, token, id, { quiet = false } = {}) {
  const data = await api(base, `/docs/${id}`, { token });
  if (!quiet) console.log(JSON.stringify(data, null, 2));
  return data;
}

async function cmdDocsCreate(base, token, title) {
  const data = await api(base, '/docs', { method: 'POST', token, body: { title } });
  console.log(JSON.stringify(data, null, 2));
  return data;
}

async function cmdDocsSave(base, token, id, title, body, version) {
  const data = await api(base, `/docs/${id}`, {
    method: 'PUT',
    token,
    body: { title, body: body ?? '', version: Number(version) },
  });
  console.log(JSON.stringify(data, null, 2));
  return data;
}

async function cmdDocsPropose(base, token, id, body, version) {
  const data = await api(base, `/docs/${id}/proposals`, {
    method: 'POST',
    token,
    body: { newBody: body ?? '', baseVersion: Number(version) },
  });
  console.log(JSON.stringify(data, null, 2));
  return data;
}

async function cmdDocsDelete(base, token, id) {
  await api(base, `/docs/${id}`, { method: 'DELETE', token });
  console.log(JSON.stringify({ id, deleted: true }, null, 2));
}

async function cmdDocsAccept(base, token, proposalId) {
  const data = await api(base, `/proposals/${proposalId}/accept`, { method: 'POST', token, body: {} });
  console.log(JSON.stringify(data, null, 2));
  return data;
}

/** 只允许 list/get；解析失败不猜测。 */
function parsePlan(raw) {
  let obj;
  try {
    obj = typeof raw === 'string' ? JSON.parse(raw) : raw;
  } catch {
    throw new Error('计划不是合法 JSON，拒绝执行');
  }
  if (!obj || typeof obj !== 'object' || typeof obj.tool !== 'string') {
    throw new Error('计划缺少 tool 字段，拒绝执行');
  }
  if (!ALLOWED_AGENT_TOOLS.has(obj.tool)) {
    throw new Error(`不允许的工具：${obj.tool}（仅 docs.list / docs.get）`);
  }
  return { tool: obj.tool, args: obj.args && typeof obj.args === 'object' ? obj.args : {} };
}

/** 规则规划器：演示用，输出 JSON 计划而不是自然语言。 */
function planFromQuestion(question, { id } = {}) {
  const q = String(question || '');
  if (/改成|修改|写入|保存正文/.test(q)) {
    return {
      refuse: true,
      message: '改文档不能由 Agent 直接执行。请用：ting docs propose <id> --body "新正文" --version <n>，再 ting docs accept <proposalId>。',
    };
  }
  if (id || /文档\s*(\d+)/.test(q) || /id[=:：\s]+(\d+)/i.test(q)) {
    const matched = id || (q.match(/文档\s*(\d+)/) || q.match(/id[=:：\s]+(\d+)/i) || [])[1];
    if (!matched) {
      return { steps: [{ tool: 'docs.list', args: {} }, { tool: 'docs.get', args: { idFromList: 0 } }] };
    }
    return { steps: [{ tool: 'docs.get', args: { id: String(matched) } }] };
  }
  if (/列表|有哪些|列出/.test(q)) {
    return { steps: [{ tool: 'docs.list', args: {} }] };
  }
  // 「写了什么 / 那篇」→ 先 list 再 get 第一篇，最多两步
  return { steps: [{ tool: 'docs.list', args: {} }, { tool: 'docs.get', args: { idFromList: 0 } }] };
}

/** R5 三条：有正文只复述；空文档说没查到；超时当失败。 */
function reflect(tool, data, error) {
  if (error) {
    if (error.timeout) return '请求超时，当作失败，不编内容。';
    if (error.code === 403) return '没有权限打开这篇文档。';
    if (error.code === 404) return '没查到这篇文档。';
    return error.message || '执行失败。';
  }
  if (tool === 'docs.get') {
    const body = (data?.body ?? '').trim();
    if (!body) return '没查到正文。';
    return body;
  }
  if (tool === 'docs.list') {
    const records = data?.records ?? [];
    if (!records.length) return '没查到文档。';
    return `共 ${data.total ?? records.length} 篇：` + records.map((r) => r.title).join('、');
  }
  return '完成。';
}

async function executePlanStep(base, token, step, listCache) {
  const plan = parsePlan(step);
  if (plan.tool === 'docs.list') {
    const data = await cmdDocsList(base, token, 1, 10, { quiet: true });
    return { tool: plan.tool, data };
  }
  if (plan.tool === 'docs.get') {
    let id = plan.args.id;
    if (id == null && plan.args.idFromList != null) {
      const idx = Number(plan.args.idFromList) || 0;
      id = listCache?.records?.[idx]?.id;
      if (!id) throw Object.assign(new Error('列表为空，无法读取文档'), { code: 404 });
    }
    if (!id) throw new Error('docs.get 缺少 id');
    const data = await cmdDocsGet(base, token, String(id), { quiet: true });
    return { tool: plan.tool, data };
  }
  throw new Error(`不允许的工具：${plan.tool}`);
}


async function cmdPublish(base, token, filePath, title, slug) {
  if (!filePath || !existsSync(filePath)) {
    console.error('请提供存在的 HTML 文件：ting publish ./page.html');
    process.exit(1);
  }
  const html = readFileSync(filePath, 'utf8');
  const body = { html };
  if (title) body.title = title;
  if (slug) body.slug = slug;
  if (!body.title) {
    const baseName = filePath.replace(/^.*[\\/]/, '').replace(/\.html?$/i, '');
    body.title = baseName || '未命名页面';
  }
  const data = await api(base, '/docs/publish', { method: 'POST', token, body });
  const origin = (process.env.TING_PUBLIC_ORIGIN || 'http://127.0.0.1:8080').replace(/\/$/, '');
  const url = `${origin}${data.publicPath}`;
  console.log(JSON.stringify({ ...data, url }, null, 2));
  console.log(url);
  return data;
}

async function cmdAgent(base, token, args) {
  let steps = [];
  if (args.plan) {
    steps = [parsePlan(args.plan)];
  } else {
    const question = args._.slice(1).join(' ').trim();
    if (!question) {
      console.error('请提供问题或 --plan JSON');
      process.exit(1);
    }
    const planned = planFromQuestion(question, { id: args.id });
    if (planned.refuse) {
      console.log(planned.message);
      return;
    }
    steps = planned.steps.slice(0, MAX_AGENT_STEPS);
    for (const s of steps) {
      console.log('计划:', JSON.stringify(s));
    }
  }

  let listCache = null;
  let lastSpeech = '';
  const limit = Math.min(steps.length, MAX_AGENT_STEPS);
  for (let i = 0; i < limit; i++) {
    try {
      const result = await executePlanStep(base, token, steps[i], listCache);
      if (result.tool === 'docs.list') listCache = result.data;
      lastSpeech = reflect(result.tool, result.data, null);
      // 中间步若是 list 且还有 get，只打印计划结果摘要到 stderr，最终人话在最后
      if (i < limit - 1 && result.tool === 'docs.list') {
        console.error('[step]', lastSpeech);
        continue;
      }
    } catch (e) {
      lastSpeech = reflect(steps[i].tool || 'docs.get', null, e);
      console.log(lastSpeech);
      return;
    }
  }
  console.log(lastSpeech);
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  if (args.help || args._.length === 0) usage(args.help ? 0 : 1);
  const cmd = args._[0];
  const cred = loadCred();
  const base = args.api || cred?.apiBase || DEFAULT_BASE;

  if (cmd === 'login') {
    await cmdLogin(base, !!args.device);
    return;
  }
  if (cmd === 'logout') {
    if (!cred?.token) {
      clearToken();
      console.log('已退出');
      return;
    }
    await cmdLogout(base, cred.token);
    return;
  }
  // 写操作/读文档都要先有登录态：没有或失效则弹浏览器授权
  const authed = await ensureAuth(base);
  const token = authed.token;
  if (cmd === 'whoami') { await cmdWhoami(base, token); return; }
  if (cmd === 'publish') {
    const file = args.file || args._[1];
    await cmdPublish(docBase(base), token, file, args.title, args.slug);
    return;
  }
  if (cmd === 'agent') {
    await cmdAgent(docBase(base), token, args);
    return;
  }
  if (cmd === 'docs') {
    const sub = args._[1];
    const dbase = docBase(base);
    if (sub === 'list') { await cmdDocsList(dbase, token, args.page, args.size); return; }
    if (sub === 'get') {
      const id = args._[2];
      if (!id) { console.error('请提供文档 id：ting docs get <id>'); process.exit(1); }
      await cmdDocsGet(dbase, token, id);
      return;
    }
    if (sub === 'create') {
      if (!args.title) { console.error('请提供标题：ting docs create --title "标题"'); process.exit(1); }
      await cmdDocsCreate(dbase, token, args.title);
      return;
    }
    if (sub === 'save') {
      const id = args._[2];
      if (!id || !args.title || args.version == null) {
        console.error('用法：ting docs save <id> --title "标题" --body "正文" --version <n>');
        process.exit(1);
      }
      await cmdDocsSave(dbase, token, id, args.title, args.body, args.version);
      return;
    }
    if (sub === 'propose') {
      const id = args._[2];
      if (!id || args.version == null) {
        console.error('用法：ting docs propose <id> --body "新正文" --version <n>');
        process.exit(1);
      }
      await cmdDocsPropose(dbase, token, id, args.body, args.version);
      return;
    }
    if (sub === 'accept') {
      const id = args._[2];
      if (!id) { console.error('用法：ting docs accept <proposalId>'); process.exit(1); }
      await cmdDocsAccept(dbase, token, id);
      return;
    }
    if (sub === 'delete') {
      const id = args._[2];
      if (!id) { console.error('用法：ting docs delete <id>'); process.exit(1); }
      await cmdDocsDelete(dbase, token, id);
      return;
    }
    usage(1);
  }
  usage(1);
}

main().catch((e) => {
  console.error(e.message || e);
  process.exit(1);
});
