const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawn, execFileSync } = require('node:child_process');
const { chromium } = require('playwright');
const root = path.resolve(__dirname, '..');
const exe = process.env.XMIND_EXE || path.join(root, 'dist/xmind-lite.exe');
const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'xmind-rename-ui-'));
const profile = path.join(scratch, 'profile');
const source = path.join(scratch, '原文件.xmind');
const collision = path.join(scratch, '已存在.xmind');
const out = path.join(root, 'tests/artifacts');
fs.mkdirSync(profile);
fs.mkdirSync(out, { recursive: true });
execFileSync(exe, ['new', '--title', '磁盘原件', '--output', source]);
execFileSync(exe, ['new', '--title', '同名文件', '--output', collision]);
const originalBytes = fs.readFileSync(source), collisionBytes = fs.readFileSync(collision);
fs.writeFileSync(path.join(profile, 'recent.json'), JSON.stringify([{ name: '原文件.xmind', path: source }]));

(async () => {
  const server = spawn(exe, ['gui', '--no-browser', '--profile-dir', profile], { windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
  let browser;
  try {
    const url = await new Promise((resolve, reject) => {
      let log = '';
      const timer = setTimeout(() => reject(Error(log)), 10000);
      server.stderr.on('data', b => { log += b; const m = log.match(/http:\/\/127\.0\.0\.1:\d+\//); if (m) { clearTimeout(timer); resolve(m[0]); } });
      server.on('error', e => { clearTimeout(timer); reject(e); });
      server.on('exit', code => { clearTimeout(timer); reject(Error(log + ' ' + code)); });
    });
    browser = await chromium.launch({ headless: true, channel: 'chrome' });
    const page = await browser.newPage({ viewport: { width: 1360, height: 900 } });
    const errors = [], renames = [];
    page.on('pageerror', e => errors.push(e.message));
    page.on('request', r => { if (r.url().endsWith('/api/rename')) renames.push(r.postDataJSON()); });
    const idle = () => page.waitForFunction(() => document.querySelector('#loading').hidden);
    const data = () => page.evaluate(async () => (await (await fetch('/api/document', { headers: { 'X-XMind-Token': document.querySelector('meta[name=xmind-token]').content } })).json()).data);
    const editor = page.locator('#filename-input'), title = page.locator('#filename');
    const begin = async () => { await title.click(); await editor.waitFor({ state: 'visible' }); await editor.evaluate(e => { if (document.activeElement !== e) throw Error('文件名没有获得光标'); }); };
    const committed = async name => { await editor.waitFor({ state: 'hidden' }); await page.waitForFunction(name => document.querySelector('#filename').textContent === name, name); await idle(); };

    await page.goto(url); await idle();
    assert.equal(await title.getAttribute('aria-disabled'), 'true');
    await title.click({ force: true }); assert.equal(await editor.isVisible(), false);
    await page.locator('#empty-new').click();
    await page.locator('#prompt-input').fill('中心主题');
    await page.locator('#text-form button[type=submit]').click(); await idle();
    await begin();
    assert.equal(await editor.inputValue(), '新建导图.xmind');
    assert.deepEqual(await editor.evaluate(e => [e.selectionStart, e.selectionEnd]), [0, 4]);
    await editor.fill('研发计划与客户交付总览.xmind');
    await page.screenshot({ path: path.join(out, 'filename-edit-desktop.png') });
    await editor.press('Enter'); await committed('研发计划与客户交付总览.xmind');
    assert.equal((await data()).filename, '研发计划与客户交付总览.xmind');
    await page.reload(); await idle(); assert.equal(await title.textContent(), '研发计划与客户交付总览.xmind');

    await title.focus(); await title.press('Enter'); await editor.waitFor({ state: 'visible' });
    await editor.fill('取消改名'); await editor.press('Escape');
    assert.equal(await title.textContent(), '研发计划与客户交付总览.xmind');
    await begin(); await editor.fill('中文方案');
    await editor.dispatchEvent('compositionstart');
    const beforeIme = renames.length;
    await editor.dispatchEvent('keydown', { key: 'Enter', isComposing: true });
    assert.equal(renames.length, beforeIme);
    assert(await editor.isVisible());
    await editor.dispatchEvent('compositionend');
    await editor.press('Enter'); await committed('中文方案.xmind');

    await begin(); await editor.fill('失焦确认'); await page.locator('#save-status').click(); await committed('失焦确认.xmind');
    await begin(); await editor.fill('非法/文件名'); await editor.press('Enter');
    await page.waitForFunction(() => document.querySelector('#filename-input').getAttribute('aria-invalid') === 'true');
    assert.equal(await editor.inputValue(), '非法/文件名');
    assert.equal((await data()).filename, '失焦确认.xmind');
    await editor.press('Escape'); await page.locator('#error-dismiss').click();

    await page.route('**/api/save', route => route.fulfill({ contentType: 'application/json', body: JSON.stringify({ ok: true, data: { cancelled: true } }) }), { times: 1 });
    await begin(); await editor.fill('快捷保存的文件');
    await editor.press('Control+s'); await committed('快捷保存的文件.xmind');
    assert.equal((await data()).filename, '快捷保存的文件.xmind');
    await begin(); await editor.fill('导出文件');
    const downloadPromise = page.waitForEvent('download');
    await page.locator('#header-export').click(); await page.locator('#export-xmind').click();
    const download = await downloadPromise;
    assert.equal(download.suggestedFilename(), '导出文件.xmind');

    await page.evaluate(async source => {
      const headers = { 'X-XMind-Token': document.querySelector('meta[name=xmind-token]').content, 'Content-Type': 'application/json' };
      const current = (await (await fetch('/api/document', { headers })).json()).data;
      const result = await (await fetch('/api/files/recent', { method: 'POST', headers, body: JSON.stringify({ expectedRevision: current.revision, path: source }) })).json();
      if (!result.ok) throw Error(JSON.stringify(result));
    }, source);
    await page.reload(); await idle();
    await begin(); await editor.fill('已存在'); await editor.press('Enter');
    await page.waitForFunction(() => document.querySelector('#filename-input').getAttribute('aria-invalid') === 'true');
    assert.equal(await editor.inputValue(), '已存在');
    assert.equal((await data()).filename, '原文件.xmind');
    assert.deepEqual(fs.readFileSync(source), originalBytes);
    assert.deepEqual(fs.readFileSync(collision), collisionBytes);
    await editor.fill('磁盘立即改名'); await editor.press('Enter'); await committed('磁盘立即改名.xmind');
    const renamed = path.join(scratch, '磁盘立即改名.xmind');
    assert.equal(fs.existsSync(source), false);
    assert.deepEqual(fs.readFileSync(renamed), originalBytes);
    assert.equal((await data()).dirty, false);
    await page.reload(); await idle(); assert.equal(await title.textContent(), '磁盘立即改名.xmind');

    await page.setViewportSize({ width: 560, height: 760 });
    await begin(); await editor.fill('窄窗口编辑文件名与客户交付计划');
    await page.screenshot({ path: path.join(out, 'filename-edit-narrow.png') });
    const layout = await page.evaluate(() => {
      const r = document.querySelector('#filename-input').getBoundingClientRect(), save = document.querySelector('#header-save').getBoundingClientRect();
      return { inputRight: r.right, saveLeft: save.left, body: document.body.scrollWidth, width: innerWidth };
    });
    assert(layout.inputRight <= layout.saveLeft && layout.body <= layout.width);
    await editor.press('Escape');
    await page.setViewportSize({ width: 1360, height: 900 });
    await page.screenshot({ path: path.join(out, 'filename-renamed-desktop.png') });
    assert.deepEqual(errors, []);
    console.log('PASS click/caret, keyboard, Enter/Esc, blur, IME, validation, Ctrl+S, export, reload, immediate disk rename, collision, narrow layout');
  } finally {
    if (browser) await browser.close();
    server.kill();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
