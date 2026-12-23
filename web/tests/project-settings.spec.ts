import { expect, test, type Page, type Route } from '@playwright/test'

const projectPath = '/w/workspace/projects/settings'
const projectAPI = '/api/v1/workspaces/workspace/projects/settings'
const work = { tasks: [], dependencies: [], milestones: [] }

async function stubProject(page: Page) {
  const user = { id: 'manager', name: 'Project Manager', email: 'manager@example.test' }
  const project = { id: 'settings', workspace_id: 'workspace', name: 'Original project', description: 'Original description', archived: false, role: 'manager', revision: 7 }
  const other = { ...project, id: 'other', name: 'Other project' }
  await page.route('**/api/v1/**', route => {
    const path = new URL(route.request().url()).pathname
    switch (path) {
      case '/api/v1/auth/me': return route.fulfill({ json: user })
      case '/api/v1/workspaces': return route.fulfill({ json: [{ id: 'workspace', name: 'Workspace', role: 'owner' }] })
      case '/api/v1/workspaces/workspace/projects': return route.fulfill({ json: [project, other] })
      case '/api/v1/workspaces/workspace/projects/other': return route.fulfill({ json: other })
      case projectAPI: return route.fulfill({ json: project })
      case projectAPI + '/revision': return route.fulfill({ json: { revision: project.revision } })
      case '/api/v1/notifications': return route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
      case '/api/v1/events': return route.fulfill({ contentType: 'text/event-stream', body: 'event: ready\ndata: {}\n\n' })
      default: return route.fulfill({ json: path.endsWith('/tasks') ? work : [] })
    }
  })
  return project
}

function problem(route: Route, status: number, code: string) {
  return route.fulfill({ status, contentType: 'application/problem+json', json: { status, code, title: code } })
}

test('settings keep drafts and recover from revision errors', async ({ page }) => {
  const project = await stubProject(page)
  let writes = 0
  await page.route('**' + projectAPI, route => {
    if (route.request().method() !== 'PATCH') return route.fallback()
    expect(route.request().headers()['if-match']).toBe(`"${project.revision}"`)
    writes++
    if (writes === 1) return problem(route, 422, 'projectRevisionRequired')
    if (writes === 2) {
      project.revision++
      return problem(route, 409, 'projectConflict')
    }
    if (writes === 3) {
      project.name = 'Changed in another tab'
      project.revision++
      return problem(route, 409, 'projectConflict')
    }
    Object.assign(project, route.request().postDataJSON(), { revision: project.revision + 1 })
    return route.fulfill({ json: project })
  })

  await page.goto(projectPath + '?view=people')
  const name = page.getByLabel('Project name', { exact: true })
  const description = page.getByLabel('Description', { exact: true })
  const save = page.getByRole('button', { name: 'Save settings' })
  await name.fill('My draft')
  await description.fill('My draft description')
  await save.click()
  await expect(page.getByText('The project revision could not be verified. Refresh the page and try again.')).toBeVisible()
  await expect(name).toHaveValue('My draft')
  await save.click()
  await expect(page.getByText('The project changed. Review your settings and try saving again.')).toBeVisible()
  await expect(description).toHaveValue('My draft description')
  await save.click()
  await expect(page.getByRole('heading', { name: 'Changed in another tab', exact: true })).toBeVisible()
  await expect(name).toHaveValue('My draft')
  await expect(save).toBeDisabled()
  await page.getByRole('button', { name: 'Load saved project settings' }).click()
  await expect(name).toHaveValue('Changed in another tab')
  await name.fill('Reviewed and saved')
  await save.click()
  await expect(page.getByRole('heading', { name: 'Reviewed and saved', exact: true })).toBeVisible()
  expect(writes).toBe(4)
})

test('settings ignore duplicate submissions and results from a project the user left', async ({ page }) => {
  const project = await stubProject(page)
  let release!: () => void
  const pending = new Promise<void>(resolve => { release = resolve })
  let writes = 0
  await page.route('**' + projectAPI, async route => {
    if (route.request().method() !== 'PATCH') return route.fallback()
    writes++
    await pending
    // The write may still complete on the server after the browser aborts it.
    Object.assign(project, route.request().postDataJSON(), { revision: project.revision + 1 })
    await route.fulfill({ json: project })
  })
  try {
    await page.goto(projectPath + '?view=people')
    const save = page.getByRole('button', { name: 'Save settings' })
    await page.getByLabel('Project name', { exact: true }).fill('Pending rename')
    const sent = page.waitForRequest(request => request.method() === 'PATCH' && request.url().endsWith(projectAPI))
    await save.click()
    await sent
    await expect(save).toBeDisabled()
    await save.evaluate(button => (button as HTMLButtonElement).form!.requestSubmit())
    const aborted = page.waitForEvent('requestfailed', request => request.method() === 'PATCH' && request.url().endsWith(projectAPI))
    await page.getByRole('link', { name: 'Other project', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'Other project', exact: true })).toBeVisible()
    await aborted
    release()
    await expect(page.getByRole('heading', { name: 'Other project', exact: true })).toBeVisible()
    expect(writes).toBe(1)
  } finally {
    release()
  }
})

test('an older background read cannot roll back saved settings', async ({ page }) => {
  const project = await stubProject(page)
  await page.route('**' + projectAPI, route => {
    if (route.request().method() !== 'PATCH') return route.fallback()
    expect(route.request().headers()['if-match']).toBe(`"${project.revision}"`)
    Object.assign(project, route.request().postDataJSON(), { revision: project.revision + 1 })
    return route.fulfill({ json: project })
  })
  await page.goto(projectPath + '?view=people')
  const name = page.getByLabel('Project name', { exact: true })
  const save = page.getByRole('button', { name: 'Save settings' })
  await name.fill('First save')
  await save.click()
  await expect(page.getByRole('heading', { name: 'First save', exact: true })).toBeVisible()

  let release!: () => void
  const pending = new Promise<void>(resolve => { release = resolve })
  await page.route('**' + projectAPI + '/tasks', async route => {
    await pending
    await route.fulfill({ json: work })
  }, { times: 1 })
  const refresh = page.waitForRequest(request => request.url().endsWith(projectAPI + '/tasks'))
  try {
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    const backgroundRequest = await refresh
    await name.fill('Second save')
    await save.click()
    await expect(page.getByRole('heading', { name: 'Second save', exact: true })).toBeVisible()
    release()
    const response = await backgroundRequest.response()
    expect(response?.ok()).toBe(true)
    await response?.finished()
    await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))))
    await expect(name).toHaveValue('Second save')
    await expect(page.getByRole('heading', { name: 'Second save', exact: true })).toBeVisible()
  } finally {
    release()
  }
})
