import { deflateSync } from 'node:zlib';
import type { Page } from '@playwright/test';
import { expect, fixtures, insetInPage, landed, test } from './fixture';

/**
 * Choose cover, on the fixtures: the album ⋯ reshapes into a picker (the album's cover now and a
 * tile to upload one), then into a confirm of the image chosen, whose write goes into every song
 * and ends in a toast with Undo. `?cover=partial` leaves a song; `?coverMs=` is each song's time.
 */

const ferry = '/album/night-ferry-94';
const item = (page: Page) => page.getByRole('menuitem', { name: /^Choose cover…/ });
const picker = (page: Page) => page.getByTestId('cover-picker');
const confirm = (page: Page) => page.getByTestId('cover-confirm');
const toast = (page: Page) => page.getByTestId('cover-toast');

/** CRC-32, as PNG's chunks carry it. */
function crc32(bytes: Buffer): number {
	let crc = ~0;
	for (const byte of bytes) {
		crc ^= byte;
		for (let bit = 0; bit < 8; bit += 1) {
			crc = (crc >>> 1) ^ (0xedb88320 & -(crc & 1));
		}
	}
	return ~crc >>> 0;
}

function chunk(type: string, data: Buffer): Buffer {
	const length = Buffer.alloc(4);
	length.writeUInt32BE(data.length);
	const body = Buffer.concat([Buffer.from(type, 'ascii'), data]);
	const crc = Buffer.alloc(4);
	crc.writeUInt32BE(crc32(body));
	return Buffer.concat([length, body, crc]);
}

/** A PNG of `width` × `height` whose pixels `at` colors. */
function encodePng(
	width: number,
	height: number,
	at: (x: number, y: number) => [number, number, number]
): Buffer {
	const header = Buffer.alloc(13);
	header.writeUInt32BE(width, 0);
	header.writeUInt32BE(height, 4);
	header.set([8, 2, 0, 0, 0], 8);
	const rows = Buffer.alloc(height * (1 + width * 3));
	for (let y = 0; y < height; y += 1) {
		for (let x = 0; x < width; x += 1) {
			rows.set(at(x, y), y * (1 + width * 3) + 1 + x * 3);
		}
	}
	return Buffer.concat([
		Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
		chunk('IHDR', header),
		chunk('IDAT', deflateSync(rows)),
		chunk('IEND', Buffer.alloc(0))
	]);
}

/** A PNG of one color, `width` × `height`: tiny, and heavier as any JPEG. */
function png(width: number, height: number, rgb: [number, number, number] = [214, 96, 40]): Buffer {
	return encodePng(width, height, () => rgb);
}

/**
 * A PNG of few colors and hard edges, as a logo or pixel art is: tiny as a PNG, and heavier as any
 * JPEG, whose blocks pay for every edge. (One flat color is not: a JPEG of it is tinier still.)
 */
function flat(width: number, height: number): Buffer {
	return encodePng(width, height, (x, y) =>
		(Math.floor(x / 5) + Math.floor(y / 5)) % 2 === 0 ? [214, 96, 40] : [20, 24, 60]
	);
}

/** A photo-like PNG: a gradient with grain, heavy as a PNG and far lighter as a JPEG. */
function photo(width: number, height: number): Buffer {
	let seed = 7;
	const grain = () => {
		seed = (seed * 1_103_515_245 + 12_345) % 2_147_483_648;
		return (seed >> 16) % 24;
	};
	return encodePng(width, height, (x, y) => [
		(x * 200) / width + grain(),
		(y * 160) / height + grain(),
		120 + grain()
	]);
}

async function openMenu(page: Page, query = ''): Promise<void> {
	await page.goto(fixtures(`${ferry}${query}`));
	const more = page
		.locator('main')
		.getByRole('button', { name: 'More for Night Ferry', exact: true })
		.first();
	await expect(more).toBeVisible();
	await landed(page);
	await more.click();
	await expect(item(page)).toBeVisible();
}

async function openPicker(page: Page, query = ''): Promise<void> {
	await openMenu(page, query);
	await expect(item(page)).toContainText(/INTO ITS \d+ SONGS/);
	await item(page).click();
	await expect(picker(page)).toBeVisible();
}

async function upload(page: Page, name: string, buffer: Buffer, mimeType = 'image/png') {
	await picker(page).locator('input[type="file"]').setInputFiles({ name, mimeType, buffer });
}

test('an upload is fitted, written into every song, and Undo puts the old pictures back', async ({
	page
}) => {
	await openPicker(page);
	await expect(page.getByRole('dialog', { name: 'Choose cover' })).toBeVisible();
	await expect(page.locator('[data-surface][role="menu"]')).toHaveCount(0);
	// As the album page says: the Cover Art Archive's, until the songs have one.
	await expect(page.getByTestId('cover-current')).toContainText('FROM THE COVER ART ARCHIVE');
	await expect(page.getByTestId('cover-current')).toContainText('YOURS REPLACES IT');
	await expect(picker(page)).toContainText('JPEG, PNG OR WEBP · UP TO 32 MB');

	await upload(page, 'big.png', photo(1600, 1000));
	await expect(confirm(page)).toBeVisible();
	await expect(confirm(page)).toContainText('1,600 × 1,000 PX · PNG');
	await expect(confirm(page)).toContainText(
		/Writes this cover into \d+ songs\. Undo puts their old pictures back\./
	);
	// Bigger than Fit makes, and lighter fitted: it starts on Fit, weighed by a real encode.
	await expect(confirm(page).getByRole('radio', { name: /Fit to 1,200 px/ })).toBeChecked();
	await expect(confirm(page)).toContainText(/1,200 × 750 · JPG · ABOUT \d+ KB A SONG/);
	await expect(confirm(page)).toContainText(/1,600 × 1,000 · PNG · \d\.\d MB A SONG/);

	// Esc goes back to the picker, and the image can be chosen again.
	await page.keyboard.press('Escape');
	await expect(picker(page)).toBeVisible();
	await upload(page, 'big.png', photo(1600, 1000));
	await confirm(page)
		.getByRole('button', { name: /^Write into \d+ songs$/ })
		.click();

	await expect(confirm(page)).toHaveCount(0);
	await expect(toast(page)).toContainText(/Writing the cover into \d+ of \d+ songs of/);
	await expect(toast(page)).toContainText(/Wrote the cover into \d+ songs of\sNight Ferry/, {
		timeout: 10_000
	});
	await toast(page).getByRole('button', { name: 'Undo' }).click();
	await expect(toast(page)).toContainText(
		/Put the old pictures back in \d+ songs of\sNight Ferry/,
		{
			timeout: 10_000
		}
	);
	await expect(toast(page).getByRole('button', { name: 'Undo' })).toHaveCount(0);
});

test('a small, light image starts on As uploaded, and the size chosen is the one written', async ({
	page
}) => {
	await openPicker(page);
	await upload(page, 'small.png', png(500, 500));
	const kept = confirm(page).getByRole('radio', { name: /As uploaded/ });
	await expect(kept).toBeChecked();
	await expect(confirm(page)).toContainText(/500 × 500 · PNG · \d+ KB A SONG/);
	await confirm(page)
		.getByRole('radio', { name: /As a JPEG/ })
		.check();
	await expect(kept).not.toBeChecked();
});

test('a large image of few colors starts on As uploaded: Fit would only make it heavier', async ({
	page
}) => {
	await openPicker(page);
	await upload(page, 'flat.png', flat(1600, 1600));
	await expect(confirm(page)).toContainText(/1,200 × 1,200 · JPG · ABOUT \d+ KB A SONG/);
	await expect(confirm(page).getByRole('radio', { name: /As uploaded/ })).toBeChecked();
	await expect(confirm(page).getByRole('radio', { name: /Fit to 1,200 px/ })).not.toBeChecked();
});

test('a file dropped on the picker is taken, and one it can’t take says why', async ({ page }) => {
	await openPicker(page);
	await upload(page, 'notes.txt', Buffer.from('x'), 'text/plain');
	await expect(picker(page).getByRole('alert')).toHaveText('That isn’t a JPEG, PNG or WebP image.');

	const image = png(800, 800).toString('base64');
	const dropped = await page.evaluateHandle((data) => {
		const bytes = Uint8Array.from(atob(data), (char) => char.charCodeAt(0));
		const transfer = new DataTransfer();
		transfer.items.add(new File([bytes], 'dropped.png', { type: 'image/png' }));
		return transfer;
	}, image);
	await picker(page).dispatchEvent('dragenter', { dataTransfer: dropped });
	await expect(picker(page).getByRole('button', { name: 'Drop it to use it' })).toBeVisible();
	await picker(page).dispatchEvent('drop', { dataTransfer: dropped });
	await expect(confirm(page)).toContainText('800 × 800 PX · PNG');
});

test('a partial write says how many songs couldn’t be written', async ({ page }) => {
	await openPicker(page, '?cover=partial&coverMs=40');
	await upload(page, 'big.png', png(1600, 1000));
	await confirm(page)
		.getByRole('button', { name: /^Write into/ })
		.click();
	await expect(toast(page)).toContainText(
		/Wrote the cover into \d+ songs · 1 song couldn’t be written · on\sNight Ferry/,
		{ timeout: 10_000 }
	);
	await toast(page).getByRole('button', { name: 'Undo' }).click();
	await expect(toast(page)).toContainText(/1 song changed since, and stays/, { timeout: 10_000 });
});

test('with tag writes off the item stays, dimmed, and says why', async ({ page }) => {
	await openMenu(page, '?tagWrites=off');
	await expect(item(page)).toContainText('Writing to the library is off in Server › Settings.');
	await expect(item(page)).toHaveAttribute('aria-disabled', 'true');
	// It is still a stop for the arrows, so its reason is read out; a press does nothing.
	await item(page).focus();
	await page.keyboard.press('Enter');
	await expect(picker(page)).toHaveCount(0);
	await expect(item(page)).toBeVisible();
});

test('a person who isn’t an administrator has no such item', async ({ page }) => {
	await page.goto(fixtures(`${ferry}?role=user`));
	const more = page.locator('main').getByRole('button', { name: 'More for Night Ferry' }).first();
	await expect(more).toBeVisible();
	await landed(page);
	await more.click();
	await expect(page.getByRole('menuitem', { name: 'Play', exact: true })).toBeVisible();
	await expect(item(page)).toHaveCount(0);
});

test('on a phone the picker and the confirm are the menu at the phone’s width', async ({
	page
}) => {
	await page.setViewportSize({ width: 390, height: 844 });
	await openPicker(page);
	const box = page.locator('[data-surface][role="dialog"]');
	const inset = await insetInPage(box);
	expect(inset.left).toBeLessThanOrEqual(16);
	expect(inset.right).toBeLessThanOrEqual(16);
	await upload(page, 'big.png', png(1600, 1000));
	await expect(confirm(page)).toBeVisible();
	await confirm(page)
		.getByRole('button', { name: /^Write into/ })
		.click();
	await expect(toast(page)).toContainText(/Wrote the cover into \d+ songs/, { timeout: 10_000 });
});
