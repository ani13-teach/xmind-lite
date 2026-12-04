const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawn } = require('node:child_process');
const exe = process.env.XMIND_EXE || path.resolve(__dirname, '../dist/xmind-lite.exe');
const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'xmind-launch-'));
const env = { ...process.env, LOCALAPPDATA: scratch };
const instanceFile = path.join(scratch, 'XMindLite', 'instance.json');
const timeout = (ms, label) => new Promise((_, reject) => { const timer = setTimeout(() => reject(Error(label)), ms); timer.unref(); });
const children = [];
function launch(args) {
  const child = spawn(exe, args, { env, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
  children.push(child);
  const result = { child, stdout: '', stderr: '' };
  child.stdout.on('data', b => { result.stdout += b.toString('utf8'); });
  child.stderr.on('data', b => { result.stderr += b.toString('utf8'); });
  result.done = new Promise((resolve, reject) => { child.on('error', reject); child.on('exit', code => resolve(code)); });
  return result;
}
(async () => {
  assert.equal(process.platform, 'win32', '此测试验证 Windows 双击启动');
  const first = launch([]);
  let instance;
  try {
    await Promise.race([timeout(10000, '无参数启动超时'), new Promise((resolve, reject) => {
      let log = '';
      first.child.stderr.on('data', b => {
        log += b.toString('utf8');
        if (/http:\/\/127\.0\.0\.1:\d+\//.test(log)) {
          try { instance = JSON.parse(fs.readFileSync(instanceFile, 'utf8')); resolve(); } catch (e) { reject(e); }
        }
      });
      first.child.on('exit', code => reject(Error('启动提前退出：' + code + ' ' + log)));
    })]);
    assert.equal(instance.pid, first.child.pid);
    const api = async (endpoint, body) => {
      const response = await fetch(instance.url + 'api/' + endpoint, {
        headers: { 'X-XMind-Token': instance.token, 'Content-Type': 'application/json' },
        ...(body === undefined ? {} : { method: 'POST', body: JSON.stringify(body) }),
      });
      const result = await response.json();
      assert(result.ok, JSON.stringify(result));
      return result.data;
    };
    const proof = await api('instance');
    assert.equal(proof.pid, first.child.pid);
    const original = await api('new', { title: '重复启动保留的未保存导图', expectedRevision: 0 });
    const second = launch([]);
    assert.equal(await Promise.race([second.done, timeout(7000, '第二次无参数启动未返回')]), 0, second.stderr);
    assert(second.stderr.includes(instance.url), second.stderr);
    assert(!second.stderr.includes('PROFILE_BUSY'), second.stderr);
    assert.equal(second.stdout, '');
    const noBrowser = launch(['gui', '--no-browser']);
    assert.equal(await Promise.race([noBrowser.done, timeout(7000, '--no-browser 复用失败')]), 0, noBrowser.stderr);
    assert(noBrowser.stderr.includes(instance.url));
    assert.deepEqual(await api('document'), original);
    assert.deepEqual(JSON.parse(fs.readFileSync(instanceFile, 'utf8')), instance);
    await new Promise(resolve => setTimeout(resolve, 2000));
    await api('shutdown', { expectedRevision: original.revision });
    assert.equal(await Promise.race([first.done, timeout(5000, '测试实例未退出')]), 0);
    assert(!fs.existsSync(instanceFile), '退出后运行记录未清理');
    assert(fs.existsSync(path.join(scratch, 'XMindLite', 'recovery.json')), '未保存内容未写入恢复包');
    console.log(JSON.stringify({ ok: true, url: instance.url, firstLaunch: 'no arguments, browser enabled', repeatedLaunch: 'same server, exit 0', noBrowser: 'same server, exit 0', unsavedDocumentUnchanged: true, profileIsolated: true }));
  } finally {
    for (const child of children) if (child.exitCode === null) child.kill();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
