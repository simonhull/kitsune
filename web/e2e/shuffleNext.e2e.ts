import { expect, fixtures, test } from './fixture';

/**
 * Shuffle plays its first song at once and asks the server for the rest at the same time. A Next
 * pressed before the session's first page lands must not be lost: the song playing plays on, and
 * the next shuffled song follows as soon as the page is in.
 */
test('Next pressed before the shuffle session answers goes on once it does', async ({ page }) => {
	await page.goto(fixtures('/?shuffleMs=4000'));
	await page.getByRole('link', { name: 'Library', exact: true }).click();
	await expect(page.locator('[data-track]').first()).toBeVisible();
	await page.getByRole('button', { name: 'Shuffle the library' }).click();

	const island = page.locator('aside[aria-label="Player"]');
	const song = island.locator('.song');
	await expect(island.getByRole('button', { name: 'Pause' })).toBeVisible();
	// Landed: while it rises, a pointer aimed at a control ends up beside it.
	await expect(island).not.toHaveClass(/arrive/);
	const first = (await song.textContent()) ?? '';
	expect(first).not.toBe('');

	// Still waiting on the server: nothing is queued after the song playing.
	await island.getByRole('button', { name: 'Next' }).click();
	// The song playing never stops for it.
	await expect(island.getByRole('button', { name: 'Pause' })).toBeVisible({ timeout: 1000 });
	await expect(song).toHaveText(first, { timeout: 1000 });

	// The page lands, and the press goes on to the next shuffled song, playing.
	await expect(song).not.toHaveText(first, { timeout: 10_000 });
	await expect(island.getByRole('button', { name: 'Pause' })).toBeVisible();
});
