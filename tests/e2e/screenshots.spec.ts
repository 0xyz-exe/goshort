import { test, expect } from '@playwright/test';
import { mkdir } from 'node:fs/promises';

const output = 'docs/screenshots';

test('capture verified homepage and shortened-link screenshots', async ({ page }) => {
  await mkdir(output, { recursive: true });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/');
  await expect(page.getByRole('heading', { name: /shorten links/i })).toBeVisible();
  await page.screenshot({ path: `${output}/homepage-desktop.png`, fullPage: true });
  await page.screenshot({ path: `${output}/preview.png`, fullPage: true });

  await page.getByLabel('Your long URL').fill('https://example.com/goshort-demo');
  await page.getByLabel(/Custom alias/).fill(`demo-${Date.now().toString().slice(-8)}`);
  await page.getByRole('button', { name: /shorten url/i }).click();
  await expect(page.locator('.short-url')).toBeVisible();
  await page.screenshot({ path: `${output}/shorten-result.png`, fullPage: true, mask: [page.locator('.management-note')] });

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/');
  await expect(page.getByRole('heading', { name: /shorten links/i })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBeTruthy();
  await page.screenshot({ path: `${output}/homepage-mobile.png`, fullPage: true });
});
