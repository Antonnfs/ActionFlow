import { expect, openSlide, press, readCall, result, test } from './fixtures';

test('an action is saved, and one without a meeting is refused', async ({ page }) => {
  await openSlide(page, 'create-action');
  await press(page, 'Send to ActionFlow');
  await expect(result(page)).toContainText('Saved');
  await expect(result(page)).toContainText('1 action saved for this meeting');

  await press(page, 'Send without a meeting');
  await expect(result(page)).toContainText('Not accepted');
  await page.keyboard.press('t');
  await expect(await readCall(page, 'Response')).toContainText('HTTP 422');
  await expect(await readCall(page, 'SQL')).toContainText('No SQL ran');
});

test('a retry returns the same action without a duplicate', async ({ page }) => {
  await openSlide(page, 'safe-retry');
  await press(page, 'Send to ActionFlow');
  await expect(result(page)).toContainText('No answer arrived');
  await press(page, 'Send it again');
  await expect(result(page)).toContainText('Already saved, no duplicate');
  await expect(result(page)).toContainText('Saved for this meeting: 1.');
  await press(page, 'Change it and resend');
  await expect(result(page)).toContainText('Refused');
  await expect(result(page)).toContainText('Saved for this meeting: 1.');
});

test('one of two parallel edits wins, and the other is kept after a reload', async ({ page }) => {
  await openSlide(page, 'concurrent-edit');
  await press(page, 'Save both at once');
  await expect(result(page)).toContainText('was first');
  await expect(page.getByText('Asked to reload')).toHaveCount(1);
  await page.getByRole('button', { name: /reloads$/ }).click();
  await expect(result(page)).toContainText('Both changes are kept');
  await expect(result(page)).toContainText('Version 3');
});

test('status rules allow a move forward and refuse a move back', async ({ page }) => {
  await openSlide(page, 'status-rules');
  await press(page, 'Move to Done');
  await expect(result(page)).toContainText('Now “Done”');
  await press(page, 'Move to In progress');
  await expect(result(page)).toContainText('Move refused');
  await expect(page.getByRole('button', { name: 'Move to Done' })).toHaveAttribute('aria-current', 'step');
});

test('only the owning company finds the action', async ({ page }) => {
  await openSlide(page, 'company-access');
  await press(page, 'Open as: Company A');
  await expect(result(page)).toContainText('Company A sees its action');
  await press(page, 'Open as: Company B');
  await expect(result(page)).toContainText('Company B finds nothing');
  await press(page, 'Open as: No company');
  await expect(result(page)).toContainText('Not let in');
});

test('the history keeps four of five changes after the action is deleted', async ({ page }) => {
  await openSlide(page, 'change-history');
  await press(page, 'Run its whole life');
  await expect(result(page)).toContainText('4 changes recorded');
  await expect(page.locator('section ol li')).toHaveText([
    'Createdversion 1', 'Changedstatus, version 2', 'Changedstatus, version 3', 'Deletedversion 3',
  ]);

  await press(page, 'Show the numbers');
  await expect(result(page)).toContainText('The service watches itself');
  // Five requests were just sent, so a parser that misses routes would show fewer.
  const handled = page.locator('dl div', { hasText: 'Requests handled' }).locator('dd');
  expect(Number(await handled.textContent())).toBeGreaterThanOrEqual(5);
});

test('free exploring passes wrong input on to the service', async ({ page }) => {
  await openSlide(page, 'free-explore');
  await press(page, 'Send request');
  await expect(result(page)).toContainText('Created');

  await press(page, 'Change');
  await page.getByLabel('Version').fill('7');
  await press(page, 'Send request');
  await expect(result(page)).toContainText('HTTP 412');

  await page.getByLabel('Content (JSON)').fill('{"status": tomorrow}');
  await press(page, 'Send request');
  await expect(result(page)).toContainText('HTTP 400');

  await press(page, 'Delete');
  await press(page, 'Send request');
  await expect(result(page)).toContainText('HTTP 204');
});

test('leaving a slide while a packet travels leaves the next map clean', async ({ page }) => {
  await openSlide(page, 'safe-retry');
  await press(page, 'Send to ActionFlow');
  await expect(page.getByText('ActionFlow takes the action in')).toBeVisible();
  await page.keyboard.press('ArrowRight');
  await page.waitForTimeout(4000);
  await expect(page.getByText('Each step is explained here')).toBeVisible();
  await expect(result(page)).toContainText('Each click creates a fresh action');
});

test('a stopped service is explained instead of breaking the slide', async ({ page }) => {
  await openSlide(page, 'create-action');
  const down = { status: 502, contentType: 'text/html', body: 'Bad Gateway' };
  await page.route('**/v1/**', (route) => route.fulfill(down));
  await page.route('**/health/**', (route) => route.fulfill(down));
  await press(page, 'Send to ActionFlow');
  await expect(result(page)).toContainText('ActionFlow did not answer');
  await expect(page.getByText('ActionFlow is not running')).toBeVisible();
});
