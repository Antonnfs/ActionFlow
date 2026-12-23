import { defineConfig, devices } from '@playwright/test';

// Runs against a live presentation; scripts/present-e2e.sh starts an isolated one.
export default defineConfig({
  testDir: './tests',
  // Animations are paced for people, so one click can take ten seconds.
  timeout: 90_000,
  expect: { timeout: 30_000 },
  // Each page load has its own random workspace, so tests cannot disturb each other.
  fullyParallel: true,
  workers: process.env.CI ? 2 : 4,
  // No retries: the talk has no second attempt either.
  retries: 0,
  forbidOnly: Boolean(process.env.CI),
  reporter: [['list']],
  use: {
    baseURL: process.env.PRESENT_BASE_URL ?? 'http://localhost:8082',
    viewport: { width: 1440, height: 810 },
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 810 } } }],
});
