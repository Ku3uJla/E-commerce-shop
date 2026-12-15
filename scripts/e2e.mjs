import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { setTimeout as sleep } from 'node:timers/promises';

const base = process.env.BASE_URL || 'http://localhost:8080';
async function call(method, path, status, { body, token, headers = {} } = {}) {
  if (token) headers = { ...headers, Authorization: 'Bearer ' + token };
  if (body) headers = { ...headers, 'Content-Type': 'application/json' };
  const res = await fetch(base + path, { method, headers, body: body && JSON.stringify(body), signal: AbortSignal.timeout(8000) });
  if (res.status !== status) throw new Error(method + ' ' + path + ' returned ' + res.status + ', expected ' + status);
  console.log(method + ' ' + path + ' -> ' + res.status);
  return res.json();
}
async function waitFor(name, probe, ok, timeout = 40_000) {
  const end = Date.now() + timeout;
  let last;
  do {
    try {
      last = await probe();
      if (ok(last)) return last;
    } catch (error) {
      last = error.message;
    }
    await sleep(500);
  } while (Date.now() < end);
  throw new Error(name + ' timed out: ' + JSON.stringify(last));
}
async function signup(role, headers) {
  const login = {email: role + '-' + randomBytes(8).toString('hex') + '@example.com', password: randomBytes(16).toString('hex')};
  await call('POST', '/auth/register', 201, {body: {...login, role}, headers});
  return call('POST', '/auth/login', 200, {body: login});
}
const { id, token } = await signup('user');
let {items} = await call('GET', '/products', 200, {token});
let product = items.find(row => row.price > 0 && row.price <= 10000);
if (!product) {
  let key = process.env.ADMIN_REGISTRATION_KEY;
  if (!key) {
    const env = await readFile('.env', 'utf8').catch(() => '');
    key = env.match(/^ADMIN_REGISTRATION_KEY=(.+)$/m)?.[1]?.trim();
  }
  if (!key) key = (await readFile('/bootstrap/admin', 'utf8')).trim();
  const admin = await signup('admin', {'X-Admin-Registration-Key': key});
  product = await call('POST', '/products', 200, {token: admin.token, body: {name: 'Demo keyboard', description: 'E2E fixture', price: 2500, stock: 100}});
}
await waitFor('order service readiness', () => call('GET', '/api/orders?userId=' + id, 200, {token}), () => true);
const initial = await call('GET', '/analytics/summary', 200, {token});
const traceId = randomBytes(16).toString('hex');
const traceparent = '00-' + traceId + '-' + randomBytes(8).toString('hex') + '-01';
const order = await call('POST', '/api/orders', 201, {token, headers: {traceparent}, body: {items: [{productId: product.id, quantity: 1}]}});
const confirmed = await waitFor('payment', () => call('GET', '/orders/' + order.id, 200, {token}), data => data.status === 'CONFIRMED' && data.paymentId);
const notification = await waitFor('notification', () => call('GET', '/api/notifications?userId=' + id, 200, {token}), data => data.items.some(item => item.orderId === order.id && item.event === 'PaymentCompleted'));
const summary = await waitFor('analytics', () => call('GET', '/analytics/summary', 200, {token}), data => data.totalOrders > initial.totalOrders && data.paidOrders > initial.paidOrders);
console.log(JSON.stringify({traceId, orderId: order.id, paymentId: confirmed.paymentId, productId: product.id, status: confirmed.status, notification: notification.items.find(item => item.orderId === order.id && item.event === 'PaymentCompleted').event, before: initial, after: summary}, null, 2));
if (process.env.DEMONSTRATE_ERROR === '1') {
  await call('GET', '/api/orders/check-payment/' + order.id + '?simulateFailure=true', 200, {token});
  await call('GET', '/products/invalid-id', 400, {token});
  await call('POST', '/orders/' + order.id + '/cancel', 200, {token});
}
