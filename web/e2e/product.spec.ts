import { test, expect } from '@playwright/test'

const hourlyEvents = Array.from({ length: 24 }, (_, i) => {
  const count = i < 4 ? 5 : 4
  const err = i < 4 ? 1 : 0
  return {
    hour: `2025-01-14T${String(i).padStart(2, '0')}:00:00Z`,
    count,
    ok: count - 1 - err,
    warn: 1,
    err,
  }
})

/**
 * Product-flow suite with API mocks (no live backend required).
 * Covers: overview charts, issues list → detail, reprocess affordance, login shell.
 */

const overview = {
  project: { name: 'E2E Fleet', slug: 'e2e-fleet' },
  devices: 10, open_issues: 2, events_today: 100, events_total: 1000, issues_total: 5,
  regressions: 1, resolved_issues: 3, fatal_open: 1, unhealthy_devices: 0,
  events_trend: Array.from({ length: 14 }, (_, i) => ({ date: `2025-01-${String(i + 1).padStart(2, '0')}`, count: 10 + i })),
  fatal_trend: Array.from({ length: 14 }, (_, i) => ({ date: `2025-01-${String(i + 1).padStart(2, '0')}`, count: i % 3 })),
  issues_trend: Array.from({ length: 14 }, (_, i) => ({ date: `2025-01-${String(i + 1).padStart(2, '0')}`, count: 1 })),
  events_hourly: hourlyEvents.map(({ hour, count }) => ({ hour, count })),
  severity_hourly: hourlyEvents.map(({ hour, ok, warn, err }) => ({ hour, ok, warn, err })),
  exception_hourly: Array.from({ length: 24 }, (_, i) => ({
    hour: `2025-01-14T${String(i).padStart(2, '0')}:00:00Z`, handled: 3, unhandled: 2,
  })),
  severity_24h: { ok: 72, warn: 24, err: 4 },
  by_severity: [
    { severity: 'ok', count: 100 },
    { severity: 'warning', count: 25 },
    { severity: 'error', count: 10 },
    { severity: 'fatal', count: 5 },
  ],
  by_architecture: [
    { name: 'cortex-m', count: 120 },
    { name: 'linux', count: 60 },
    { name: 'riscv', count: 51 },
  ],
  by_pipeline: [
    { pipeline: 'issue', count: 70 },
    { pipeline: 'health', count: 40 },
    { pipeline: 'log', count: 20 },
    { pipeline: 'metric', count: 10 },
  ],
  by_status: [{ status: 'open', count: 2 }, { status: 'resolved', count: 3 }],
  top_issues: [{
    id: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee',
    title: 'HardFault in e2e_test',
    severity: 'fatal', status: 'open', event_count: 9, affected_devices: 2,
    last_seen: new Date().toISOString(),
  }],
}

const issueDetail = {
  issue: {
    id: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee',
    title: 'HardFault in e2e_test',
    severity: 'fatal', status: 'open', fingerprint: 'fp-e2e',
    event_count: 9, affected_devices: 2, regression_count: 0,
    probable_cause: 'Null deref', first_seen: new Date().toISOString(), last_seen: new Date().toISOString(),
  },
  events: [{
    id: '11111111-1111-1111-1111-111111111111',
    event_id: 'evt-e2e-1', severity: 'fatal',
    frames: JSON.stringify([{ address: 134217728, function: 'main', file: 'app.c', line: 42 }]),
    analysis: JSON.stringify({
      summary: 'Null deref', unwind_method: 'dwarf-cfi',
      breadcrumbs: [{ type: 'log', message: 'boot', timestamp: new Date().toISOString(), category: 'system' }],
    }),
  }],
  activity: [{ id: '1', action: 'created', body: 'new issue', created_at: new Date().toISOString() }],
  comments: [],
}

test.describe('Product flows (mocked API)', () => {
  test.beforeEach(async ({ page }) => {
    await page.route('**/api/**', async (route) => {
      const url = route.request().url()
      const method = route.request().method()
      if (url.includes('/api/me')) {
        return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ email: 'e2e@test', role: 'admin' }) })
      }
      if (url.includes('/api/overview')) {
        return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(overview) })
      }
      if (url.includes('/api/issues/') && !url.endsWith('/issues') && method === 'GET') {
        return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(issueDetail) })
      }
      if (url.includes('/api/issues') && method === 'GET') {
        return route.fulfill({
          status: 200, contentType: 'application/json',
          body: JSON.stringify({ items: overview.top_issues, total: 1 }),
        })
      }
      if (url.includes('/status') && method === 'POST') {
        return route.fulfill({ status: 200, contentType: 'application/json', body: '{}' })
      }
      if (url.includes('/reprocess') && method === 'POST') {
        return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ queued: 1 }) })
      }
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ items: [], total: 0 }) })
    })
    await page.addInitScript(() => {
      localStorage.setItem('trace_session', 'e2e-token')
      localStorage.setItem('trace_project_id', '00000000-0000-4000-8000-000000000001')
    })
  })

  test('overview prioritizes issues and device context', async ({ page }) => {
    await page.goto('/overview')
    await expect(page.getByTestId('boot-splash')).toBeVisible({ timeout: 5_000 }).catch(() => {})
    await expect(page.getByTestId('overview')).toBeVisible({ timeout: 20_000 })
    await expect(page.getByRole('heading', { name: 'Overview' })).toBeVisible()
    await expect(page.locator('.brand-logo-img')).toBeVisible()
    await expect(page.getByTestId('metric-events-24h')).toContainText('100')
    await expect(page.getByTestId('overview-issue-row')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Device fleet' })).toBeVisible()
    await expect(page.locator('.nw-svg').first()).toBeVisible()
    await expect(page.locator('.live-pill')).toBeVisible()
  })

  test('overview tabs keep issue, event, and fleet analytics available', async ({ page }) => {
    await page.goto('/overview')
    await expect(page.getByTestId('overview')).toBeVisible({ timeout: 20_000 })

    await page.getByRole('tab', { name: /Issues/ }).click()
    await expect(page.getByRole('heading', { name: 'New issues' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Handled vs unhandled' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Issue status' })).toBeVisible()

    await page.getByRole('tab', { name: 'Events' }).click()
    await expect(page.getByRole('heading', { name: 'Event volume' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Severity by hour' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Pipeline volume' })).toBeVisible()
    await page.getByRole('button', { name: '24h', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'Events by hour' })).toBeVisible()

    await page.getByRole('tab', { name: 'Fleet' }).click()
    await expect(page.getByRole('heading', { name: 'Events by architecture' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Issues by device impact' })).toBeVisible()
  })

  test('issues list → detail with timeline', async ({ page }) => {
    await page.goto('/issues')
    await expect(page.getByTestId('issues-list')).toBeVisible({ timeout: 20_000 })
    await page.locator('.nw-exception').first().click()
    await expect(page).toHaveURL(/\/issues\/aaaaaaaa/)
    await expect(page.getByTestId('issue-detail')).toBeVisible()
    await expect(page.getByTestId('issue-detail').getByText('HardFault in e2e_test')).toBeVisible()
    await expect(page.getByText('Breadcrumb replay').or(page.getByText('Timeline'))).toBeVisible()
    await expect(page.getByTestId('issue-detail').getByText('Null deref')).toBeVisible()
  })

  test('export CSV control present', async ({ page }) => {
    await page.goto('/overview')
    await expect(page.getByRole('button', { name: 'Export CSV' })).toBeVisible({ timeout: 20_000 })
    await expect(page.getByRole('group', { name: 'Time range' })).toBeVisible()
  })

  test('login dialog still works when logged out affordance', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByTestId('auth-btn')).toBeVisible({ timeout: 20_000 })
  })

  test('mobile navigation and events table fit the viewport', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto('/overview')
    await expect(page.getByTestId('overview')).toBeVisible({ timeout: 20_000 })
    await expect(page.locator('.brand-text')).toHaveText('Trace')
    for (const width of [320, 390, 820, 1440]) {
      await page.setViewportSize({ width, height: 844 })
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
    }
    await page.setViewportSize({ width: 390, height: 844 })
    await page.route('**/api/events**', async route => {
      const url = new URL(route.request().url())
      if (url.pathname === '/api/events') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            items: [{
              id: 'event-e2e',
              state: 'processed',
              pipeline: 'issue',
              event_id: `evt_${'x'.repeat(80)}`,
              severity: 'fatal',
              received_at: new Date().toISOString(),
            }],
            total: 1,
          }),
        })
      }
      return route.fallback()
    })

    const hideSidebarButton = page.getByRole('button', { name: 'Hide sidebar' })
    expect(await hideSidebarButton.evaluate(node => parseFloat(getComputedStyle(node).minHeight))).toBeGreaterThan(40)
    await hideSidebarButton.click()
    await expect(page.locator('.sidebar')).toBeHidden()
    const showSidebarButton = page.getByRole('button', { name: 'Show sidebar' })
    await showSidebarButton.click()
    await expect(page.locator('.sidebar')).toBeVisible()
    const navigation = page.getByRole('navigation', { name: 'Primary navigation' })
    await expect(navigation.getByRole('link', { name: 'Settings' })).toBeVisible()
    expect(await navigation.evaluate(node => node.scrollWidth <= node.clientWidth)).toBe(true)
    expect(await page.locator('.app').evaluate(node => node.scrollWidth <= node.clientWidth)).toBe(true)
    expect(await page.locator('.trace-issue-list').evaluate(node => node.getBoundingClientRect().top + window.scrollY)).toBeLessThan(2_000)

    await navigation.getByRole('link', { name: 'Events' }).click()
    await expect(page.getByTestId('events-table')).toBeVisible({ timeout: 20_000 })
    await expect(page.getByText('Scroll horizontally to view all columns')).toBeVisible()
    expect(await page.getByTestId('events-table').evaluate(node => node.scrollWidth > node.clientWidth)).toBe(true)

    for (const width of [320, 390, 820, 1440]) {
      await page.setViewportSize({ width, height: 844 })
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
    }
  })

  test('sidebar header contents are vertically centered and can be collapsed', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/overview')
    await expect(page.getByTestId('overview')).toBeVisible({ timeout: 20_000 })

    for (const width of [390, 1440]) {
      await page.setViewportSize({ width, height: 900 })
      const brandAlignment = await page.locator('.brand').evaluate(node => {
        const box = node.getBoundingClientRect()
        const logo = node.querySelector('.brand-logo-img')!.getBoundingClientRect()
        const text = node.querySelector('.brand-text')!.getBoundingClientRect()
        const toggle = node.querySelector('.sidebar-toggle')!.getBoundingClientRect()
        const centerY = (box.top + box.bottom) / 2
        const contentCenterY = (Math.min(logo.top, text.top) + Math.max(logo.bottom, text.bottom)) / 2
        return {
          contentOffset: Math.abs(contentCenterY - centerY),
          toggleOffset: Math.abs((toggle.top + toggle.bottom) / 2 - centerY),
        }
      })
      expect(brandAlignment.contentOffset).toBeLessThan(2)
      expect(brandAlignment.toggleOffset).toBeLessThan(2)
    }

    await page.getByRole('button', { name: 'Hide sidebar' }).click()
    await expect(page.locator('.sidebar')).toBeHidden()
    await page.getByRole('button', { name: 'Show sidebar' }).click()
    await expect(page.locator('.sidebar')).toBeVisible()
  })

  test('Ctrl+K focuses global search', async ({ page }) => {
    await page.goto('/overview')
    await expect(page.getByTestId('overview')).toBeVisible({ timeout: 20_000 })
    await page.keyboard.press('Control+k')
    await expect(page.getByTestId('global-search')).toBeFocused()
  })

  test('button variants are compact and match the dark UI', async ({ page }) => {
    await page.goto('/overview')
    await expect(page.getByTestId('overview')).toBeVisible({ timeout: 20_000 })
    const ghostButton = page.getByRole('button', { name: 'Export CSV' })
    const ghostStyle = await ghostButton.evaluate(node => {
      const style = getComputedStyle(node)
      return { background: style.backgroundColor, height: node.getBoundingClientRect().height }
    })
    expect(ghostStyle.background).not.toBe('rgb(255, 255, 255)')
    expect(ghostStyle.height).toBeLessThanOrEqual(36)

    await page.goto('/projects')
    const primaryButton = page.getByRole('button', { name: 'New project' })
    await expect(primaryButton).toBeVisible({ timeout: 20_000 })
    const primaryStyle = await primaryButton.evaluate(node => {
      const table = document.querySelector('.table-wrap')!
      return {
        background: getComputedStyle(node).backgroundColor,
        height: node.getBoundingClientRect().height,
        gap: node.getBoundingClientRect().top - table.getBoundingClientRect().bottom,
      }
    })
    expect(primaryStyle.background).toBe('rgb(139, 92, 246)')
    expect(primaryStyle.height).toBeLessThanOrEqual(36)
    expect(primaryStyle.gap).toBeGreaterThanOrEqual(10)
  })

  test('dashboard charts use the available desktop width', async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 })
    await page.goto('/overview')
    await expect(page.getByTestId('overview')).toBeVisible({ timeout: 20_000 })
    const layout = await page.locator('.content').evaluate(node => {
      const main = node.closest('main')!
      return {
        contentWidth: node.getBoundingClientRect().width,
        mainWidth: main.getBoundingClientRect().width,
        rightGap: main.getBoundingClientRect().right - node.getBoundingClientRect().right,
      }
    })
    expect(layout.contentWidth).toBeGreaterThan(layout.mainWidth - 8)
    expect(layout.rightGap).toBeLessThanOrEqual(8)
  })

  test('device architecture labels fit desktop and mobile widths', async ({ page }) => {
    for (const width of [1600, 390]) {
      await page.setViewportSize({ width, height: 900 })
      await page.goto('/overview')
      await expect(page.getByTestId('overview')).toBeVisible({ timeout: 20_000 })

      const labels = page.locator('.trace-hardware-mix .hbar-row .meta')
      await expect(labels.first()).toBeVisible()
      const labelsFit = await labels.evaluateAll(nodes =>
        nodes.every(node => node.scrollWidth <= node.clientWidth),
      )
      expect(labelsFit).toBe(true)
    }
  })

  test('muted text keeps its muted foreground colour', async ({ page }) => {
    await page.goto('/overview')
    await expect(page.getByTestId('overview')).toBeVisible({ timeout: 20_000 })
    const colors = await page.evaluate(() => {
      const meta = document.querySelector('.meta')
      return {
        meta: meta ? getComputedStyle(meta).color : null,
        body: getComputedStyle(document.body).color,
      }
    })
    expect(colors.meta).not.toBeNull()
    expect(colors.meta).not.toBe(colors.body)
  })

  test('overview derives total issues when the API omits the total', async ({ page }) => {
    await page.route('**/api/overview', async route => {
      const { issues_total: _issuesTotal, ...withoutTotal } = overview
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(withoutTotal) })
    })
    await page.goto('/overview')
    await expect(page.getByTestId('overview')).toBeVisible({ timeout: 20_000 })
    await expect(page.getByTestId('metric-total-issues')).toHaveText('5')
  })

  test('device identifiers are keyboard-accessible links', async ({ page }) => {
    await page.route('**/api/devices**', async route => {
      const url = new URL(route.request().url())
      if (url.pathname === '/api/devices') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ items: [{ id: 'device-e2e', device_id: 'sensor-001', status: 'healthy' }], total: 1 }),
        })
      }
      return route.fallback()
    })
    await page.goto('/devices')
    const deviceLink = page.getByRole('link', { name: 'sensor-001' })
    await expect(deviceLink).toBeVisible({ timeout: 20_000 })
    await deviceLink.focus()
    await expect(deviceLink).toBeFocused()
  })
})
