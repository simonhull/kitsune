/**
 * Where an artist files. By default under the sort name the tags give (`ARTISTSORT`, which may say
 * "Zimmer, Hans"), which is how the server orders every list. With `artists.sort_tags` off, under the
 * name as shown, past a leading "The": Hans Zimmer under H, The Beatles under B either way. Every
 * list that files artists by name asks here, so its order and its rail never disagree.
 */
export function filedName(name: string, sortName: string, bySortTags: boolean): string {
	return bySortTags ? sortName : withoutThe(name);
}

/** A name past a leading "The" and its space; only "The", and never all of a name ("The The" is "The"). */
export function withoutThe(name: string): string {
	return name.replace(/^the\s+(?=\S)/i, '');
}

/** The letter an artist files under: its first, with any accent off, or `#` for anything else. */
export function letterOf(name: string): string {
	const first = String.fromCodePoint(name.codePointAt(0) ?? 0).normalize('NFD');
	return /^[a-z]/i.test(first) ? first.charAt(0).toUpperCase() : '#';
}

/**
 * What a filed name sorts by, as the server's order compares sort names (`orderIndex`): its letter,
 * `#` before A, then the name as SQLite's NOCASE has it, only A to Z lowered. Ties go by ID.
 */
export function filingKey(name: string): string {
	return `${letterOf(name)}\u0000${name.replace(/[A-Z]/g, (letter) => letter.toLowerCase())}`;
}
