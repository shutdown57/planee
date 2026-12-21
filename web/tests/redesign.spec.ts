import { expect, test, type Page } from '@playwright/test'

const workspaceId = 'workspace-design'
const projectId = 'project-design'
const workspacePath = '/w/' + workspaceId
const projectPath = workspacePath + '/projects/' + projectId
const workspaceAPI = '/workspaces/' + workspaceId
const projectAPI = workspaceAPI + '/projects/' + projectId

async function stubWorkspace(page: Page) {
  const project = {
    id: projectId,
    workspace_id: workspaceId,
    name: 'برنامه‌ریزی پروژه 2026 ' + 'Mixed-script-project-title'.repeat(4),
    description: 'Scheduling and planning',
    role: 'manager',
    archived: false,
  }
  await page.route('**/api/v1/**', async route => {
    const path = new URL(route.request().url()).pathname.replace('/api/v1', '')
    switch (path) {
      case '/auth/me':
        return route.fulfill({ json: { id: 'owner', name: 'Taylor Owner', email: 'owner@example.test' } })
      case '/workspaces':
        return route.fulfill({ json: [{ id: workspaceId, name: 'Design workspace', role: 'owner' }] })
      case workspaceAPI + '/projects':
        return route.fulfill({ json: [project] })
      case projectAPI:
        return route.fulfill({ json: project })
      case projectAPI + '/tasks':
        return route.fulfill({ json: {
          tasks: [{
            id: 'task-design',
            title: 'بررسی زمان‌بندی ' + 'Unbroken-scheduled-task-title'.repeat(4),
            status: 'todo',
            priority: 'none',
            labels: [],
            rank: 0,
            start_date: '2026-12-21',
            finish_date: '2026-12-24',
          }],
          dependencies: [],
          milestones: [],
        } })
      case '/notifications':
        return route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
      case '/events':
        return route.fulfill({ contentType: 'text/event-stream', body: 'event: ready\ndata: {}\n\n' })
      default:
        return route.fulfill({ json: [] })
    }
  })
}

test('inbox displays loading before an empty response', async ({ page }) => {
  await stubWorkspace(page)
  let finishLoading!: () => void
  const loading = new Promise<void>(resolve => { finishLoading = resolve })
  await page.route('**/api/v1/notifications?before=0', async route => {
    await loading
    await route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
  })

  try {
    await page.goto('/inbox')
    await expect(page.getByRole('status').filter({ hasText: 'Loading notifications' })).toBeVisible()
    await expect(page.getByText('You’re caught up')).toHaveCount(0)
  } finally {
    finishLoading()
  }
  await expect(page.getByText(/you.re caught up/i)).toBeVisible()
})

test('project chat can recover from a failed request and show an unavailable conversation', async ({ page }) => {
  await stubWorkspace(page)
  let requests = 0
  await page.route('**/api/v1' + workspaceAPI + '/chats', async route => {
    if (++requests === 1) return route.fulfill({ status: 503, json: { code: 'databaseUnavailable' } })
    return route.fulfill({ json: [] })
  })

  await page.goto(projectPath + '?view=chat')
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(page.getByText('Loading project chat…')).toHaveCount(0)
  await page.getByRole('button', { name: 'Retry', exact: true }).click()
  await expect(page.getByText('Conversation unavailable', { exact: true })).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
  expect(requests).toBe(2)
})

test('a narrow Persian project fits and the glass has an accessible fallback', async ({ page, context, baseURL }) => {
  await stubWorkspace(page)
  await context.addCookies([{ name: 'planee_locale', value: 'fa', url: baseURL! }])
  await page.addInitScript(() => localStorage.setItem('planee_theme', 'dark'))
  await page.setViewportSize({ width: 320, height: 800 })
  await page.goto(projectPath)

  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await expect(page.locator('html')).toHaveClass(/\bdark\b/)
  await expect(page.locator('.board-column')).toHaveCount(4)
  await expect(page.locator('.board-grid')).toHaveCSS('grid-template-columns', /^\d+(\.\d+)?px$/)
  expect(await page.evaluate(() => Math.max(document.documentElement.scrollWidth, document.body.scrollWidth))).toBe(320)

  const topbar = page.locator('.topbar')
  await expect(topbar).toHaveCSS('backdrop-filter', 'blur(12px)')
  const cdp = await context.newCDPSession(page)
  await cdp.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-transparency', value: 'reduce' }] })
  await expect(topbar).toHaveCSS('backdrop-filter', 'none')

  const navigation = page.locator('[data-sidebar="trigger"]')
  await navigation.click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(navigation).toBeFocused()

  await page.getByRole('tab', { name: 'گانت', exact: true }).click()
  await expect(page.locator('.gantt_task_line').first()).toBeVisible()
  expect(await page.evaluate(() => Math.max(document.documentElement.scrollWidth, document.body.scrollWidth))).toBe(320)

  await page.emulateMedia({ forcedColors: 'active', reducedMotion: 'reduce' })
  await expect(topbar).toHaveCSS('backdrop-filter', 'none')
})
