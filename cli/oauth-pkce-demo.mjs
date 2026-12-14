#!/usr/bin/env node
/**
 * M8 演示：授权码 + PKCE 换 Token（需已能打开网关与前端）。
 *
 * 用法：
 *   1. 启动 nacos / redis / mysql、system、gateway、web
 *   2. node cli/oauth-pkce-demo.mjs
 *   3. 按提示在浏览器登录并授权，把回调地址整段贴回终端
 */
import { createHash, randomBytes } from 'node:crypto';
import { createInterface } from 'node:readline/promises';
import { stdin as input, stdout as output } from 'node:process';

const ISSUER = process.env.OAUTH_ISSUER || 'http://127.0.0.1:8080/api/system';
const CLIENT_ID = process.env.OAUTH_CLIENT_ID || 'demo-app';
const REDIRECT_URI = process.env.OAUTH_DEMO_REDIRECT_URI || 'http://127.0.0.1:5174/callback';

function b64url(buf) {
  return Buffer.from(buf).toString('base64url');
}

function pkce() {
  const verifier = b64url(randomBytes(32));
  const challenge = b64url(createHash('sha256').update(verifier).digest());
  return { verifier, challenge };
}

const { verifier, challenge } = pkce();
const state = b64url(randomBytes(16));

const authorize = new URL(`${ISSUER}/oauth2/authorize`);
authorize.searchParams.set('response_type', 'code');
authorize.searchParams.set('client_id', CLIENT_ID);
authorize.searchParams.set('redirect_uri', REDIRECT_URI);
authorize.searchParams.set('scope', 'openid profile');
authorize.searchParams.set('state', state);
authorize.searchParams.set('code_challenge', challenge);
authorize.searchParams.set('code_challenge_method', 'S256');

console.log('1) 浏览器打开（未登录会跳到后台登录页）：\n');
console.log(authorize.toString());
console.log('\n2) 登录成功后会跳到回调地址（页面可能打不开，把地址栏完整 URL 粘贴回来）：\n');

const rl = createInterface({ input, output });
const callbackUrl = await rl.question('回调 URL: ');
rl.close();

const cb = new URL(callbackUrl.trim());
if (cb.searchParams.get('state') !== state) {
  console.error('state 不匹配，可能被篡改');
  process.exit(1);
}
const code = cb.searchParams.get('code');
if (!code) {
  console.error('回调里没有 code:', callbackUrl);
  process.exit(1);
}

const body = new URLSearchParams({
  grant_type: 'authorization_code',
  code,
  redirect_uri: REDIRECT_URI,
  client_id: CLIENT_ID,
  code_verifier: verifier,
});

const tokenRes = await fetch(`${ISSUER}/oauth2/token`, {
  method: 'POST',
  headers: { 'Content-Type': 'application/x-www-form-urlencoded', Accept: 'application/json' },
  body,
});
const tokenJson = await tokenRes.json();
if (!tokenRes.ok) {
  console.error('换 Token 失败', tokenRes.status, tokenJson);
  process.exit(1);
}

console.log('\nToken 响应：');
console.log(JSON.stringify(tokenJson, null, 2));

if (tokenJson.access_token) {
  const me = await fetch(`${ISSUER}/userinfo`, {
    headers: { Authorization: `Bearer ${tokenJson.access_token}` },
  });
  console.log('\nuserinfo:', await me.text());
}
