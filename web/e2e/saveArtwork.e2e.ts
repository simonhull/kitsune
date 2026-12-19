import type { Page } from '@playwright/test';
import { expect, fixtures, landed, test } from './fixture';

/**
 * Save artwork to folder (plan 072's sixth phase), on the fixtures: the artist's and the album's ⋯
 * reshape into one confirm of the files a save would write, and a toast undoes exactly that save.
 * `?save=` says what the save meets: see `createArtSaveFixture`.
 */

const choir = '/artists/artist-low-tide-choir';
const ferry = '/album/night-ferry-94';
const confirm = (page: Page) => page.getByTestId('save-confirm');
const item = (page: Page) => page.getByRole('menuitem', { name: 'Save artwork to folder…' });
const toast = (page: Page) => page.getByTestId('art-save-toast');
const row = (page: Page, file: string) => confirm(page).locator(`[data-file="${file}"]`);
const button = (page: Page, name: string) =>
	confirm(page).getByRole('button', { name, exact: true });
const opener = (page: Page, name: string) =>
	page
		.locator('main')
		.getByRole('button', { name: `More for ${name}`, exact: true })
		.first();

async function openMenu(page: Page, save = 'board', path = choir): Promise<void> {
	await page.goto(fixtures(`${path}?save=${save}`));
	const more = opener(page, path === choir ? 'Low Tide Choir' : 'Night Ferry');
	await expect(more).toBeVisible();
	await landed(page);
	await more.click();
	await expect(item(page)).toBeVisible();
}

async function openConfirm(page: Page, save = 'board', path = choir): Promise<void> {
	await openMenu(page, save, path);
	await item(page).click();
	await expect(confirm(page)).toBeVisible();
}

test('an artist’s save: the ⋯ reshapes into the files, saves them, and Undo takes them out', async ({
	page
}) => {
	await openMenu(page);
	await expect(item(page)).toContainText('3 FILES · INTO THEIR FOLDER');
	await item(page).click();
	await expect(page.getByRole('dialog', { name: 'Save artwork to folder' })).toBeVisible();
	await expect(page.locator('[data-surface][role="menu"]')).toHaveCount(0);
	await expect(confirm(page)).toContainText('Save 3 files to their folder?');
	await expect(row(page, 'folder.jpg')).toContainText('Thumb · from fanart.tv');
	await expect(row(page, 'clearlogo.png')).toContainText('· PNG');
	// What the folder gives is listed, and nothing to tick.
	await expect(row(page, 'banner.jpg')).toContainText('IN THE FOLDER');
	await expect(row(page, 'banner.jpg').getByRole('checkbox')).toHaveCount(0);

	await button(page, 'Save 3 files').click();
	await expect(confirm(page)).toHaveCount(0);
	await expect(toast(page)).toContainText('Saved 3 files to Low Tide Choir’s folder');
	await expect(page.locator('.credit .paper')).toHaveText('YOUR FILES');
	await toast(page).getByRole('button', { name: 'Undo' }).click();
	await expect(toast(page)).toContainText('Took the 3 files back out of Low Tide Choir’s folder');
	await expect(toast(page).getByRole('button', { name: 'Undo' })).toHaveCount(0);
	await expect(page.locator('span.credit')).toContainText('FANART.TV');
});

test('only the ticked files are saved, and none ticked saves nothing', async ({ page }) => {
	await openConfirm(page);
	for (const name of ['folder.jpg', 'fanart.jpg']) {
		await confirm(page)
			.getByRole('checkbox', { name: `Save ${name}` })
			.uncheck();
	}
	await expect(button(page, 'Save 1 file')).toBeEnabled();
	await confirm(page).getByRole('checkbox', { name: 'Save clearlogo.png' }).uncheck();
	await expect(button(page, 'Save 0 files')).toBeDisabled();
	await confirm(page).getByRole('checkbox', { name: 'Save clearlogo.png' }).check();
	await button(page, 'Save 1 file').click();
	await expect(toast(page)).toContainText('Saved 1 file to Low Tide Choir’s folder');
});

test('a file already there waits for Replace, which keeps the old one for Undo', async ({
	page
}) => {
	await openConfirm(page, 'there');
	const old = row(page, 'fanart.jpg');
	await expect(confirm(page)).toContainText('Save 2 files to their folder?');
	await expect(old).toContainText('ALREADY THERE');
	await expect(old).toContainText('It stays unless you replace it.');
	const height = (await confirm(page).boundingBox())?.height;
	await old.getByRole('checkbox', { name: 'Replace it' }).check();
	await expect(old).toContainText('fanart.jpg.kitsune-bak, so Undo puts it back.');
	// The row's own box is the same choice, and nothing under it moved.
	await expect(old.getByRole('checkbox', { name: 'Replace fanart.jpg' })).toBeChecked();
	expect((await confirm(page).boundingBox())?.height).toBe(height);
	await button(page, 'Save 3 files').click();
	await expect(toast(page)).toContainText(
		'Saved 3 files to Low Tide Choir’s folder · replaced fanart.jpg'
	);
	await toast(page).getByRole('button', { name: 'Undo' }).click();
	await expect(toast(page)).toContainText('Took the 3 files back out · the old fanart.jpg is back');
});

test('a file whose old copy is kept already can’t be replaced', async ({ page }) => {
	await openConfirm(page, 'blocked');
	const old = row(page, 'fanart.jpg');
	await expect(old).toContainText('can’t be replaced');
	await expect(old.getByRole('checkbox')).toHaveCount(1);
	await expect(old.getByRole('checkbox')).toBeDisabled();
});

for (const [save, why] of [
	['board&tagWrites=off', 'Writing to the library is off in Server › Settings.'],
	['noFolder', 'Low Tide Choir has no folder of its own: their albums sit with other artists’.'],
	['unavailable', 'Their folder can’t be read now.'],
	['nothing', 'Everything here already comes from their folder.']
] as const) {
	test(`nothing to save says why, dimmed: ${save}`, async ({ page }) => {
		await openMenu(page, save);
		await expect(item(page)).toContainText(why);
		await expect(item(page)).toHaveAttribute('aria-disabled', 'true');
		// It is still a stop for the arrows, so its reason is read out; a press does nothing.
		await item(page).focus();
		await page.keyboard.press('Enter');
		await expect(confirm(page)).toHaveCount(0);
		await expect(page.getByRole('menuitem', { name: 'Choose artwork…' })).toBeVisible();
	});
}

test('a busy library writes nothing, says so, and Try again saves', async ({ page }) => {
	await openConfirm(page, 'busy');
	await button(page, 'Save 3 files').click();
	await expect(confirm(page).getByRole('alert')).toContainText('so nothing was written');
	await expect(confirm(page)).toContainText('NOTHING WAS WRITTEN');
	await expect(button(page, 'Try again')).toBeFocused();
	await button(page, 'Try again').click();
	await expect(toast(page)).toContainText('Saved 3 files');
});

test('a plan that changed is shown again as it is now, and keeps what was unticked', async ({
	page
}) => {
	await openConfirm(page, 'changed');
	await confirm(page).getByRole('checkbox', { name: 'Save folder.jpg' }).uncheck();
	await button(page, 'Save 2 files').click();
	await expect(confirm(page).getByRole('alert')).toContainText(
		'This is what a save would write now.'
	);
	await expect(row(page, 'fanart.jpg')).toContainText('ALREADY THERE');
	await expect(confirm(page).getByRole('checkbox', { name: 'Save folder.jpg' })).not.toBeChecked();
	await button(page, 'Save 1 file').click();
	await expect(toast(page)).toContainText('Saved 1 file');
});

test('a partial save says what it left, and Undo takes out what it wrote', async ({ page }) => {
	await openConfirm(page, 'partial');
	await button(page, 'Save 3 files').click();
	await expect(toast(page)).toContainText('Saved 2 of 3 files · clearlogo.png couldn’t be written');
	await toast(page).getByRole('button', { name: 'Undo' }).click();
	await expect(toast(page)).toContainText('Took the 2 files back out of Low Tide Choir’s folder');
});

test('an undo leaves a file that changed since, and a busy one can be pressed again', async ({
	page
}) => {
	await openConfirm(page, 'stays');
	await confirm(page).getByRole('checkbox', { name: 'Replace it' }).check();
	await button(page, 'Save 3 files').click();
	await toast(page).getByRole('button', { name: 'Undo' }).click();
	await expect(toast(page)).toContainText(
		'Took 2 of 3 files back out · fanart.jpg changed since, so it stays'
	);

	await openConfirm(page, 'undoBusy');
	await button(page, 'Save 3 files').click();
	await toast(page).getByRole('button', { name: 'Undo' }).click();
	await expect(toast(page)).toContainText('so nothing was taken out');
	await toast(page).getByRole('button', { name: 'Undo' }).click();
	await expect(toast(page)).toContainText('Took the 3 files back out');
});

test('an album’s save gives its cover to its files, and Undo gives the Archive’s back', async ({
	page
}) => {
	await openMenu(page, 'board', ferry);
	await expect(page.locator('main')).toContainText('COVER FROM THE COVER ART ARCHIVE');
	await expect(item(page)).toContainText('4 FILES · COVER, BACK, 2 DISCS');
	await item(page).click();
	await expect(confirm(page)).toContainText('Save 4 files to its folder?');
	await expect(confirm(page)).toContainText('The Halden Set › Night Ferry');
	await expect(confirm(page)).toContainText('discs as cd1.png and cd2.png');
	// Clear of the nav, however tall it is.
	const box = await page.locator('[data-surface]').first().boundingBox();
	expect(box?.y).toBeGreaterThanOrEqual(12);
	await button(page, 'Save 4 files').click();
	await expect(toast(page)).toContainText('Saved 4 files to Night Ferry’s folder');
	await expect(page.locator('main')).not.toContainText('COVER FROM THE COVER ART ARCHIVE');
	await toast(page).getByRole('button', { name: 'Undo' }).click();
	await expect(toast(page)).toContainText('Took the 4 files back out of Night Ferry’s folder');
	await expect(page.locator('main')).toContainText('COVER FROM THE COVER ART ARCHIVE');
});

test('the keyboard opens it on Save, keeps to it, and Esc gives the ⋯ the focus back', async ({
	page
}) => {
	await openMenu(page);
	await item(page).focus();
	await page.keyboard.press('Enter');
	await expect(button(page, 'Save 3 files')).toBeFocused();
	// Round the confirm: on past Save to its first box, and back.
	await page.keyboard.press('Tab');
	const first = confirm(page).getByRole('checkbox', { name: 'Save folder.jpg' });
	await expect(first).toBeFocused();
	await page.keyboard.press('Space');
	await expect(first).not.toBeChecked();
	await page.keyboard.press('Shift+Tab');
	await expect(button(page, 'Save 2 files')).toBeFocused();
	await page.keyboard.press('Escape');
	await expect(confirm(page)).toHaveCount(0);
	await expect(opener(page, 'Low Tide Choir')).toBeFocused();
	// Keep them here is the same way out.
	await opener(page, 'Low Tide Choir').click();
	await item(page).click();
	await button(page, 'Keep them here').click();
	await expect(confirm(page)).toHaveCount(0);
	await expect(opener(page, 'Low Tide Choir')).toBeFocused();
});

test('a save in hand stays up until it is done', async ({ page }) => {
	await openConfirm(page, 'board&saveMs=600');
	await button(page, 'Save 3 files').click();
	await expect(button(page, 'Saving…')).toBeDisabled();
	await page.mouse.click(5, 500);
	await expect(confirm(page)).toBeVisible();
	await expect(toast(page)).toContainText('Saved 3 files');
	await expect(confirm(page)).toHaveCount(0);
});

test('one toast at a time: a save’s gives way to the next, whoever’s', async ({ page }) => {
	await openConfirm(page);
	await button(page, 'Save 3 files').click();
	await expect(toast(page)).toBeVisible();
	await opener(page, 'Low Tide Choir').click();
	await page.getByRole('menuitem', { name: 'Look again now' }).click();
	await expect(page.getByTestId('artwork-toast')).toBeVisible();
	await expect(toast(page)).toHaveCount(0);
});

test.describe('on a phone', () => {
	test.use({ viewport: { width: 390, height: 844 } });

	test('the confirm is the page’s width, and the toast its short words', async ({ page }) => {
		await openConfirm(page, 'there');
		const surface = page.getByRole('dialog', { name: 'Save artwork to folder' });
		await expect
			.poll(async () => {
				const box = await surface.boundingBox();
				return box === null ? null : [Math.round(box.x), Math.round(box.width)];
			})
			.toEqual([16, 358]);
		await expect(row(page, 'fanart.jpg')).toContainText('Background · already there');
		await expect(confirm(page)).not.toContainText('1920');
		// At the foot, in the thumb's reach, and no taller for what Replace says.
		const before = await surface.boundingBox();
		expect(Math.round((before?.y ?? 0) + (before?.height ?? 0))).toBe(844 - 12);
		await confirm(page).getByRole('checkbox', { name: 'Replace it' }).check();
		expect((await surface.boundingBox())?.height).toBe(before?.height);
		await button(page, 'Save 3 files').click();
		await expect(toast(page)).toContainText('Saved 3 files · replaced fanart.jpg');
		await toast(page).getByRole('button', { name: 'Undo' }).click();
		await expect(toast(page)).toContainText('Took them back out · the old fanart.jpg is back');
		const scroll = await page.evaluate(() => document.documentElement.scrollWidth);
		expect(scroll).toBeLessThanOrEqual(390);
	});
});

test('at 4K the confirm is a step larger', async ({ page }) => {
	await page.setViewportSize({ width: 3840, height: 2160 });
	await openConfirm(page);
	const surface = page.getByRole('dialog', { name: 'Save artwork to folder' });
	await expect.poll(async () => Math.round((await surface.boundingBox())?.width ?? 0)).toBe(750);
});

test('with reduced motion it saves and undoes the same', async ({ page }) => {
	await page.emulateMedia({ reducedMotion: 'reduce' });
	await openConfirm(page);
	await button(page, 'Save 3 files').click();
	await toast(page).getByRole('button', { name: 'Undo' }).click();
	await expect(toast(page)).toContainText('Took the 3 files back out');
});

const card = (page: Page, title: string) =>
	page.locator('main').getByRole('group', { name: title, exact: true });
const menuOf = (page: Page, name: string) => page.getByRole('menu', { name, exact: true });

/** Whether the focus is inside what a locator names. */
const holdsFocus = (menu: ReturnType<typeof menuOf>): Promise<boolean> =>
	menu.evaluate((element) => element.contains(document.activeElement));

/** Lets the answer `?saveHeld=` holds go, and gives the page the frames it would show it in. */
const answer = (page: Page): Promise<void> =>
	page.evaluate(async () => {
		dispatchEvent(new Event('kitsune:save-answers'));
		for (let frame = 0; frame < 5; frame += 1) {
			await new Promise((resolve) => requestAnimationFrame(resolve));
		}
	});

test.describe('while an answer is on its way', () => {
	test('a press on Save gives way to Choose artwork…, pressed after it', async ({ page }) => {
		await openMenu(page, 'board&saveHeld=plan');
		await item(page).click();
		await page.getByRole('menuitem', { name: 'Choose artwork…' }).click();
		await expect(page.getByTestId('artwork-picker')).toBeVisible();
		await answer(page);
		await expect(confirm(page)).toHaveCount(0);
		await expect(page.getByTestId('artwork-picker')).toBeVisible();
	});

	for (const [other, shows] of [
		['Write ReplayGain…', 'Write ReplayGain'],
		['Add to playlist', 'Add to playlist']
	] as const) {
		test(`a press on an album’s Save gives way to ${other}`, async ({ page }) => {
			await page.goto(fixtures('/album/tin-lantern-78?save=board&saveHeld=plan'));
			const more = page
				.locator('main')
				.getByRole('button', { name: /^More for/ })
				.first();
			await expect(more).toBeVisible();
			await landed(page);
			await more.click();
			await item(page).click();
			await page.getByRole('menuitem', { name: other }).click();
			const shown = page.locator(`[data-surface][aria-label^="${shows}"]`);
			await expect(shown).toBeVisible();
			await answer(page);
			await expect(confirm(page)).toHaveCount(0);
			await expect(page.getByRole('dialog', { name: 'Save artwork to folder' })).toHaveCount(0);
			await expect(shown).toBeVisible();
		});
	}

	test('a save refused after its page was left says so in a toast', async ({ page }) => {
		await openConfirm(page, 'busy&saveHeld=save');
		await button(page, 'Save 3 files').click();
		await page.getByRole('link', { name: 'Albums', exact: true }).first().click();
		await expect(confirm(page)).toHaveCount(0);
		await answer(page);
		await expect(toast(page)).toContainText('Nothing was saved to Low Tide Choir’s folder');
		await expect(toast(page).getByRole('button', { name: 'Undo' })).toHaveCount(0);
	});

	test('an album’s save that ends under another album’s menu leaves that menu be', async ({
		page
	}) => {
		await page.goto(fixtures('/albums?save=board&saveHeld=save'));
		await expect(card(page, 'Glasshouse')).toBeVisible();
		await landed(page);
		await card(page, 'Glasshouse').click({ button: 'right' });
		await item(page).click();
		await button(page, 'Save 1 file').click();
		await card(page, 'Night Ferry').dispatchEvent('contextmenu', { clientX: 300, clientY: 300 });
		const other = menuOf(page, 'Night Ferry');
		await expect(other).toBeVisible();
		await expect(confirm(page)).toHaveCount(0);
		await answer(page);
		await expect(toast(page)).toContainText('Saved 1 file to Glasshouse’s folder');
		await expect(other).toBeVisible();
		expect(await holdsFocus(other)).toBe(true);
	});

	for (const [save, ends] of [
		['board', 'Saved 3 files to Low Tide Choir’s folder'],
		['busy', 'so nothing was written']
	] as const) {
		test(`an artist’s save keeps its confirm, and an album’s menu its focus: ${save}`, async ({
			page
		}) => {
			await openConfirm(page, `${save}&saveHeld=save`);
			await button(page, 'Save 3 files').click();
			await card(page, 'Glasshouse').dispatchEvent('contextmenu', {
				clientX: 300,
				clientY: 300
			});
			const other = menuOf(page, 'Glasshouse');
			await expect(other).toBeVisible();
			// The album's menu has read its own plan: the artist's is still the one being saved.
			await expect(other).toContainText('1 FILE · THE DISC');
			await expect(confirm(page)).toContainText('SAVE TO FOLDER · LOW TIDE CHOIR');
			await expect(button(page, 'Saving…')).toBeDisabled();
			await answer(page);
			await expect(save === 'board' ? toast(page) : confirm(page)).toContainText(ends);
			// The confirm has gone, or reshaped to its notice: neither took the focus.
			if (save === 'board') {
				await expect(confirm(page)).toHaveCount(0);
			} else {
				await landed(page);
			}
			await expect(other).toBeVisible();
			expect(await holdsFocus(other)).toBe(true);
		});
	}

	test('a save whose answer is lost is looked at again, never sent again', async ({ page }) => {
		await openConfirm(page, 'lost');
		await button(page, 'Save 3 files').click();
		await expect(confirm(page).getByRole('alert')).toContainText('can’t say what was written');
		await expect(confirm(page)).not.toContainText('CAN BE UNDONE');
		await confirm(page).locator('button.save').click();
		await expect(confirm(page).getByRole('alert')).toContainText(
			'The earlier save may have written its files.'
		);
		await expect(confirm(page)).not.toContainText('NOTHING WAS WRITTEN');
		await expect(confirm(page)).not.toContainText('CAN BE UNDONE');
		await expect(row(page, 'folder.jpg')).toContainText('IN THE FOLDER');
		await expect(toast(page)).toHaveCount(0);
	});
});
