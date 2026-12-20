// No installation. Execute the shipped JS with Web Crypto and a minimal DOM.
// This tests verifier logic, not UI rendering or full browser compatibility.
const fs = require('node:fs'), vm = require('node:vm'), assert = require('node:assert/strict');
const script = fs.readFileSync('verifiers/web/xyz-browser-verifier.html','utf8').split('<script>')[1].split('</script>')[0];
const output = {};
const ctx = {document:{getElementById:id=>id==='out'?output:{}}, TextEncoder, TextDecoder,
  crypto:require('node:crypto').webcrypto, atob, Blob, Response, DecompressionStream, performance};
vm.runInNewContext(script,ctx);
async function main(){
  const dir='testdata/vectors/';
  const tests=fs.readdirSync(dir).filter(f=>f.endsWith('.expect')).sort();
  assert(tests.includes('good.expect') && tests.includes('sig-tampered.expect'));
  let failed=0;
  for(const spec of tests){
    const file=spec.replace(/\.expect$/,'.cap');
    const expected=/^code=(\w+)/m.exec(fs.readFileSync(dir+spec,'utf8'))[1];
    await ctx.verifyXYZ(Object.assign(new Blob([fs.readFileSync(dir+file)]),{name:file}));
    const actual=output.className==='ok'?'OK':(output.textContent.match(/ERR_XYZ_\w+/)||['UNKNOWN'])[0];
    console.log(file,'expected='+expected,'actual='+actual);
    if(actual!==expected)failed++;
  }
  assert.equal(failed,0);
  assert.equal(await ctx.verifySignature({},'root'),false);
  await assert.rejects(ctx.verifySignature({sig_hex:''},'root'),/BAD_PUBKEY/);
  assert(ctx.utf8Order('\uE000','\u{10000}')<0);
  ctx.crypto={subtle:{digest:ctx.crypto.subtle.digest.bind(ctx.crypto.subtle)}};
  await ctx.verifyXYZ(new Blob([fs.readFileSync(dir+'good.cap')]));
  assert.equal(output.className,'err');
  assert.match(output.textContent,/SIGNATURE_UNAVAILABLE/);
  console.log('unsigned, partial signature, UTF-8 order, unavailable crypto: passed');
  await require('./vault-vectors.cjs')();
}
main().catch(e=>{console.error(e);process.exitCode=1});
