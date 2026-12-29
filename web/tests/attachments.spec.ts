import { readFile } from 'node:fs/promises'
import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'

const ownerLink = process.env.PLANEE_TEST_ATTACHMENTS_LINK
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64')

test('attach, open, download and delete task files', async ({ page, context }, info) => {
  test.skip(!ownerLink, 'Set PLANEE_TEST_ATTACHMENTS_LINK to a fresh development bootstrap invitation.')
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  await page.goto(ownerLink!)
  await page.getByLabel('Your name').fill('Fay Files')
  await page.getByLabel('Create a password').fill('planee attachments browser test 2026!')
  await page.getByRole('button', { name: 'Accept invitation' }).click()
  await expect(page).toHaveURL(/\/w\//)
  await page.getByRole('button', { name: 'New project' }).click()
  await page.getByLabel('Project name').fill('Files')
  await page.getByRole('button', { name: 'Create project' }).click()
  await page.getByRole('button', { name: 'New task', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Attachments' })).toHaveCount(0)
  await page.getByLabel('Title', { exact: true }).fill('Collect files')
  await page.getByRole('button', { name: 'Create task' }).click()
  await page.getByRole('button', { name: 'Collect files', exact: true }).click()

  const section = page.getByRole('region', { name: 'Attachments' })
  const files = section.getByRole('listitem')
  const html = '<!doctype html><title>Report</title><script>document.title = "ran"</script>'
  const markdown = '# Release notes\n\n<script>document.title = "ran"</script>\n\n| Step | Owner |\n|---|---|\n| Ship | Fay |\n'
  await page.getByLabel('Title', { exact: true }).fill('Unsaved title')
  const chooser = page.waitForEvent('filechooser')
  await section.getByRole('button', { name: 'Add files' }).click()
  await (await chooser).setFiles([
    { name: 'طرح.png', mimeType: 'image/png', buffer: png },
    { name: 'notes.md', mimeType: 'text/markdown', buffer: Buffer.from(markdown) },
    { name: 'report.html', mimeType: 'text/html', buffer: Buffer.from(html) },
    { name: 'drawing.svg', mimeType: 'image/svg+xml', buffer: Buffer.from('<svg/>') },
    { name: 'fake.png', mimeType: 'image/png', buffer: Buffer.from(html) },
    { name: 'large.pdf', mimeType: 'application/pdf', buffer: Buffer.concat([Buffer.from('%PDF-1.7'), Buffer.alloc(10 * 1024 * 1024)]) },
  ])
  await expect(section.getByRole('alert')).toContainText('large.pdf: Attach files up to 10 MB')
  await expect(section.getByRole('alert')).toContainText('drawing.svg: Attach a PNG')
  await expect(section.getByRole('alert')).toContainText('fake.png: The content of this file does not match')
  await expect(files).toHaveCount(3)
  await expect(page.getByLabel('Title', { exact: true })).toHaveValue('Unsaved title')
  await expect(page.getByText('Attached notes.md')).toBeVisible()
  await expect.poll(() => section.locator('img').evaluate((image: HTMLImageElement) => image.naturalWidth)).toBe(1)

  await test.step('a file near the limit passes through the proxy', async () => {
    const transfer = await page.evaluateHandle(() => {
      const data = new DataTransfer()
      data.items.add(new File(['%PDF-1.7', new Uint8Array(10 * 1024 * 1024 - 8)], 'dropped.pdf'))
      return data
    })
    await section.dispatchEvent('drop', { dataTransfer: transfer })
    await expect(files).toHaveCount(4)
    await expect(files.filter({ hasText: 'dropped.pdf' })).toContainText('10 MB')
  })

  await test.step('Markdown opens as a page that cannot run scripts', async () => {
    const opened = context.waitForEvent('page')
    await section.getByRole('link', { name: 'notes.md (opens in a new tab)' }).click()
    const preview = await opened
    await expect(preview.getByRole('heading', { name: 'Release notes' })).toBeVisible()
    await expect(preview.getByRole('cell', { name: 'Fay' })).toBeVisible()
    await expect(preview).toHaveTitle('notes.md')
    expect(await preview.evaluate(() => self.origin)).toBe('null')
    await preview.close()
  })

  await test.step('HTML can only be downloaded', async () => {
    await expect(section.getByRole('link', { name: /report\.html \(opens/ })).toHaveCount(0)
    const started = page.waitForEvent('download')
    await section.getByRole('link', { name: 'Download report.html' }).click()
    const download = await started
    expect(download.suggestedFilename()).toBe('report.html')
    expect(await readFile(await download.path(), 'utf8')).toBe(html)
  })

  const audit = await new AxeBuilder({ page }).include('.task-sheet').analyze()
  expect(audit.violations).toEqual([])
  await section.scrollIntoViewIfNeeded()
  await page.screenshot({ path: info.outputPath('attachments-en.png') })

  await test.step('delete after confirming', async () => {
    await section.getByRole('button', { name: 'Delete notes.md' }).click()
    const dialog = page.getByRole('alertdialog')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(files).toHaveCount(4)
    await section.getByRole('button', { name: 'Delete notes.md' }).click()
    await dialog.getByRole('button', { name: 'Delete permanently' }).click()
    await expect(files).toHaveCount(3)
    await expect(section).toBeFocused()
    await expect(page.getByText('Deleted the attachment notes.md')).toBeVisible()
  })

  await test.step('Persian on a phone', async () => {
    await context.addCookies([{ name: 'planee_locale', value: 'fa', url: page.url() }])
    await page.setViewportSize({ width: 360, height: 740 })
    await page.reload()
    const persian = page.getByRole('region', { name: 'پیوست‌ها' })
    await expect(persian.getByRole('listitem')).toHaveCount(3)
    await expect(persian.getByRole('button', { name: 'افزودن فایل' })).toBeVisible()
    expect(await page.locator('.task-sheet').evaluate(sheet => sheet.scrollWidth <= sheet.clientWidth)).toBe(true)
    expect((await new AxeBuilder({ page }).include('.task-sheet').analyze()).violations).toEqual([])
    await persian.scrollIntoViewIfNeeded()
    await page.screenshot({ path: info.outputPath('attachments-fa.png') })
  })
  expect(errors).toEqual([])
})
