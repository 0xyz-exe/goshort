import { test, expect } from '@playwright/test';
import { mkdir } from 'node:fs/promises';

const output = 'docs/screenshots';

test('capture verified homepage, theme, link-management and shortened-link screenshots', async ({ page }) => {
  await mkdir(output, { recursive: true });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/');
  await expect(page.getByRole('heading', { name: /shorten links/i })).toBeVisible();
  await page.screenshot({ path: `${output}/homepage-desktop.png`, fullPage: true });
  await page.screenshot({ path: `${output}/preview.png`, fullPage: true });
  await page.getByRole('button',{name:'Switch to light theme'}).click();
  await page.screenshot({ path: `${output}/homepage-light.png`, fullPage: true });
  await page.getByRole('button',{name:'Switch to dark theme'}).click();

  const alias=`demo-${Date.now().toString().slice(-8)}`;
  await page.getByLabel('Your long URL').fill('https://example.com/goshort-demo');
  await page.getByLabel(/Custom alias/).fill(alias);
  await page.getByRole('button', { name: /shorten url/i }).click();
  await expect(page.locator('.short-url')).toBeVisible();
  await page.locator('.management-note').evaluate(el=>el.textContent='Management token redacted for screenshot.');
  await page.screenshot({ path: `${output}/shorten-result.png`, fullPage: true });
  await page.getByRole('button',{name:'Manage this link'}).click();
  await expect(page.getByRole('dialog')).toContainText('Redirect requests: 0');
  await page.screenshot({ path: `${output}/link-management.png`, fullPage: true });
  await page.getByRole('dialog').getByRole('button',{name:'Close'}).click();
  await page.getByRole('button',{name:'Clear form'}).click();
  await page.getByLabel('Your long URL').fill('https://example.com/demo-analytics');
  await page.getByLabel(/Custom alias/).fill(`analytics-${Date.now().toString().slice(-7)}`);
  await page.getByRole('button',{name:/shorten url/i}).click();
  await page.getByRole('button',{name:'Manage this link'}).click();
  await expect(page.getByRole('dialog')).toContainText('Redirect requests: 0');
  await page.locator('.management-note').evaluate(el=>el.textContent='Management token redacted for screenshot.');
  await page.screenshot({ path: `${output}/analytics.png`, fullPage: true });

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/');
  await expect(page.getByRole('heading', { name: /shorten links/i })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBeTruthy();
  await page.screenshot({ path: `${output}/homepage-mobile.png`, fullPage: true });
});
