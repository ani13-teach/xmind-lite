const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const { spawn, execFileSync } = require('node:child_process');
const { chromium } = require('playwright');

const root = path.resolve(__dirname, '..');
const exe = process.env.XMIND_EXE || path.join(root, 'dist/xmind-lite.exe');
const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'xmind-header-'));
const out = path.join(root, 'tests/artifacts');

(async () => {
  const server = spawn(exe, ['gui', '--no-browser', '--profile-dir', path.join(scratch, 'profile')], {
    windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'],
  });
  let browser;
  try {
    const url = await new Promise((resolve, reject) => {
      let log = '';
      const timer = setTimeout(() => reject(Error('服务启动超时：' + log)), 10000);
      server.stderr.on('data', b => {
        log += b;
        const match = log.match(/http:\/\/127\.0\.0\.1:\d+\//);
        if (match) { clearTimeout(timer); resolve(match[0]); }
      });
      server.on('error', e => { clearTimeout(timer); reject(e); });
      server.on('exit', code => { clearTimeout(timer); reject(Error(log + ' ' + code)); });
    });
    browser = await chromium.launch({ headless: true, channel: 'chrome' });
    const page = await browser.newPage({ viewport: { width: 1920, height: 947 } });
    const errors = [], checks = [];
    page.on('pageerror', e => errors.push(e.message));
    await page.goto(url);
    const idle = () => page.waitForFunction(() => document.querySelector('#loading').hidden);
    await idle();
    await page.locator('#empty-new').click();
    await page.locator('#prompt-input').fill('中心主题');
    await page.locator('#text-form button[type=submit]').click();
    await idle();
    fs.mkdirSync(out, { recursive: true });

    async function check(name, width, height, fullTitle) {
      await page.setViewportSize({ width, height });
      const layout = await page.evaluate(() => {
        const rect = e => { const r = e.getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width }; };
        const title = document.querySelector('#filename');
        const status = document.querySelector('#save-status');
        const dirty = document.querySelector('#dirty-mark');
        const header = document.querySelector('.workbench-header');
        const items = [...header.children].filter(e => e.getBoundingClientRect().width > 0).map(rect);
        return {
          title: rect(title), titleText: title.textContent, clipped: title.scrollWidth > title.clientWidth + 1,
          status: rect(status), statusVisible: status.getBoundingClientRect().width > 0,
          dirty: rect(dirty), dirtyVisible: !dirty.hidden,
          items, spacer: rect(header.querySelector('.toolbar-spacer')), width: innerWidth, bodyWidth: document.body.scrollWidth,
          tooltip: title.title,
        };
      });
      assert(layout.title.width > 0, JSON.stringify(layout));
      assert(layout.bodyWidth <= width, '页面出现横向溢出');
      for (let i = 1; i < layout.items.length; i++) {
        assert(layout.items[i].left >= layout.items[i - 1].right - 1, '标题栏控件重叠');
      }
      assert(layout.items.at(-1).right <= width, '导出按钮超出窗口');
      if (fullTitle === true) assert(!layout.clipped, '有空间时文件名仍被截断：' + layout.titleText);
      if (fullTitle === false) assert(layout.clipped, '超长文件名应在剩余空间内省略：' + JSON.stringify(layout));
      if (layout.clipped) assert(layout.spacer.width <= 1, '文件名被截断时顶部仍留有可用空白');
      if (layout.statusVisible) {
        const prior = layout.dirtyVisible ? layout.dirty : layout.title;
        assert(layout.status.left - prior.right <= 11, '保存状态没有紧跟文件名');
        assert(Math.abs((layout.status.top + layout.status.bottom) - (layout.title.top + layout.title.bottom)) <= 1, '保存状态与文件名未保持同一行');
      }
      assert(layout.tooltip.includes(layout.titleText), '悬停提示缺少完整文件名');
      await page.screenshot({ path: path.join(out, `header-${name}-${width}.png`) });
      checks.push({ name, width, filename: layout.titleText, titleWidth: layout.title.width, clipped: layout.clipped });
    }

    for (const width of [1920, 1360, 900, 560, 320]) {
      await check('new', width, width === 1920 ? 947 : 760, width >= 560);
    }
    for (const [name, filename] of [
      ['normal', '产品研发计划与客户交付进度总览.xmind'],
      ['long', '产品研发计划-' + 'W'.repeat(150) + '.xmind'],
    ]) {
      const file = path.join(scratch, filename);
      execFileSync(exe, ['new', '--title', '中心主题', '--output', file]);
      await page.locator('#file-input').setInputFiles(file);
      await page.waitForFunction(filename => document.querySelector('#filename').textContent === filename || document.querySelector('#confirm-dialog').open, filename);
      if (await page.locator('#confirm-dialog').isVisible()) await page.locator('#confirm-discard').click();
      await page.waitForFunction(filename => document.querySelector('#filename').textContent === filename, filename);
      await idle();
      for (const width of [1920, 1360, 900, 560, 320]) {
        await check(name, width, 760, name === 'long' ? false : width >= 1360 ? true : null);
      }
    }
    assert.deepEqual(errors, []);
    console.log(JSON.stringify({ ok: true, checks }, null, 2));
  } finally {
    if (browser) await browser.close();
    server.kill();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
