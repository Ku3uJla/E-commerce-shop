import http from 'k6/http';
import { check, sleep } from 'k6';
import exec from 'k6/execution';

const base = __ENV.BASE_URL || 'http://gateway:8090';
const acceptJson = { 'Content-Type': 'application/json' };
let token;

export const options = {
  stages: [
    { duration: '20s', target: 20 },
    { duration: '30s', target: 40 },
    { duration: '50s', target: 60 },
    { duration: '20s', target: 0 },
  ],
  summaryTrendStats: ['avg', 'p(50)', 'p(95)', 'p(99)', 'max'],
  thresholds: { http_req_failed: ['rate<0.02'], checks: ['rate>0.98'] },
  tags: { suite: 'marketplace-lab9' },
};

export function setup() {
  const credential = {email: 'load-' + Date.now() + '@example.com', password: 'local-load-' + Date.now()};
  const registered = http.post(base + '/auth/register', JSON.stringify(credential), { headers: acceptJson });
  if (registered.status !== 201) exec.test.abort('Registration returned ' + registered.status);
  const login = http.post(base + '/auth/login', JSON.stringify(credential), { headers: acceptJson });
  if (login.status !== 200) exec.test.abort('Login returned ' + login.status);
  const products = http.get(base + '/products', {headers: {Authorization:'Bearer ' + login.json('token')}});
  if (products.status !== 200 || !products.json('items').some(item => item.price > 0 && item.price <= 10000)) {
    exec.test.abort('Run the E2E scenario first to create an affordable product');
  }
  return credential;
}

export default function (credential) {
  if (!token) {
    const login = http.post(base + '/auth/login', JSON.stringify(credential), {headers: acceptJson, tags: {name: 'login'}});
    if (!check(login, { 'login returns 200': r => r.status === 200 })) { sleep(1); return; }
    token = login.json('token');
  }
  const headers = {...acceptJson, Authorization: 'Bearer ' + token};
  const products = http.get(base + '/products', {headers, tags: {name: 'catalog'}});
  if (check(products, {'catalog returns 200': r => r.status === 200})) {
    const product = products.json('items').find(item => item.price > 0 && item.price <= 10000);
    if (product) {
      const result = http.post(base + '/api/orders', JSON.stringify({items: [{productId:product.id,quantity:1}]}), {headers, tags: {name:'create order'}});
      check(result, {'order accepted with 201': r => r.status === 201});
    }
  }
  sleep(1);
}

export function handleSummary(data) {
  return {'/results/k6-summary.json': JSON.stringify(data, null, 2), stdout: JSON.stringify({
    requests: data.metrics.http_reqs?.values,
    latency_ms: data.metrics.http_req_duration?.values,
    errors: data.metrics.http_req_failed?.values
  }, null, 2) + '\n'};
}
