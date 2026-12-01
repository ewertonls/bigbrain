// Drive the live viewer and discard one real HTTP acknowledgement after the write.
const assert = require('node:assert/strict')
const {readFileSync} = require('node:fs')
const {chromium} = require('playwright')

async function verify(fixture) {
  const browser = await chromium.launch({executablePath: process.env.CHROMIUM_EXECUTABLE, headless: true})
  try {
    const page = await browser.newPage()
    page.setDefaultTimeout(7000)
    const errors = [], requests = []
    page.on('pageerror', err => errors.push(err.message))
    const statusResponse = () => page.waitForResponse(r => r.url().endsWith('/api/status'))
    const beforeOpen = statusResponse()
    await page.goto(fixture.address)
    const initial = (await (await beforeOpen).json()).result
    assert.equal(initial.learning_review_writable,true)
    assert.equal(initial.daemon.state,'stopped')
    assert.ok(!initial.daemon.database_id)
    const button = name => page.getByRole('button', {name, exact: true})
    const press = async name => {
      await button(name).first().focus()
      await page.keyboard.press('Enter')
    }
    const candidate = page.locator('article').filter({has:button('Inspect candidate ' + fixture.proposal)})
    await press('Learning')
    await page.getByRole('button', {name:/release-train/}).press('Enter')
    const [afterRead] = await Promise.all([
      statusResponse(),
      candidate.getByRole('button', {name:'Review candidate', exact:true}).press('Enter')
    ])
    const live = (await afterRead.json()).result
    assert.equal(live.binding.scope,initial.binding.scope)
    assert.equal(live.binding.session_id,initial.binding.session_id)
    assert.equal(live.learning_review_writable,true)
    assert.ok(live.daemon.database_id)
    await page.getByRole('heading', {name:'Intervening head · revision 2'}).waitFor()
    assert.equal(await page.getByLabel('Review decision').inputValue(), '')
    await page.getByLabel('Review decision').selectOption('revise')
    await page.getByLabel('Reviewer', {exact:true}).fill(fixture.review.reviewer)
    await page.getByLabel('Policy version').fill(fixture.review.policy_version)
    await press('Add to review queue')
    await press('Back to Candidate review')
    await press('Back to Experience timeline')
    await press('Inspect revision 2 · ' + fixture.family)
    await press('Compare revisions')
    await page.getByLabel('Compare with revision').fill('1')
    await press('Compare')
    await page.getByText('Revision 1', {exact:true}).first().waitFor()
    await press('Back to Knowledge revision')
    await press('Preview publication')
    const editor = page.getByLabel('Public fields JSON'), fields = fixture.fields
    await editor.fill(JSON.stringify(fields))
    await press('Preview exact public fields')
    const checklist = page.getByRole('checkbox', {name:/^Approve /})
    await checklist.first().waitFor()
    assert.equal(await checklist.count(), Object.keys(fields).length)
    assert.equal(await button('Add publication to review queue').isDisabled(),true)
    await checklist.first().check()
    await editor.fill(JSON.stringify({...fields, statement:fields.statement + ' (reviewed)'}))
    assert.equal(await checklist.count(),0)
    await press('Preview exact public fields')
    for (const name of Object.keys(fields)) await page.getByRole('checkbox', {name:'Approve ' + name,exact:true}).check()
    await press('Add publication to review queue')
    await page.route('**/api/review_batch', async route => {
      const req = route.request()
      requests.push(req.postData())
      // Run the native handler before substituting a lost connection.
      const response = await route.fetch()
      assert.equal(response.ok(),true)
      if (requests.length === 1) await route.abort('connectionreset')
      else await route.fulfill({response})
    })
    await press('Submit selected reviews')
    await page.getByText(/Acknowledgement unavailable/).first().waitFor()
    await press('Submit selected reviews')
    await page.getByText(/STALE_REVISION/).first().waitFor()
    await page.getByText(/^Replayed · /).first().waitFor()
    assert.match(await page.locator(':focus').innerText(),/require attention/)
    assert.equal(requests.length,2)
    assert.equal(requests[0],requests[1])
    assert.equal(JSON.parse(requests[0]).database_id,live.daemon.database_id)
    await press('Refresh review')
    await page.getByRole('heading',{name:'Intervening head · revision 2'}).waitFor()
    assert.equal(await page.getByLabel('Reviewer',{exact:true}).inputValue(),fixture.review.reviewer)
    assert.equal(await page.getByLabel('Review decision').inputValue(),'revise')
    assert.deepEqual(errors,[])
    // A completed queue item must allow a subsequent decision against its receipt.
    const next = await browser.newPage()
    next.setDefaultTimeout(7000)
    await next.goto(fixture.address)
    const nextButton = name => next.getByRole('button', {name, exact:true}).first()
    await nextButton('Learning').press('Enter')
    await next.getByRole('button', {name:/release-train/}).press('Enter')
    await next.locator('article').filter({has:nextButton('Inspect candidate ' + fixture.followup)})
      .getByRole('button', {name:'Review candidate',exact:true}).press('Enter')
    for (const decision of ['dispute','narrow']) {
      if (decision === 'narrow') await nextButton('Refresh review').press('Enter')
      await next.getByLabel('Review decision').selectOption(decision)
      await next.getByLabel('Reviewer', {exact:true}).fill(fixture.review.reviewer)
      await next.getByLabel('Policy version').fill(fixture.review.policy_version)
      await next.getByLabel('Review rationale').fill('Check the scope of the original trial.')
      await nextButton('Add to review queue').press('Enter')
      const [response] = await Promise.all([
        next.waitForResponse(r => r.url().endsWith('/api/review_batch')),
        nextButton('Submit selected reviews').press('Enter')
      ])
      const outcome = (await response.json()).result.items[0]
      assert.ok(outcome.result?.id,JSON.stringify(outcome))
      await next.getByText(/^Recorded · /).first().waitFor()
      if (decision === 'dispute') {
        const remove = nextButton('Remove from queue')
        if (await remove.isVisible()) await remove.press('Enter')
        await nextButton('Back to Candidate review').press('Enter')
      }
    }
    console.log('Chromium compared exact revisions and retained the reviewed inputs, focus and both item results across a lost acknowledgement.')
  } finally { await browser.close() }
}
verify(JSON.parse(readFileSync(0,'utf8'))).catch(err => { console.error(err); process.exitCode = 1 })
