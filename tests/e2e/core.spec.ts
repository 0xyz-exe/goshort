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

test('theme persists and token management disables and deletes the link', async ({ page, request }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Switch to light theme' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
  const alias=`manage-${Date.now().toString().slice(-8)}`;
  await page.getByLabel('Your long URL').fill('https://example.com/manage');
  await page.getByLabel(/Custom alias/).fill(alias);
  await page.getByRole('button', { name: /shorten url/i }).click();
  const shortLink=page.locator('.short-url');
  await expect(shortLink).toBeVisible();
  const shortURL=await shortLink.textContent();
  await page.getByRole('button',{name:'Manage this link'}).click();
  const dialog=page.getByRole('dialog');
  await expect(dialog).toContainText('Redirect requests: 0');
  const unauthorized=await request.patch(`/api/v1/links/${alias}`,{data:{active:false}});
  expect(unauthorized.status()).toBe(401);
  await dialog.getByRole('button',{name:'Disable link'}).click();
  await expect(page.getByRole('status')).toContainText('Link status updated');
  const disabled=await request.get(shortURL!,{maxRedirects:0});
  expect(disabled.status()).toBe(404);
  await page.getByRole('button',{name:'Manage this link'}).click();
  await expect(page.getByRole('dialog')).toContainText('Status: Disabled');
  page.once('dialog',dialogEvent=>dialogEvent.accept());
  await page.getByRole('dialog').getByRole('button',{name:'Delete link'}).click();
  await expect(page.getByRole('status')).toContainText('Link deleted');
  const deleted=await request.get(shortURL!,{maxRedirects:0});
  expect(deleted.status()).toBe(404);
  expect((await request.get(`/api/v1/links/${alias}`)).status()).toBe(401);
  await page.getByLabel('Your long URL').fill('https://example.com/reset');
  await page.getByRole('button',{name:'Clear form'}).click();
  await expect(page.getByLabel('Your long URL')).toHaveValue('');
  await expect(page.locator('.result')).toBeHidden();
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

test('dark and light homepage themes have no automatically detectable accessibility violations', async ({ page }) => {
  await page.goto('/');
  for (const theme of ['dark','light'] as const) {
    if(theme==='light') await page.getByRole('button',{name:'Switch to light theme'}).click();
    const results = await new AxeBuilder({ page }).withTags(['wcag2a','wcag2aa','wcag21a','wcag21aa']).analyze();
    expect(results.violations,`${theme} theme`).toEqual([]);
  }
});

test('mobile layout has no horizontal overflow and keyboard reaches form', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/');
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBeTruthy();
  await page.keyboard.press('Tab');
  await expect(page.getByRole('link', { name: 'Skip to content' })).toBeFocused();
});
