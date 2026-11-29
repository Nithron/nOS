import { test, expect } from '@playwright/test'

// Sign-in against a real nosd (scripts/live-ui/run.sh runs this before the
// page walk). A refused session refresh used to make the web client wait on
// itself: opening the UI signed out, or a wrong password, spun forever.
// One wrong attempt only: nosd allows five per 15 minutes.

test.use({ video: 'off', trace: 'off' })

test('signed out, the UI shows the sign-in form', async ({ page }) => {
	await page.goto('/')
	await page.waitForURL((u) => u.pathname.startsWith('/login'), { timeout: 15_000 })
	await expect(page.locator('#username')).toBeVisible({ timeout: 10_000 })
})

test('a wrong password is refused with a message, not a spinner', async ({ page }) => {
	await page.goto('/login')
	await page.locator('#username').fill(process.env.NOS_USER ?? 'admin')
	await page.locator('#password').fill('not-the-password')
	await page.locator('button[type="submit"]').first().click()
	await expect(page.getByText('Invalid username or password').first()).toBeVisible({ timeout: 10_000 })
	await expect(page).toHaveURL(/\/login/)
	await expect(page.locator('button[type="submit"]').first()).toBeEnabled()
})
