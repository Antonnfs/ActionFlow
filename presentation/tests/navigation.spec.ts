import { expect, press, test } from './fixtures';

const titles = [
  'ActionFlow',
  'After the meeting, agreements can get lost',
  'ActionFlow keeps what a meeting agreed',
  'An agreed action becomes a saved one',
  'Sending twice still saves once',
  'Two people edit, nobody loses work',
  'A finished action stays finished',
  'One company cannot open another’s actions',
  'Every change leaves a trace',
  'What is still missing for real use',
  'Four steps into the product',
  'What we need from you',
  'Try any request yourself',
];

test('the arrow keys walk through every slide and back', async ({ page }) => {
  await page.goto('/');
  for (const [index, title] of titles.entries()) {
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(title);
    await expect(page.getByRole('button', { name: `${index + 1} of ${titles.length}:` })).toBeVisible();
    await page.keyboard.press('ArrowRight');
  }
  await page.keyboard.press('ArrowLeft');
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('What we need from you');
});

test('the slide list and a shared link open the right slide', async ({ page }) => {
  await page.goto('/#status-rules');
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('A finished action stays finished');
  await page.getByRole('button', { name: /^7 of 13/ }).click();
  await press(page, 'Decisions');
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('What we need from you');
  await expect(page).toHaveURL(/#decisions$/);
});

test('T switches the whole map between plain and technical', async ({ page }) => {
  await page.goto('/#system-map');
  await page.getByRole('button', { name: 'History, built in ActionFlow' }).click();
  await expect(page.getByText('Notes that something changed')).toBeVisible();
  await page.keyboard.press('t');
  await expect(page.getByText('Transactional outbox')).toBeVisible();
  await expect(page.getByText('outbox_events', { exact: true })).toBeVisible();
});
