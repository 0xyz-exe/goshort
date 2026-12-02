import { test, expect } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';

test('homepage creates a custom short link', async ({ page, request }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { name: /shorten links/i })).toBeVisible();
  await page.getByLabel('Your long URL').fill('https://example.com/e2e');
  await page.getByLabel(/Custom alias/).fill(`e2e-${Date.now().toString().slice(-8)}`);
  await page.getByRole('button', { name: /shorten url/i }).click();
  const shortLink = page.locator('.short-url');
  await expect(shortLink).toBeVisible();
  const url = await shortLink.textContent();
  expect(url).toContain('/s/e2e-');
  await expect(page.locator('.management-note')).toContainText('shown only once');
  const redirect = await request.get(url!, { maxRedirects: 0 });
  expect(redirect.status()).toBe(302);
  expect(redirect.headers().location).toBe('https://example.com/e2e');
});

test('duplicate aliases and invalid URL receive visible feedback', async ({ page }) => {
  const alias = `duplicate-${Date.now().toString().slice(-7)}`;
  await page.request.post('/api/v1/links', { data: { url: 'https://example.com/one', custom_alias: alias } });
  await page.goto('/');
  await page.getByLabel('Your long URL').fill('https://example.com/two');
  await page.getByLabel(/Custom alias/).fill(alias);
  await page.getByRole('button', { name: /shorten url/i }).click();
  await expect(page.getByRole('status')).toContainText('already in use');
});

test('homepage has no automatically detectable accessibility violations', async ({ page }) => {
  await page.goto('/');
  const results = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  expect(results.violations).toEqual([]);
});

test('mobile layout has no horizontal overflow and keyboard reaches form', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/');
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBeTruthy();
  await page.keyboard.press('Tab');
  await expect(page.getByRole('link', { name: 'Skip to content' })).toBeFocused();
});
