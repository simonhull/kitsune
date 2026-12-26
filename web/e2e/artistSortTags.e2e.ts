import type { Page } from '@playwright/test';
import { expect, fixtures, landed, test } from './fixture.ts';

/** Presses a room in the nav and waits for it to be still. */
async function go(page: Page, room: 'library' | 'artists' | 'you', path: string): Promise<void> {
	await page.locator(`nav[aria-label="Main"] [data-room="${room}"]`).click();
	await page.waitForFunction((want) => location.pathname === want, path);
	await landed(page);
}

/** The Artists page's names, in the order shown. */
async function artistsShown(page: Page): Promise<string[]> {
	return page.locator('.artists ul li .who .name').allInnerTexts();
}

/** Jumps the Library to a letter and says which artist it put at the top. */
async function jumpTo(page: Page, letter: string): Promise<string | null> {
	await page
		.locator('nav[aria-label="Jump to a letter"] a', { hasText: new RegExp(`^${letter}$`, 'u') })
		.click();
	return page.evaluate(() => {
		const top = document.querySelector('.top')?.getBoundingClientRect().bottom ?? 0;
		const sections = [...document.querySelectorAll<HTMLElement>('.shell > main section.artist')];
		const at = sections
			.map((section) => ({ name: section.ariaLabel, box: section.getBoundingClientRect() }))
			.filter(({ box }) => box.bottom > top + 1)
			.sort((a, b) => a.box.top - b.box.top);
		return at.at(0)?.name ?? null;
	});
}

test('with sort tags off, a person whose sort tag puts them last name first files under their name as shown', async ({
	page
}) => {
	// Odile Marsh's tags say "Marsh, Odile": by her sort tag she is under M, before Mere Coast.
	await page.goto(fixtures('/artists'));
	await page.locator('nav[aria-label="Main"] [data-room="home"]').waitFor();
	await landed(page);
	const before = await artistsShown(page);
	expect(before.indexOf('Odile Marsh')).toBeLessThan(before.indexOf('Mere Coast'));

	await go(page, 'library', '/library');
	expect(await jumpTo(page, 'M')).toBe('Odile Marsh');

	await go(page, 'you', '/you');
	const sortTags = page.getByRole('checkbox', { name: /Sort artists by their sort tags/u });
	await expect(sortTags).toBeChecked();
	await sortTags.uncheck();
	await expect(sortTags).not.toBeChecked();

	await go(page, 'library', '/library');
	expect(await jumpTo(page, 'M')).toBe('Mere Coast');
	expect(await jumpTo(page, 'O')).toBe('Odile Marsh');
	// The heading above the list says the letter she is under now.
	await expect(page.locator('.frame-words')).toHaveText(/^O · /u);

	await go(page, 'artists', '/artists');
	const after = await artistsShown(page);
	expect(after.indexOf('Odile Marsh')).toBeGreaterThan(after.indexOf('Nadia Brandt'));
	expect(after.indexOf('The Halden Set')).toBeLessThan(after.indexOf('Ilse Varga'));
});
