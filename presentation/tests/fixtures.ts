import { test as base, expect, type Page } from '@playwright/test';

/** Fails a test on script errors and blocked resources, not on expected 4xx answers. */
export const test = base.extend<{ pageErrors: string[] }>({
  pageErrors: [async ({ page }, use) => {
    const errors: string[] = [];
    page.on('pageerror', (error) => errors.push(error.message));
    page.on('console', (message) => {
      if (message.type() === 'error' && !message.text().startsWith('Failed to load resource')) errors.push(message.text());
    });
    await use(errors);
    expect(errors, 'errors in the browser console').toEqual([]);
  }, { auto: true }],
});

export { expect };

export const openSlide = async (page: Page, id: string) => {
  await page.goto(`/#${id}`);
  await expect(page.getByText('ActionFlow is ready')).toBeVisible();
};

/** The outcome under the buttons. */
export const result = (page: Page) => page.locator('section').getByRole('status');

export const press = async (page: Page, name: string) => {
  await page.getByRole('button', { name, exact: true }).click();
};

/** Opens one part of the shown call in the technical view. */
export const readCall = async (page: Page, part: 'Request' | 'Response' | 'SQL') => {
  await press(page, part);
  return page.locator('pre');
};
