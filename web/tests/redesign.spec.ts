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
  created_at: '2026-12-20T22:30:00Z', completed_at: null,
}

async function stubWorkspace(page: Page, work: ProjectTasks = { tasks: [sampleTask], dependencies: [], milestones: [] }, archived = false) {
  const project = {
    id: projectId,
    workspace_id: workspaceId,
    name: 'برنامه‌ریزی پروژه 2026 ' + 'Mixed-script-project-title'.repeat(4),
    description: 'Scheduling and planning',
    role: 'manager',
    archived,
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
      case '/my-tasks':
      case workspaceAPI + '/my-tasks':
        return route.fulfill({ json: work.tasks.filter(task => !task.archived).map(task => ({
          ...task, project_name: project.name, workspace_id: workspaceId, workspace_name: 'Design workspace',
        })) })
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

async function chooseSort(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label, exact: true }).press('Enter')
  await page.getByRole('option', { name: option, exact: true }).click()
}

function sortableWork(tasks: (Partial<Task> & Pick<Task, 'id' | 'title'>)[]): ProjectTasks {
  return {
    tasks: tasks.map((task, index) => ({
      ...sampleTask, rank: index + 1, start_date: null, finish_date: null, ...task,
    })),
    dependencies: [],
    milestones: [],
  }
}

test('Project List sorts all three fields and keeps filters when switching views', async ({ page }) => {
  await stubWorkspace(page, sortableWork([
    { id: 'a', title: 'Zulu', priority: 'high', finish_date: '2026-12-24' },
    { id: 'b', title: 'Alpha', priority: 'low', finish_date: '2026-12-20' },
    { id: 'c', title: 'Bravo' },
    { id: 'd', title: 'Delta', priority: 'high', finish_date: '2026-12-24' },
    { id: 'e', title: 'Archived', priority: 'high', archived: true },
    { id: 'f', title: 'Archived undated', archived: true },
  ]))
  await page.goto(projectPath + '?view=list')
  const titles = page.getByRole('list', { name: 'Project tasks' }).locator('.task-title')
  const defaultOrder = ['Zulu', 'Alpha', 'Bravo', 'Delta']
  await expect(titles).toHaveText(defaultOrder)
  for (const [option, expected] of [
    ['Title · Ascending', ['Alpha', 'Bravo', 'Delta', 'Zulu']],
    ['Title · Descending', ['Zulu', 'Delta', 'Bravo', 'Alpha']],
    ['Due date · Ascending', ['Alpha', 'Zulu', 'Delta', 'Bravo']],
    ['Due date · Descending', ['Zulu', 'Delta', 'Alpha', 'Bravo']],
    ['Priority · Ascending', ['Alpha', 'Zulu', 'Delta', 'Bravo']],
    ['Priority · Descending', ['Zulu', 'Delta', 'Alpha', 'Bravo']],
  ] as const) {
    await chooseSort(page, 'Sort by', option)
    await expect(titles).toHaveText([...expected])
  }
  await chooseSort(page, 'Filter by priority', 'High')
  await expect(titles).toHaveText(['Zulu', 'Delta'])
  await page.getByRole('button', { name: 'Show archived' }).click()
  await expect(titles).toHaveText(['Archived'])
  await page.getByRole('tab', { name: 'Kanban' }).click()
  await expect(page.locator('.board-grid .task-title')).toHaveText(['Zulu', 'Delta'])
  await page.getByRole('tab', { name: 'List' }).click()
  await expect(page.getByRole('combobox', { name: 'Sort by' })).toContainText('Priority · Descending')
  await expect(titles).toHaveText(['Archived'])
  await page.getByRole('button', { name: 'Show active' }).click()
  await chooseSort(page, 'Filter by priority', 'All priorities')
  await chooseSort(page, 'Sort by', 'Default order')
  await expect(titles).toHaveText(defaultOrder)
})

test('both My Tasks scopes sort within their existing groups', async ({ page }) => {
  await stubWorkspace(page, sortableWork([
    { id: 'a', title: 'Old Zulu', finish_date: '2000-01-01' },
    { id: 'b', title: 'Old Alpha', finish_date: '2000-01-02' },
    { id: 'c', title: 'Future Echo', finish_date: '2099-01-01' },
    { id: 'd', title: 'Future Delta', finish_date: '2099-01-02' },
    { id: 'e', title: 'Undated Bravo' },
    { id: 'f', title: 'Done Charlie', status: 'done', finish_date: '2000-01-03' },
  ]))
  for (const path of [workspacePath + '/my-tasks', '/my-tasks']) {
    await page.goto(path)
    const groups = page.getByRole('main').locator('.page-content section')
    await expect(groups.getByRole('heading')).toHaveText(['Overdue', 'Upcoming', 'Undated', 'Done'])
    const titles = groups.locator('li button bdi.block')
    await expect(titles).toHaveText(['Old Zulu', 'Old Alpha', 'Future Echo', 'Future Delta', 'Undated Bravo', 'Done Charlie'])
    await chooseSort(page, 'Sort by', 'Title · Ascending')
    await expect(titles).toHaveText(['Old Alpha', 'Old Zulu', 'Future Delta', 'Future Echo', 'Undated Bravo', 'Done Charlie'])
    await chooseSort(page, 'Sort by', 'Title · Descending')
    await expect(titles).toHaveText(['Old Zulu', 'Old Alpha', 'Future Echo', 'Future Delta', 'Undated Bravo', 'Done Charlie'])
  }
})

test('workspace home previews five open assignments in stable due-date order', async ({ page }) => {
  await stubWorkspace(page, sortableWork([
    { id: 'undated', title: 'Undated task' },
    { id: 'same-b', title: 'First same-day task', finish_date: '2099-01-01' },
    { id: 'late', title: 'Latest task', finish_date: '2099-01-04' },
    { id: 'old', title: 'Overdue task', finish_date: '2000-01-01' },
    { id: 'done', title: 'Completed task', status: 'done', finish_date: '2000-01-01' },
    { id: 'same-a', title: 'Second same-day task', finish_date: '2099-01-01' },
    { id: 'next', title: 'Next dated task', finish_date: '2099-01-02' },
    { id: 'archived', title: 'Archived task', archived: true, finish_date: '2000-01-01' },
  ]))
  await page.goto(workspacePath)
  const preview = page.getByRole('region', { name: 'My Tasks' })
  await expect(preview.locator('li a bdi:first-child').filter({ hasText: /task/i })).toHaveText([
    'Overdue task', 'First same-day task', 'Second same-day task', 'Next dated task', 'Latest task',
  ])
  await expect(preview.getByRole('link', { name: 'View My Tasks' })).toHaveAttribute('href', workspacePath + '/my-tasks')
  await preview.getByRole('link', { name: /Overdue task/ }).click()
  await expect(page).toHaveURL(projectPath + '?task=old')
})

test('workspace preview retries independently and clears tasks when switching workspaces', async ({ page }) => {
  const otherId = 'workspace-other'
  const work = sortableWork([{ id: 'first', title: 'Original workspace task' }])
  await stubWorkspace(page, work)
  await page.route('**/api/v1/workspaces', route => route.fulfill({
    json: [
      { id: workspaceId, name: 'Design workspace', role: 'owner' },
      { id: otherId, name: 'Other workspace', role: 'member' },
    ],
  }))
  await page.route('**/api/v1' + workspaceAPI + '/my-tasks', route => route.fulfill({
    status: 500, json: { code: 'generic' },
  }), { times: 1 })
  let finishLoading!: () => void
  const loading = new Promise<void>(resolve => { finishLoading = resolve })
  await page.route('**/api/v1/workspaces/' + otherId + '/my-tasks', async route => {
    await loading
    await route.fulfill({ json: [] })
  })

  try {
    await page.goto(workspacePath)
    const preview = page.getByRole('region', { name: 'My Tasks' })
    await expect(preview.getByRole('alert')).toBeVisible()
    await expect(page.getByRole('region', { name: 'Projects' })).toBeVisible()
    await preview.getByRole('button', { name: 'Try again' }).click()
    await expect(preview.getByRole('link', { name: /Original workspace task/ })).toBeVisible()
    await page.getByRole('button', { name: 'Design workspace' }).click()
    await page.getByRole('menuitem', { name: 'Other workspace' }).click()
    await expect(page).toHaveURL('/w/' + otherId)
    await expect(preview.getByRole('status')).toHaveText('Loading your tasks…')
    await expect(preview.getByText('Original workspace task')).toHaveCount(0)
    finishLoading()
    await expect(preview.getByRole('heading', { name: 'No open assignments' })).toBeVisible()
  } finally {
    finishLoading()
  }
})

test('shared dialogs respect reduced motion and keyboard search remains instant', async ({ page }) => {
  await stubWorkspace(page)
  await page.goto(workspacePath)
  const create = page.getByRole('button', { name: 'New project', exact: true })
  await create.click()
  const dialog = page.getByRole('dialog', { name: 'New project' })
  await expect(dialog).toHaveCSS('animation-name', 'planee-surface-in')
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await create.click()
  await expect(dialog).toHaveCSS('animation-name', 'planee-fade-in')
  await expect(dialog).toHaveCSS('animation-duration', '0.08s')
  await page.keyboard.press('Escape')
  await expect(create).toBeFocused()
  await page.keyboard.press('Control+k')
  const search = page.getByRole('dialog', { name: 'Search tasks' })
  await expect(search).toHaveCSS('animation-name', 'none')
  await expect(search.getByRole('searchbox')).toBeFocused()
})

test('Persian title sorting works from the keyboard at narrow widths', async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: 'planee_locale', value: 'fa', url: baseURL! }])
  await page.setViewportSize({ width: 390, height: 844 })
  await stubWorkspace(page, sortableWork([
    { id: 'a', title: 'گزارش' }, { id: 'b', title: 'پایان' }, { id: 'c', title: 'آغاز' },
  ]))
  await page.goto(projectPath + '?view=list')
  const sort = page.getByRole('combobox', { name: 'مرتب‌سازی بر اساس' })
  await sort.press('Enter')
  await expect(page.getByRole('option', { name: 'ترتیب پیش‌فرض' })).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(page.getByRole('option', { name: 'عنوان، صعودی' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(sort).toContainText('عنوان، صعودی')
  await expect(page.locator('.project-task-list .task-title')).toHaveText(['آغاز', 'پایان', 'گزارش'])
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await expectBoundedDocument(page)
})

test('Kanban uses per-lane defaults and translates moves through filtered ranks', async ({ page }) => {
  const work = sortableWork([
    { id: 'todo-a', title: 'Todo A', priority: 'high' },
    { id: 'todo-b', title: 'Todo B', priority: 'high' },
    { id: 'progress-a', title: 'Progress A', priority: 'high', status: 'progress' },
    { id: 'hidden', title: 'Progress hidden', status: 'progress' },
    { id: 'progress-b', title: 'Progress B', priority: 'high', status: 'progress' },
    { id: 'blocked-a', title: 'Blocked A', priority: 'high', status: 'blocked' },
    { id: 'blocked-b', title: 'Blocked B', priority: 'high', status: 'blocked' },
    { id: 'done-a', title: 'Done A', status: 'done' },
    { id: 'done-b', title: 'Done B', status: 'done' },
  ])
  await stubWorkspace(page, work)
  const moves: { status: Task['status']; before_id?: string; version: number }[] = []
  let conflict = false
  await page.route('**/api/v1' + projectAPI + '/tasks/*/move', async route => {
    const body = route.request().postDataJSON() as typeof moves[number]
    moves.push(body)
    if (conflict) return route.fulfill({ status: 409, json: { code: 'boardConflict' } })
    const task = work.tasks.find(item => route.request().url().endsWith('/' + item.id + '/move'))!
    const column = work.tasks.filter(item => item.status === body.status && item !== task)
      .sort((a, b) => a.rank - b.rank)
    const index = body.before_id ? column.findIndex(item => item.id === body.before_id) : column.length
    expect(index).toBeGreaterThanOrEqual(0)
    column.splice(index, 0, task)
    column.forEach((item, position) => { item.rank = position + 1 })
    task.status = body.status
    task.version++
    return route.fulfill({ json: task })
  })
  await page.goto(projectPath)
  const lanes = page.locator('.board-column')
  const cards = (index: number) => lanes.nth(index).locator('.task-title')
  await expect(cards(0)).toHaveText(['Todo A', 'Todo B'])
  await expect(cards(1)).toHaveText(['Progress B', 'Progress hidden', 'Progress A'])
  await expect(cards(2)).toHaveText(['Blocked B', 'Blocked A'])
  await expect(cards(3)).toHaveText(['Done B', 'Done A'])
  await chooseSort(page, 'Kanban card order', 'Ascending in every lane')
  await expect(cards(1)).toHaveText(['Progress A', 'Progress hidden', 'Progress B'])
  await expect(cards(2)).toHaveText(['Blocked A', 'Blocked B'])
  await expect(cards(3)).toHaveText(['Done A', 'Done B'])
  await chooseSort(page, 'Kanban card order', 'Descending in every lane')
  await expect(cards(0)).toHaveText(['Todo B', 'Todo A'])
  await chooseSort(page, 'Kanban card order', 'Default by status')
  await expect(cards(0)).toHaveText(['Todo A', 'Todo B'])
  expect(moves).toHaveLength(0)

  await chooseSort(page, 'Filter by priority', 'High')
  const card = (title: string) => page.locator('.task-card').filter({ has: page.getByRole('button', { name: title, exact: true }) })
  await card('Todo B').dragTo(card('Progress A'))
  await expect(cards(1)).toHaveText(['Progress B', 'Todo B', 'Progress A'])
  expect(moves.at(-1)).toEqual({ status: 'progress', before_id: 'hidden', version: 1 })

  const menu = card('Todo B').getByRole('button', { name: /Move.*Todo B/ })
  await menu.press('Enter')
  await page.getByRole('menuitem', { name: 'Move up' }).press('Enter')
  await expect(cards(1)).toHaveText(['Todo B', 'Progress B', 'Progress A'])
  expect(moves.at(-1)).toEqual({ status: 'progress', version: 2 })

  conflict = true
  await menu.press('Enter')
  await page.getByRole('menuitem', { name: 'Move down' }).press('Enter')
  await expect(page.getByRole('alert')).toContainText('destination changed')
  await expect(cards(1)).toHaveText(['Todo B', 'Progress B', 'Progress A'])
  conflict = false

  await card('Todo B').dragTo(lanes.nth(3).locator('.board-cards'))
  await expect(cards(3)).toHaveText(['Todo B'])
  expect(moves.at(-1)).toEqual({ status: 'done', before_id: 'done-a', version: 3 })
  await chooseSort(page, 'Filter by priority', 'All priorities')
  await expect(cards(3)).toHaveText(['Done B', 'Done A', 'Todo B'])

  await card('Todo B').dragTo(card('Todo A'))
  await expect(cards(0)).toHaveText(['Todo B', 'Todo A'])
  expect(moves.at(-1)).toEqual({ status: 'todo', before_id: 'todo-a', version: 4 })
  await menu.press('Enter')
  await page.getByRole('menuitem', { name: 'Move down' }).press('Enter')
  await expect(cards(0)).toHaveText(['Todo A', 'Todo B'])
  expect(moves.at(-1)).toEqual({ status: 'todo', version: 5 })
})

test('archived projects can change board direction without enabling moves', async ({ page }) => {
  await stubWorkspace(page, sortableWork([
    { id: 'a', title: 'Task A', created_at: '2026-12-21T12:00:00Z' }, { id: 'b', title: 'Task B' },
  ]), true)
  await page.goto(projectPath)
  await chooseSort(page, 'Kanban card order', 'Descending in every lane')
  await expect(page.locator('.board-grid .task-title')).toHaveText(['Task B', 'Task A'])
  await page.getByRole('button', { name: 'Sort To do cards' }).click()
  await page.getByRole('menuitemradio', { name: 'Created date · Newest first' }).click()
  await expect(page.locator('.board-grid .task-title')).toHaveText(['Task A', 'Task B'])
  await expect(page.locator('.task-card[draggable="true"]')).toHaveCount(0)
  await expect(page.getByRole('button', { name: /Move.*Task [AB]/ })).toHaveCount(0)
})

test('Kanban date sorting stays within each column and keeps rank-based moves separate', async ({ page }) => {
  const work = sortableWork([
    { id: 'new', title: 'New', created_at: '2026-12-22T05:00:00.123456Z', finish_date: '2026-12-30', priority: 'high' },
    { id: 'unknown', title: 'Unknown', created_at: null, priority: 'high' },
    { id: 'old', title: 'Old', created_at: '2026-12-22T08:30:00.123455+03:30', finish_date: '2026-12-29' },
    { id: 'tied', title: 'Tied', created_at: '2026-12-22T05:00:00.123456Z' },
    { id: 'done-new', title: 'Done new', status: 'done', completed_at: '2026-12-25T10:00:00Z' },
    { id: 'done-old', title: 'Done old', status: 'done', completed_at: '2026-12-23T10:00:00Z' },
  ])
  await stubWorkspace(page, work)
  const moves: { status: string; before_id?: string; version: number }[] = []
  await page.route('**/api/v1' + projectAPI + '/tasks/*/move', async route => {
    const body = route.request().postDataJSON() as typeof moves[number]
    moves.push(body)
    const task = work.tasks.find(item => route.request().url().endsWith('/' + item.id + '/move'))!
    Object.assign(task, { status: body.status, completed_at: '2026-12-26T10:00:00Z', version: task.version + 1 })
    await route.fulfill({ json: task })
  })
  await page.goto(projectPath)
  const sort = (name: string) => page.getByRole('button', { name: new RegExp('^Sort ' + name + ' cards') })
  const lane = (name: string) => page.getByRole('region', { name, exact: true })
  const titles = (name: string) => lane(name).locator('.task-title')
  const option = (name: string) => page.getByRole('menuitemradio', { name, exact: true })
  const select = async (name: string, order: string) => {
    await sort(name).click()
    await option(order).click()
  }

  await sort('To do').press('Enter')
  await expect(option('Board order')).toHaveAttribute('aria-checked', 'true')
  await expect(option('Completion date · Oldest first')).toHaveCount(0)
  await page.keyboard.press('ArrowDown')
  await expect(option('Created date · Oldest first')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(sort('To do')).toBeFocused()
  await expect(titles('To do')).toHaveText(['Old', 'New', 'Tied', 'Unknown'])
  await expect(titles('Done')).toHaveText(['Done old', 'Done new'])
  await select('To do', 'Created date · Newest first')
  await expect(titles('To do')).toHaveText(['New', 'Tied', 'Old', 'Unknown'])
  await select('To do', 'Due date · Oldest first')
  await expect(titles('To do')).toHaveText(['Old', 'New', 'Unknown', 'Tied'])
  await select('To do', 'Due date · Newest first')
  await expect(titles('To do')).toHaveText(['New', 'Old', 'Unknown', 'Tied'])
  await select('Done', 'Completion date · Oldest first')
  await expect(titles('Done')).toHaveText(['Done old', 'Done new'])
  await select('Done', 'Completion date · Newest first')
  await expect(titles('Done')).toHaveText(['Done new', 'Done old'])
  await chooseSort(page, 'Filter by priority', 'High')
  await expect(titles('To do')).toHaveText(['New', 'Unknown'])
  await chooseSort(page, 'Filter by priority', 'All priorities')
  await page.getByRole('tab', { name: 'List', exact: true }).click()
  await page.getByRole('tab', { name: 'Kanban', exact: true }).click()
  await expect(titles('To do')).toHaveText(['New', 'Old', 'Unknown', 'Tied'])
  await expect(titles('Done')).toHaveText(['Done new', 'Done old'])

  const card = (title: string) => page.locator('.task-card').filter({ has: page.getByRole('button', { name: title, exact: true }) })
  await card('New').getByRole('button', { name: /Move.*New/ }).click()
  await expect(page.getByRole('menuitem', { name: 'Move down' })).toHaveCount(0)
  await page.keyboard.press('Escape')
  expect(moves).toHaveLength(0)
  await card('New').dragTo(card('Done old'))
  await expect(titles('Done')).toHaveText(['New', 'Done new', 'Done old'])
  expect(moves).toEqual([{ status: 'done', version: 1 }])
  await expect(card('New').locator('time[datetime="2026-12-26T10:00:00Z"]')).toBeVisible()
  await select('To do', 'Board order')
  await expect(titles('To do')).toHaveText(['Unknown', 'Old', 'Tied'])
})

test.describe('Task timestamps on narrow Kanban cards', () => {
  test.use({ timezoneId: 'Asia/Tehran', viewport: { width: 360, height: 800 } })

  for (const locale of ['en', 'fa'] as const) {
    test(`card and drawer share localized timestamps in ${locale}`, async ({ page, context, baseURL }) => {
      const fa = locale === 'fa'
      const finished = '2026-12-22T22:00:00Z'
      await context.addCookies([{ name: 'planee_locale', value: locale, url: baseURL! }])
      await stubWorkspace(page, sortableWork([
        { id: 'complete', title: 'Timestamp example', status: 'done', completed_at: finished, finish_date: '2026-12-23' },
        { id: 'legacy', title: 'Unknown dates', status: 'done', created_at: null, completed_at: null },
        { id: 'active', title: 'Active task' },
      ]))
      await page.goto(projectPath)
      const card = page.locator('.task-card').filter({ hasText: 'Timestamp example' })
      const metadata = card.locator('[data-slot="task-timestamps"]')
      const expected = new Intl.DateTimeFormat(fa ? 'fa-IR' : 'en-US', {
        timeZone: 'Asia/Tehran', timeZoneName: 'short', calendar: fa ? 'persian' : 'gregory',
        numberingSystem: fa ? 'arabext' : 'latn', year: 'numeric', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit',
      }).format(new Date(finished))
      const selector = `time[datetime="${finished}"]`
      await expect(metadata.locator(selector)).toHaveText(expected)
      await expect(card.locator('time[datetime="2026-12-23"]')).toHaveCount(1)
      await card.getByRole('button', { name: 'Timestamp example', exact: true }).click()
      const panel = page.getByRole('dialog').locator('[data-slot="task-timestamps"]')
      await expect(panel.locator(selector)).toHaveText(expected)
      await expect(panel.locator('time')).toHaveCount(2)
      await page.keyboard.press('Escape')
      const unknown = page.locator('.task-card').filter({ hasText: 'Unknown dates' })
      await expect(unknown.locator('dd')).toHaveText(Array(2).fill(fa ? 'زمان در دسترس نیست' : 'Time unavailable'))
      const active = page.locator('.task-card').filter({ hasText: 'Active task' })
      await expect(active.locator('dt')).toHaveCount(1)
      await active.getByRole('button', { name: 'Active task', exact: true }).click()
      await expect(panel).toContainText(fa ? 'هنوز انجام نشده' : 'Not done yet')
      await expectBoundedDocument(page)
    })
  }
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
