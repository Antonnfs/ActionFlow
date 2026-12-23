import { expect, press, test } from './fixtures';

test('the meeting story changes with the selected moment', async ({ page }) => {
  await page.goto('/#after-the-meeting');
  await press(page, 'A week later, without ActionFlow');
  await expect(page.getByText('By when?')).toBeVisible();
  await press(page, 'A week later, with ActionFlow');
  await expect(page.getByText('In progress')).toBeVisible();
});

test('gaps and next steps are explained on the map', async ({ page }) => {
  await page.goto('/#production-gaps');
  await press(page, 'Real login and permissions');
  await expect(page.getByText('Real login must come from your product')).toBeVisible();
  await page.keyboard.press('ArrowRight');
  await press(page, '1. Connect the PHP monolith');
  await expect(page.getByText('Your product tells ActionFlow who is asking')).toBeVisible();
});

test('an agreed decision survives leaving the slide, and New run clears it', async ({ page }) => {
  await page.goto('/#decisions');
  const agreed = page.getByRole('button', { name: 'Agreed: Are 30 and 90 days right?' });
  await agreed.click();
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('ArrowLeft');
  await expect(agreed).toHaveAttribute('aria-pressed', 'true');
  await press(page, 'New run');
  await expect(agreed).toHaveAttribute('aria-pressed', 'false');
});
