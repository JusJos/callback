// Walks through Callback in headless Chrome with a virtual passkey device and saves screenshots of every screen,
// phone and desktop. Fails on any console error (a CSP block shows up there too).
// node e2e/look.mjs <base url> <set-up code> <screenshot dir>
// The base must be http://localhost:… (passkeys need https or localhost), on a server seeded with `callback demo`.
import { chromium } from 'playwright-core'
import { mkdirSync } from 'node:fs'

const [base = 'http://localhost:8080', code = '', out = 'shots'] = process.argv.slice(2)
mkdirSync(out, { recursive: true })
const chrome = process.env.CHROME ?? 'C:/Program Files/Google/Chrome/Application/chrome.exe'
const browser = await chromium.launch({ executablePath: chrome, headless: true })
const problems = []

async function device(page) {
  const cdp = await page.context().newCDPSession(page)
  await cdp.send('WebAuthn.enable')
  await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
  })
}

function watch(page, name) {
  page.on('console', (m) => m.type() === 'error' && problems.push(`${name}: ${m.text()}`))
  page.on('pageerror', (e) => problems.push(`${name}: ${e.message}`))
}

// FULL=0 keeps each shot to the window (for the README: the tab bar then sits at the bottom, where you see it)
const shot = (page, name) => page.screenshot({ path: `${out}/${name}.png`, fullPage: process.env.FULL !== '0' })

// ---- phone: set up, then every tab
const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, locale: 'en-IN', timezoneId: 'Asia/Kolkata' })
const page = await ctx.newPage()
watch(page, 'phone')
await device(page)
await page.goto(base)
await page.getByLabel('Set-up code').waitFor()
await shot(page, '01-setup')
await page.getByLabel('Set-up code').fill('wrong-code')
await page.getByRole('button', { name: 'Make my passkey' }).click()
await page.getByRole('alert').waitFor()
problems.splice(0) // the 403 for the wrong code is expected
await page.getByLabel('Set-up code').fill(code)
await page.getByRole('button', { name: 'Make my passkey' }).click()
await page.locator('.wallet').waitFor()
await page.waitForTimeout(300)
await shot(page, '02-home')

// the road of mails, one opened, and one company picked
await page.locator('.snake .scard').first().waitFor()
await page.locator('.road-wrap').scrollIntoViewIfNeeded()
await page.waitForTimeout(300)
await page.screenshot({ path: `${out}/02b-timeline.png` })
await page.locator('.scard-main').first().click()
await page.locator('.mail-text').waitFor()
await page.waitForTimeout(500)
await page.screenshot({ path: `${out}/02c-mail.png` })
await page.getByRole('button', { name: 'Close' }).click()
await page.locator('.cchip').nth(1).click()
await page.locator('.company-roles .row').first().waitFor()
await page.waitForTimeout(300)
await page.locator('.cstrip').scrollIntoViewIfNeeded()
await page.screenshot({ path: `${out}/02d-company.png` })
await page.locator('.cchip').first().click()

await page.getByRole('button', { name: 'Companies' }).click()
await page.locator('.co').first().waitFor()
await page.waitForTimeout(300)
await shot(page, '03-companies')
await page.locator('.co').first().click()
await page.locator('.head h1').waitFor()
await shot(page, '04-company')
await page.locator('.rows .row').first().click()
await page.getByText('What happened').waitFor()
await shot(page, '05-application')

await page.getByRole('button', { name: /^Needs you/ }).click()
await page.locator('form.q').first().waitFor()
await shot(page, '06-needs-you')
await page.getByRole('button', { name: /^Left out/ }).click()
await page.getByRole('heading', { name: /Left out/ }).waitFor()
await shot(page, '06b-left-out')

await page.getByRole('button', { name: 'Stats' }).click()
await page.locator('.linechart').waitFor()
await page.waitForTimeout(300)
await shot(page, '07-stats')
const box = await page.locator('.linechart').boundingBox()
await page.mouse.move(box.x + box.width * 0.6, box.y + box.height / 2)
await page.locator('.tip').waitFor()
await page.screenshot({ path: `${out}/08-stats-tooltip.png` })

await page.locator('.fab').click()
const dlg = page.getByRole('dialog')
await dlg.waitFor()
await shot(page, '09-add')
await dlg.getByRole('combobox', { name: 'Company' }).fill('Made Up Co')
await dlg.getByRole('textbox', { name: 'Role' }).fill('Backend Engineer')
await dlg.getByRole('button', { name: 'Add application' }).click()
await page.getByText('What happened').waitFor()

await page.getByRole('button', { name: 'Settings' }).click()
await page.getByRole('button', { name: /Connect Gmail/ }).click()
await page.getByRole('button', { name: 'Copy script' }).waitFor()
await shot(page, '10-settings')

await page.goto(base + '/applications?status=interview')
await page.locator('.rows .row').first().waitFor()
await shot(page, '11-applications')

// ---- desktop: same session, wide
const wide = await browser.newContext({ viewport: { width: 1440, height: 900 }, locale: 'en-IN', timezoneId: 'Asia/Kolkata', storageState: await ctx.storageState() })
const dp = await wide.newPage()
watch(dp, 'desktop')
for (const [path, name, wait] of [
  ['/', 'd1-home', '.wallet'],
  ['/companies', 'd2-companies', '.co'],
  ['/stats', 'd3-stats', '.linechart'],
  ['/needs-you', 'd4-needs-you', 'form.q'],
]) {
  await dp.goto(base + path)
  await dp.locator(wait).first().waitFor()
  await dp.waitForTimeout(300)
  await shot(dp, name)
}

if (process.env.STATE) await ctx.storageState({ path: process.env.STATE }) // to look again without signing up again
await browser.close()
if (problems.length) {
  console.error('Problems:\n' + problems.join('\n'))
  process.exit(1)
}
console.log('All screens fine. Screenshots in', out)
