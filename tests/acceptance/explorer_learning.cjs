// Optional browser proof against the running native viewer. No mock API routes.
const { chromium } = require('playwright')
const assert = require('node:assert/strict')
const { readFileSync } = require('node:fs')
const { execFileSync } = require('node:child_process')

async function verify() {
  const fixture = JSON.parse(readFileSync(0, 'utf8'))
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_EXECUTABLE, headless: true })
  try {
    const page = await browser.newPage()
    page.setDefaultTimeout(6000)
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    await page.goto(fixture.address)
    const button = name => page.getByRole('button', { name, exact: typeof name === 'string' })
    const press = async name => {
      const choice = button(name).first()
      await choice.focus()
      await page.keyboard.press('Enter')
    }
    const visible = text => page.getByText(text, { exact: true }).first().waitFor()
    const { training, target, receipt, historical, evidence } = fixture
    if (fixture.modelsOnly) {
      await page.getByRole('heading', { name: 'Settings' }).waitFor()
      assert.equal(await button('Learning').isVisible(), false)
      assert.deepEqual(errors, [])
      return
    }
    await press('Learning')
    await press(new RegExp(training.experience.task_id))
    await visible('Attempt result · failure')
    await visible('Attempt result · success')
    await visible(training.attempts[1].approach)
    await press(evidence.id)
    await visible(evidence.check_receipt.artifact_ref)
    await visible('present')
    await press('Back to Experience timeline')
    await visible(training.attempts[0].approach)
    assert.equal(await page.locator(':focus').innerText(), evidence.id)
    await press('Back to Experiences')
    await press(new RegExp(target.experience.task_id))
    await visible('Application result · success')
    const [binary, ...args] = fixture.correction
    const corrected = JSON.parse(execFileSync(binary, args, { encoding: 'utf8' })).result.id
    await press(/Application decision-applied/)
    await visible(corrected)
    await visible('Application result · partial')
    await visible('Application state · applied')
    await visible('Application result · success')
    await visible('unknown')
    const event = target.applications.find(e => e.state === 'applied')
    await visible(event.context_fingerprint)
    await press('Inspect revision 1 · ' + event.knowledge_id)
    await visible(historical.revision.approved_source)
    await visible('superseded')
    await press('Back to Stored application receipt')
    await press('Back to Experience timeline')
    await press('Preview briefing for this experience')
    await press('Generate preview')
    await visible(receipt.context_fingerprint)
    await visible(receipt.content_bytes + ' / 8192')
    await visible(receipt.items[0].statement)
    await visible(receipt.items[0].approved_source)
    await page.getByText('Exact briefing content').press('Enter')
    assert.equal(await page.locator('details[open] pre').innerText(), receipt.content)
    await press('Settings')
    await visible('Built-in defaults')
    const intent = page.getByRole('checkbox', { name: 'Brief on a structured BigBrain task prompt' })
    const result = page.getByRole('checkbox', { name: 'Prepare on a verified BigBrain result prompt' })
    assert.equal(await intent.count(), 0)
    assert.equal(await result.count(), 0)
    await visible('Waiting for UserPromptSubmit from this host')
    await press('Pause for this session')
    await visible('Saved session settings')
    await visible('Paused for this session')
    await visible('Authorized handoffs awaiting save')
    await press('Resume for this session')
    await visible('Waiting for UserPromptSubmit from this host')
    assert.deepEqual(errors, [])
    console.log('Chromium inspected both episodes and the exact briefing, then verified hook status, fallback and pause.')
  } finally {
    await browser.close()
  }
}

verify().catch(err => { console.error(err); process.exitCode = 1 })
