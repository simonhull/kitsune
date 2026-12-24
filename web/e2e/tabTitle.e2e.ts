import { expect, fixtures, test } from './fixture';

/** The browser tab names the song while it plays, and the page the rest of the time. */

test('the tab names the playing song and its artist, and the page once paused', async ({
	page
}) => {
	await page.goto(fixtures('/'));
	await expect(page).toHaveTitle('Kitsune');

	await page
		.getByRole('region', { name: 'Start' })
		.getByRole('button', { name: 'Play Glasshouse' })
		.click();
	const island = page.locator('aside[aria-label="Player"]');
	await expect(island.getByRole('button', { name: 'Pause', exact: true })).toBeVisible();
	const song = ((await island.locator('.song').textContent()) ?? '').trim();
	expect(song).not.toBe('');
	await expect(page).toHaveTitle(`${song} · Low Tide Choir`);

	await island.getByRole('button', { name: 'Pause', exact: true }).click();
	await expect(page).toHaveTitle('Kitsune');

	await island.getByRole('button', { name: 'Play', exact: true }).click();
	await expect(page).toHaveTitle(`${song} · Low Tide Choir`);

	// Moving about while it plays keeps the song; pausing shows the page it moved to.
	await page.locator('nav a[href="/artists"]').first().click();
	await expect(page).toHaveURL(/\/artists$/);
	await expect(page.getByRole('heading', { name: 'Artists', level: 1 })).toBeVisible();
	await expect(page).toHaveTitle(`${song} · Low Tide Choir`);

	await island.getByRole('button', { name: 'Pause', exact: true }).click();
	await expect(page).toHaveTitle('Artists · Kitsune');
});

test('each page gives its own title with nothing playing', async ({ page }) => {
	await page.goto(fixtures('/album/glasshouse-66'));
	await expect(page).toHaveTitle('Glasshouse · Kitsune');
	await page.goto(fixtures('/search'));
	await expect(page).toHaveTitle('Search · Kitsune');
});
