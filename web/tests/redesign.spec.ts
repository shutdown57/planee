import { expect, test, type Locator, type Page, type Response } from '@playwright/test'
import type { ProjectTasks, Task } from '../app/lib/types'

const workspaceId = 'workspace-design'
const projectId = 'project-design'
const workspacePath = '/w/' + workspaceId
const projectPath = workspacePath + '/projects/' + projectId
const workspaceAPI = '/workspaces/' + workspaceId
const projectAPI = workspaceAPI + '/projects/' + projectId

const sampleTask: Task = {
  id: 'task-design', project_id: projectId, description: '', assignee_id: null,
  title: 'بررسی زمان‌بندی ' + 'Unbroken-scheduled-task-title'.repeat(4),
  status: 'todo', priority: 'none', labels: [], rank: 0, version: 1, archived: false,
  start_date: '2026-12-21', finish_date: '2026-12-24',
}

async function stubWorkspace(page: Page, work: ProjectTasks = { tasks: [sampleTask], dependencies: [], milestones: [] }) {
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
        return route.fulfill({ json: work })
      case '/notifications':
        return route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
      case '/events':
        return route.fulfill({ contentType: 'text/event-stream', body: 'event: ready\ndata: {}\n\n' })
      default: {
        const task = work.tasks.find(task => path === projectAPI + '/tasks/' + task.id)
        if (task) {
          if (route.request().method() === 'PUT') {
            Object.assign(task, route.request().postDataJSON())
            return route.fulfill({ json: task })
          }
          return route.fulfill({ json: { task, entries: [] } })
        }
        return route.fulfill({ json: [] })
      }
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

test('Gantt JavaScript loads only when the timeline opens', async ({ page, request }) => {
  await stubWorkspace(page)
  const scripts: Response[] = []
  page.on('response', response => {
    if (new URL(response.url()).pathname.startsWith('/_nuxt/') && response.url().endsWith('.js')) scripts.push(response)
  })
  const ganttScripts = async (responses: Response[]) => (await Promise.all(responses.map(async response =>
    (await response.text()).includes('gantt_task_line') ? response.url() : undefined,
  ))).filter(url => url !== undefined)

  await page.goto(projectPath)
  await expect(page.locator('.board-column')).toHaveCount(4)
  expect(await ganttScripts(scripts.slice())).toEqual([])

  await page.getByRole('tab', { name: 'Gantt' }).click()
  await expect(page.locator('.gantt_task_line')).toHaveCount(1)
  const ganttAssets = await ganttScripts(scripts.slice())
  expect(ganttAssets).toHaveLength(1)

  if (process.env.PLANEE_TEST_VERIFY_ASSETS === '1') {
    const [compressed, identity] = await Promise.all([
      request.get(ganttAssets[0]!, { headers: { 'Accept-Encoding': 'gzip' } }),
      request.get(ganttAssets[0]!, { headers: { 'Accept-Encoding': 'identity' } }),
    ])
    expect(compressed.ok()).toBe(true)
    expect(identity.ok()).toBe(true)
    expect(compressed.headers()['content-encoding']).toBe('gzip')
    expect(compressed.headers()['vary']).toContain('Accept-Encoding')
    expect(identity.headers()['content-encoding']).toBeUndefined()
    expect(await compressed.body()).toEqual(await identity.body())
  }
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
  await expect.poll(() => page.locator('.board-grid').evaluate(board => board.scrollWidth > board.clientWidth)).toBe(true)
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

function overflowingWork(): ProjectTasks {
  const tasks = Array.from({ length: 48 }, (_, index): Task => ({
    ...sampleTask,
    id: `layout-task-${index + 1}`,
    title: `Layout task ${index + 1}`,
    rank: index,
    priority: index === 47 ? 'high' : 'none',
    status: index < 24 ? 'todo' : index === 47 ? 'done' : 'progress',
  }))
  return {
    tasks: [...tasks, { ...sampleTask, id: 'layout-archived', title: 'Archived layout task', archived: true }],
    dependencies: tasks.slice(1, 12).map(task => ({ predecessor_id: tasks[0]!.id, successor_id: task.id })),
    milestones: Array.from({ length: 12 }, (_, index) => ({
      id: `layout-milestone-${index + 1}`, title: `Layout milestone ${index + 1}`, date: '2027-03-25',
    })),
  }
}

async function expectPanelFill(panel: Locator) {
  await expect.poll(() => panel.evaluate(element => {
    const scroller = element.closest('main')!
    const page = element.closest('.project-page')!
    const expectedBottom = scroller.getBoundingClientRect().bottom - parseFloat(getComputedStyle(page).paddingBottom)
    return Math.abs(expectedBottom - element.getBoundingClientRect().bottom)
  })).toBeLessThan(2)
}

function expectBoundedDocument(page: Page) {
  return expect.poll(() => page.evaluate(() => {
    const root = document.documentElement
    return root.scrollHeight <= root.clientHeight + 1 && root.scrollWidth <= root.clientWidth + 1
  })).toBe(true)
}

test('Kanban lanes scroll independently and support dragging and keyboard moves', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 860 })
  await stubWorkspace(page, overflowingWork())
  await page.goto(projectPath)
  const board = page.getByRole('region', { name: 'Kanban board' })
  const lanes = board.locator('.board-column')
  const todo = lanes.nth(0)
  const progress = lanes.nth(1).locator('.board-cards')
  const blocked = lanes.nth(2)
  await expect(lanes).toHaveCount(4)
  await expectPanelFill(board)
  await expectBoundedDocument(page)

  await todo.locator('.board-cards').press('End')
  await expect(todo.getByRole('button', { name: 'Layout task 24', exact: true })).toBeInViewport()
  await expect(todo.getByRole('heading')).toBeInViewport()
  await expect(todo.getByRole('button', { name: /Add task/ }).last()).toBeInViewport()
  expect(await progress.evaluate(element => element.scrollTop)).toBe(0)

  const dragRequest = page.waitForRequest(request => request.url().endsWith('/layout-task-24/move'))
  await todo.locator('.task-card').last().dragTo(blocked.locator('.board-cards'))
  expect((await dragRequest).postDataJSON()).toMatchObject({ status: 'blocked' })

  const keyboardRequest = page.waitForRequest(request => request.url().endsWith('/layout-task-24/move'))
  await todo.locator('.task-card').last().getByRole('button', { name: /Move .*Layout task 24/ }).press('Enter')
  await page.getByRole('menuitem', { name: 'Move up' }).press('Enter')
  expect((await keyboardRequest).postDataJSON()).toMatchObject({ status: 'todo', before_id: 'layout-task-23' })
})

for (const locale of ['en', 'fa']) {
  test(`Kanban reaches the final column within a narrow ${locale} viewport`, async ({ page, context, baseURL }) => {
    await context.addCookies([{ name: 'planee_locale', value: locale, url: baseURL! }])
    await page.setViewportSize({ width: 320, height: 800 })
    await stubWorkspace(page, overflowingWork())
    await page.goto(projectPath)
    const board = page.locator('.board-grid')
    const lastCard = board.getByRole('button', { name: 'Layout task 48', exact: true })
    await expect(lastCard).not.toBeInViewport()
    await lastCard.scrollIntoViewIfNeeded()
    await expect(lastCard).toBeInViewport()
    await expectPanelFill(board)
    await expectBoundedDocument(page)
  })
}

test('List fills the project at every task count and keeps the last row actionable', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await stubWorkspace(page, overflowingWork())
  await page.goto(projectPath + '?view=list')
  const panel = page.getByRole('region', { name: 'Project tasks' })
  const card = panel.getByRole('list', { name: 'Project tasks' })
  await expectPanelFill(panel)
  await expectBoundedDocument(page)
  await card.press('End')
  const last = card.getByRole('button', { name: 'Layout task 48' })
  await expect(last).toBeInViewport()
  await last.click()
  await expect(page.getByRole('dialog').getByLabel('Title')).toHaveValue('Layout task 48')
  await page.keyboard.press('Escape')

  await page.getByRole('button', { name: 'Show archived' }).click()
  await expect(card.getByRole('button', { name: 'Archived layout task' })).toBeInViewport()
  await expectPanelFill(panel)
  await page.getByRole('button', { name: 'Show active' }).click()
  await page.getByRole('combobox', { name: 'Filter by priority' }).click()
  await page.getByRole('option', { name: 'Low', exact: true }).click()
  await expect(panel.getByText('No matching tasks')).toBeInViewport()
  await expectPanelFill(panel)

  await page.setViewportSize({ width: 390, height: 300 })
  await expectBoundedDocument(page)
  await panel.scrollIntoViewIfNeeded()
  await expect(panel.getByText('No matching tasks')).toBeInViewport()
})

test('Gantt scrolls its chart and details within the project and adapts to width changes', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await stubWorkspace(page, overflowingWork())
  await page.goto(projectPath + '?view=gantt')
  const chart = page.getByRole('region', { name: 'Project timeline' })
  const dates = page.getByRole('group', { name: 'Task dates' })
  const links = page.getByRole('group', { name: 'Dependencies and milestones' })
  const conflicts = page.getByRole('group', { name: 'Schedule conflicts' })
  await expect(chart.locator('.gantt_task_line').first()).toBeVisible()
  await expectPanelFill(page.locator('.gantt-details'))
  await expectBoundedDocument(page)
  expect((await chart.boundingBox())!.height).toBeGreaterThan((await dates.boundingBox())!.height)

  const vertical = chart.locator('.gantt_ver_scroll')
  await chart.press('PageDown')
  await expect.poll(() => vertical.evaluate(element => element.scrollTop)).toBeGreaterThan(0)
  const grid = chart.locator('.gantt_grid_data')
  await expect(grid.locator('[data-task-id="layout-task-1"]')).not.toBeInViewport()
  await expect(chart.locator('.gantt_task_line[data-task-id="layout-task-1"]')).not.toBeInViewport()
  await conflicts.press('End')
  await expect(conflicts.getByRole('button', { name: 'Layout task 12', exact: true })).toBeInViewport()
  await links.press('End')
  await expect(links.getByRole('button', { name: 'Layout milestone 12' })).toBeInViewport()
  await dates.getByRole('button', { name: 'Layout task 48', exact: true }).click()
  const task = page.getByRole('dialog')
  await task.getByLabel('Finish date').fill('2026-12-25')
  const write = page.waitForRequest(request => request.method() === 'PUT' && request.url().endsWith('/layout-task-48'))
  await task.getByRole('button', { name: 'Save changes' }).click()
  expect((await write).postDataJSON().finish_date).toBe('2026-12-25')
  await expect(task).toBeHidden()
  await expect.poll(() => vertical.evaluate(element => element.scrollTop)).toBeGreaterThan(0)

  const oldWidth = (await chart.boundingBox())!.width
  await page.getByRole('button', { name: 'Toggle navigation' }).click()
  await expect.poll(async () => (await chart.boundingBox())!.width).toBeGreaterThan(oldWidth)
  await expect.poll(() => chart.locator('.gantt_container').first().evaluate(element => element.clientWidth)).toBeGreaterThan(oldWidth)

  await page.setViewportSize({ width: 390, height: 960 })
  await expect(dates).toBeHidden()
  await expect(links).toBeHidden()
  await chart.press('ArrowRight')
  await expect.poll(() => chart.locator('.gantt_hor_scroll').evaluate(element => element.scrollLeft)).toBeGreaterThan(0)
  const collapsedChartHeight = (await chart.boundingBox())!.height
  await page.getByRole('button', { name: 'Task dates', exact: true }).click()
  await expect(dates).toBeVisible()
  await expect.poll(async () => (await chart.boundingBox())!.height).toBeLessThan(collapsedChartHeight)
  await page.getByRole('button', { name: 'Dependencies and milestones', exact: true }).click()
  await expect(links).toBeVisible()
  await expect(dates).toBeHidden()
  await expectPanelFill(page.locator('.gantt-details'))
  await expectBoundedDocument(page)

  await page.setViewportSize({ width: 390, height: 600 })
  const lastMilestone = links.getByRole('button', { name: 'Layout milestone 12' })
  await lastMilestone.scrollIntoViewIfNeeded()
  await expect(lastMilestone).toBeInViewport()
  await expectBoundedDocument(page)
})

test('Gantt uses the available height even when there are no dated tasks', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await stubWorkspace(page, { tasks: [], dependencies: [], milestones: [] })
  await page.goto(projectPath + '?view=gantt')
  await expect(page.getByRole('region', { name: 'Project timeline' })).toBeHidden()
  await expectPanelFill(page.locator('.gantt-details'))
  await page.getByRole('button', { name: 'Task dates', exact: true }).click()
  await expect(page.getByRole('group', { name: 'Task dates' })).toBeInViewport()
  await expectPanelFill(page.locator('.gantt-details'))
  await expectBoundedDocument(page)
})
