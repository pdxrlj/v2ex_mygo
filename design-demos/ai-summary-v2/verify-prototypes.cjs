/*
 * verify-prototypes.cjs — 交互与状态自检脚本（AI 总结 v2 三方向原型）
 *
 * 用法：
 *   node design-demos/ai-summary-v2/verify-prototypes.cjs
 * 依赖：
 *   Playwright（默认走本机已有路径，可用环境变量 PW_PATH 覆盖）
 *
 * 覆盖：初始居中 / 拖动 / 视口夹取 / 双击复位 / 重新生成 loading /
 *       评论要点收起展开 / 关闭·重开·Esc / 窄窗口 600×900
 * 产物：shots/state-*-dragged.png、state-*-loading.png、state-*-collapsed.png、direction-*-narrow.png
 */
const path = require('path');
const fs = require('fs');
const { chromium } = require(process.env.PW_PATH || 'D:\\code\\web\\story_spider\\node_modules\\playwright');

const DIR = __dirname;
const BASE = 'file:///' + DIR.replace(/\\/g, '/') + '/';
const SHOTS = path.join(DIR, 'shots');
fs.mkdirSync(SHOTS, { recursive: true });

const pages = [
  { key: 'a-triptych', file: 'direction-a-triptych.html' },
  { key: 'b-poster', file: 'direction-b-poster.html' },
  { key: 'c-marginalia', file: 'direction-c-marginalia.html' },
];

(async () => {
  const browser = await chromium.launch();
  let failures = 0;
  const ok = (cond, msg) => {
    console.log((cond ? '  \u2713 ' : '  \u2717 ') + msg);
    if (!cond) failures++;
  };

  for (const pg of pages) {
    console.log('\n== ' + pg.file);
    const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
    const errors = [];
    page.on('pageerror', (e) => errors.push(String(e)));
    page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
    await page.goto(BASE + pg.file);
    await page.waitForTimeout(450);

    const box = () => page.locator('#modal').boundingBox();
    const cls = () => page.locator('#modal').getAttribute('class').then((v) => v || '');
    const text = (sel) => page.locator(sel).innerText();

    const b0 = await box();
    ok(Math.abs(b0.width - 780) < 1 && Math.abs(b0.height - 680) < 1, `modal size ${Math.round(b0.width)}x${Math.round(b0.height)}`);
    ok(Math.abs(b0.x - 330) <= 1 && Math.abs(b0.y - 110) <= 1, `initial centered at ${Math.round(b0.x)},${Math.round(b0.y)}`);

    /* drag +150,+80 */
    const h = await page.locator('#dragHandle').boundingBox();
    const sx = h.x + h.width / 2;
    const sy = h.y + h.height / 2;
    await page.mouse.move(sx, sy);
    await page.mouse.down();
    await page.mouse.move(sx + 60, sy + 30, { steps: 4 });
    const midClass = await cls();
    await page.mouse.move(sx + 150, sy + 80, { steps: 6 });
    await page.screenshot({ path: path.join(SHOTS, `state-${pg.key}-dragged.png`) });
    await page.mouse.up();
    await page.waitForTimeout(80);
    const b1 = await box();
    ok(/dragging/.test(midClass), 'dragging class active while pointer is down');
    ok(Math.abs((b1.x - b0.x) - 150) <= 1 && Math.abs((b1.y - b0.y) - 80) <= 1,
      `drag moved modal by ${Math.round(b1.x - b0.x)},${Math.round(b1.y - b0.y)}`);
    ok(!/dragging/.test(await cls()), 'dragging class removed after pointer up');

    /* clamp: far top-left */
    const h2 = await page.locator('#dragHandle').boundingBox();
    await page.mouse.move(h2.x + 300, h2.y + 20);
    await page.mouse.down();
    await page.mouse.move(-2000, -2000, { steps: 4 });
    await page.mouse.up();
    const b2 = await box();
    ok(b2.x >= 9 && b2.y >= 9, `clamped top-left at ${Math.round(b2.x)},${Math.round(b2.y)} (edge 10)`);

    /* clamp: far bottom-right */
    const h3 = await page.locator('#dragHandle').boundingBox();
    await page.mouse.move(h3.x + 300, h3.y + 20);
    await page.mouse.down();
    await page.mouse.move(4000, 4000, { steps: 4 });
    await page.mouse.up();
    const b3 = await box();
    ok(Math.abs(b3.x + b3.width - 1430) <= 1 && Math.abs(b3.y + b3.height - 890) <= 1,
      `clamped bottom-right at ${Math.round(b3.x + b3.width)},${Math.round(b3.y + b3.height)}`);

    /* double-click resets */
    const h4 = await page.locator('#dragHandle').boundingBox();
    await page.mouse.dblclick(h4.x + 300, h4.y + 20);
    await page.waitForTimeout(120);
    const b4 = await box();
    ok(Math.abs(b4.x - 330) <= 1 && Math.abs(b4.y - 110) <= 1, `double-click recentered at ${Math.round(b4.x)},${Math.round(b4.y)}`);

    /* regenerate -> loading -> back */
    await page.locator('#regenBtn').click();
    await page.waitForTimeout(120);
    ok(/is-loading/.test(await cls()), 'loading state on after 重新生成');
    ok(await page.locator('#regenBtn').isDisabled(), 'regen button disabled while loading');
    ok((await text('#regenText')) === '正在整理…', `regen label while loading = ${await text('#regenText')}`);
    await page.screenshot({ path: path.join(SHOTS, `state-${pg.key}-loading.png`) });
    await page.waitForTimeout(1050);
    ok(!/is-loading/.test(await cls()), 'loading state off after ~950ms');
    ok((await text('#regenText')) === '重新生成', 'regen label restored');

    /* comments toggle */
    await page.locator('#toggleComments').click();
    ok(/lean/.test(await cls()), 'lean class on after collapsing 评论要点');
    ok((await text('#toggleText')) === '展开评论要点', 'toggle label = 展开评论要点');
    ok((await page.locator('#toggleComments').getAttribute('aria-expanded')) === 'false', 'aria-expanded=false');
    await page.screenshot({ path: path.join(SHOTS, `state-${pg.key}-collapsed.png`) });
    await page.locator('#toggleComments').click();
    ok((await text('#toggleText')) === '收起评论要点', 'toggle label restored = 收起评论要点');
    ok(!/lean/.test(await cls()), 'lean class removed after expanding');

    /* close / reopen / Escape */
    await page.locator('#closeBtn').click();
    ok(await page.locator('#modalLayer').isHidden(), '关闭 hides modal layer');
    ok(await page.locator('#reopenBtn').isVisible(), 'reopen button visible');
    await page.locator('#reopenBtn').click();
    ok(await page.locator('#modalLayer').isVisible(), 'reopen shows modal again');
    await page.keyboard.press('Escape');
    ok(await page.locator('#modalLayer').isHidden(), 'Escape closes modal');
    await page.locator('#reopenBtn').click();
    ok(await page.locator('#modalLayer').isVisible(), 'reopen after Escape works');

    ok(errors.length === 0, 'no console/page errors' + (errors.length ? ': ' + errors.join(' | ') : ''));
    await page.close();

    /* narrow window 600x900 */
    const pn = await browser.newPage({ viewport: { width: 600, height: 900 } });
    await pn.goto(BASE + pg.file);
    await pn.waitForTimeout(450);
    const nb = await pn.locator('#modal').boundingBox();
    const overflow = await pn.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    ok(nb.x >= 0 && nb.width <= 585 && overflow <= 0,
      `narrow 600px: modal ${Math.round(nb.width)}px wide at x=${Math.round(nb.x)}, hOverflow=${overflow}`);
    await pn.screenshot({ path: path.join(SHOTS, `direction-${pg.key}-narrow.png`) });
    await pn.close();
  }

  await browser.close();
  console.log(failures ? `\n${failures} check(s) FAILED` : '\nALL CHECKS PASSED');
  process.exit(failures ? 1 : 0);
})();
