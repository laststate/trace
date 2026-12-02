import { chromium } from 'playwright'

const browser = await chromium.launch({ headless: true })
const errors = []

const overview = {
  project: { name: 'Firmware Fleet', slug: 'firmware-fleet' },
  devices: 1842, open_issues: 12, events_today: 124200, events_total: 4820331,
  issues_total: 961, regressions: 2, resolved_issues: 8, fatal_open: 2, unhealthy_devices: 3,
  events_hourly: Array.from({ length: 24 }, (_, i) => ({ hour: `2026-12-01T${String(i).padStart(2, '0')}:00:00Z`, count: 20 + i * 2 })),
  events_trend: Array.from({ length: 14 }, (_, i) => ({ date: `2026-11-${String(i + 1).padStart(2, '0')}`, count: 800 + i * 30 })),
  fatal_trend: Array.from({ length: 14 }, (_, i) => ({ date: `2026-11-${String(i + 1).padStart(2, '0')}`, count: 2 + i })),
  issues_trend: Array.from({ length: 14 }, (_, i) => ({ date: `2026-11-${String(i + 1).padStart(2, '0')}`, count: 1 + (i % 4) })),
  severity_hourly: [], exception_hourly: [], severity_24h: { ok: 100, warn: 10, err: 2 },
  by_severity: [{ severity: 'fatal', count: 2 }, { severity: 'error', count: 18 }, { severity: 'warning', count: 30 }],
  by_architecture: [{ name: 'cortex-m', count: 40 }, { name: 'riscv', count: 12 }],
  by_pipeline: [{ pipeline: 'issue', count: 50 }],
  top_issues: [],
}

for (const [name, viewport] of [['desktop', { width: 1440, height: 1000 }], ['mobile', { width: 390, height: 844 }]]) {
  const page = await browser.newPage({ viewport })
  await page.route('**/api/**', r => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(
    r.request().url().includes('/api/overview') ? overview : { items: [], total: 0, email: 'x', role: 'admin' }
  ) }))
  await page.goto('http://127.0.0.1:4173/overview', { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('[data-testid="overview"]', { timeout: 30000 })
  await page.waitForTimeout(600)

  const overflow = await page.evaluate(() => ({ scroll: document.documentElement.scrollWidth, inner: window.innerWidth }))
  if (overflow.scroll > overflow.inner + 1) errors.push(`${name}: horizontal overflow ${overflow.scroll} > ${overflow.inner}`)

  if (name === 'desktop') {
    const chart = page.locator('.nw-chart svg').first()
    await chart.hover({ position: { x: 200, y: 60 } })
    await page.waitForTimeout(200)
    const tip = await page.locator('.ls-chart-tip').count()
    if (!tip) errors.push('desktop: chart hover tooltip did not appear')
    else console.log('desktop: tooltip shown on hover')
  }

  await page.screenshot({ path: `preview-shots/verify-${name}.png`, fullPage: false })
  console.log(`${name}: overflow ${overflow.scroll}/${overflow.inner}`)
  await page.close()
}

await browser.close()
if (errors.length) { console.error(errors.join('\n')); process.exit(1) }
console.log('verification: OK')
