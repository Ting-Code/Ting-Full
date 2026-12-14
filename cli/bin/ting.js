#!/usr/bin/env node
import { chmodSync, existsSync, mkdirSync, readFileSync, unlinkSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';

const DEFAULT_BASE = process.env.TING_API_BASE || 'http://127.0.0.1:8080/api/system';
const CRED_DIR = join(homedir(), '.ting');
const CRED_FILE = join(CRED_DIR, 'credentials');

function usage(code = 0) {
  console.log(`用法:
  ting login [--api <baseUrl>]
  ting whoami [--api <baseUrl>]
  ting logout [--api <baseUrl>]

环境变量 TING_API_BASE 可设默认地址（默认 ${DEFAULT_BASE}）`);
  process.exit(code);
}

function parseArgs(argv) {
  const args = { _: [] };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--api') {
      args.api = argv[++i];
    } else if (a === '-h' || a === '--help') {
      args.help = true;
    } else {
      args._.push(a);
    }
  }
  return args;
}

async function api(base, path, { method = 'GET', body, token } = {}) {
  const headers = { Accept: 'application/json' };
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  const res = await fetch(`${base.replace(/\/$/, '')}${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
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
  try {
    chmodSync(CRED_FILE, 0o600);
  } catch {
    // Windows 可能不支持 chmod
  }
}

function loadCred() {
  if (!existsSync(CRED_FILE)) {
    return null;
  }
  return JSON.parse(readFileSync(CRED_FILE, 'utf8'));
}

function clearToken() {
  if (existsSync(CRED_FILE)) {
    unlinkSync(CRED_FILE);
  }
}

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

async function cmdLogin(base) {
  const code = await api(base, '/auth/device/code', { method: 'POST', body: {} });
  console.log(`请在浏览器打开: ${code.verificationUri}`);
  console.log(`输入设备码:     ${code.userCode}`);
  console.log(`等待授权中（每 ${code.interval} 秒轮询一次，${code.expiresIn} 秒内有效）...`);

  const deadline = Date.now() + code.expiresIn * 1000;
  let intervalMs = Math.max(1, code.interval) * 1000;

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
      if (e.msg === 'authorization_pending') {
        process.stdout.write('.');
        continue;
      }
      if (e.msg === 'slow_down') {
        intervalMs += 1000;
        process.stdout.write('!');
        continue;
      }
      if (e.msg === 'expired_token') {
        console.error('\n设备码已过期，请重新执行 ting login');
        process.exit(1);
      }
      console.error('\n' + (e.message || e));
      process.exit(1);
    }
  }
  console.error('\n等待超时，请重新执行 ting login');
  process.exit(1);
}

async function cmdWhoami(base, token) {
  const me = await api(base, '/auth/me', { token });
  console.log(JSON.stringify({
    id: me.user.id,
    username: me.user.username,
    nickname: me.user.nickname,
    roles: me.roles,
    passwordExpired: me.user.passwordExpired,
  }, null, 2));
}

async function cmdLogout(base, token) {
  try {
    await api(base, '/auth/logout', { method: 'POST', token });
  } catch (e) {
    if (e.code !== 401) {
      console.error(e.message || e);
    }
  }
  clearToken();
  console.log('已退出');
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  if (args.help || args._.length === 0) {
    usage(args.help ? 0 : 1);
  }
  const cmd = args._[0];
  const cred = loadCred();
  const base = args.api || cred?.apiBase || DEFAULT_BASE;

  if (cmd === 'login') {
    await cmdLogin(base);
    return;
  }
  if (!cred?.token) {
    console.error('未登录，请先执行 ting login');
    process.exit(1);
  }
  if (cmd === 'whoami') {
    await cmdWhoami(base, cred.token);
    return;
  }
  if (cmd === 'logout') {
    await cmdLogout(base, cred.token);
    return;
  }
  usage(1);
}

main().catch((e) => {
  console.error(e.message || e);
  process.exit(1);
});
