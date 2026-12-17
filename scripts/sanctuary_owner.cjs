// A deterministic DOM/fetch test double for this repo's trusted embedded UI only.
// No browser, network, disk storage or external packages.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const input = JSON.parse(fs.readFileSync(0, 'utf8'));
function page(html, storage, alerts, post) {
  const source = html.split('<script>')[1].split('</script>')[0];
  const wish = {value: input.wish.text};
  const env = {
    location: {hostname: '127.0.0.1'},
    localStorage: storage,
    alert: msg => alerts.push(msg),
    prompt: () => '收到，谢谢。',
    document: {getElementById: name => {
      assert.equal(name, 'wish');
      return wish;
    }},
    fetch: async (url, req) => {
      if (url === '/api/state') return new Promise(() => {}); // refresh is outside this test
      return post(url, req);
    },
  };
  vm.runInNewContext(source, env, {timeout: 1000});
  return env;
}

async function run() {
  const saved = new Map();
  const storage = {setItem: (k,v) => saved.set(k,v), getItem: k => saved.get(k)};
  const alerts = [];
  const publish = (url, req) => {
    assert.equal(url, '/api/wish');
    assert.equal(req.method, 'POST');
    assert.equal(JSON.parse(req.body).text, input.wish.text);
    return {ok: true, json: async () => input.wish,
      headers: {get: k => k === 'X-Warm-Self' ? input.owner : null}};
  };
  await page(input.quiet, storage, alerts, publish).postWish();
  assert.equal(saved.get('warm-owner:' + input.wish.id), input.owner);
  assert.equal(alerts.length, 0);
  const locked = {setItem: () => {throw Error('browser storage disabled');}};
  await page(input.quiet, locked, alerts, publish).postWish();
  assert.equal(alerts.length, 1);
  assert.ok(alerts[0].includes('存储不可用'));
  let result;
  const confirm = (url, req) => {
    assert.equal(url, '/api/confirm');
    assert.equal(req.method, 'POST');
    result = {owner: req.headers['X-Warm-Self'], body: JSON.parse(req.body)};
    return {ok: true};
  };
  await page(input.full, storage, alerts, confirm).confirmCare(input.wish.id, input.offer);
  if (result.body.choice) {
    assert.equal(result.body.choice.offer_by, input.offer.offer_by);
    assert.equal(result.body.choice.offer_message, "here");
  }
  assert.equal(result.owner, input.owner);
  assert.equal(result.body.wish_id, input.wish.id);
  process.stdout.write(JSON.stringify(result));
}
run().catch(() => { console.error('sanctuary continuity check failed'); process.exitCode = 1; });
