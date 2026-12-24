import { describe, expect, it } from 'vitest';
import { filedName, filingKey, letterOf, withoutThe } from './artistNames.ts';
import { byText } from './sorts.ts';

describe('letterOf', () => {
	it.each([
		['Élan', 'E'],
		['élan', 'E'],
		['abba', 'A'],
		['Zed', 'Z'],
		['3 Doors', '#'],
		['東京', '#'],
		['Ørsted', '#'],
		['...And You Will Know Us', '#'],
		['', '#']
	])('files %s under %s', (name, letter) => {
		expect(letterOf(name)).toBe(letter);
	});
});

describe('withoutThe', () => {
	it.each([
		['The Beatles', 'Beatles'],
		['the national', 'national'],
		['THE  Band', 'Band'],
		['The The', 'The'],
		['The', 'The'],
		['The ', 'The '],
		['Theory of a Deadman', 'Theory of a Deadman'],
		['A Tribe Called Quest', 'A Tribe Called Quest'],
		['An Pierlé', 'An Pierlé'],
		['Hans Zimmer', 'Hans Zimmer']
	])('files %s as %s', (name, filed) => {
		expect(withoutThe(name)).toBe(filed);
	});
});

describe('filedName', () => {
	it('is the sort name with sort tags on, as the server orders them', () => {
		expect(filedName('Hans Zimmer', 'Zimmer, Hans', true)).toBe('Zimmer, Hans');
		expect(filedName('The Beatles', 'Beatles, The', true)).toBe('Beatles, The');
	});

	it('is the name as shown otherwise, past a leading The', () => {
		expect(filedName('Hans Zimmer', 'Zimmer, Hans', false)).toBe('Hans Zimmer');
		expect(filedName('The Beatles', 'Beatles, The', false)).toBe('Beatles');
		expect(filedName('The The', 'The, The', false)).toBe('The');
	});

	it('files under the letter of what it gives', () => {
		expect(letterOf(filedName('Hans Zimmer', 'Zimmer, Hans', false))).toBe('H');
		expect(letterOf(filedName('Hans Zimmer', 'Zimmer, Hans', true))).toBe('Z');
		expect(letterOf(filedName('Émilie Simon', 'Simon, Émilie', false))).toBe('E');
		expect(letterOf(filedName('!!!', '!!!', false))).toBe('#');
	});
});

describe('filingKey', () => {
	const filed = (name: string, id = name) => ({ name, id });
	const order = (names: { name: string; id: string }[]): string[] =>
		names
			.toSorted((a, b) => byText(filingKey(a.name), filingKey(b.name)) || byText(a.id, b.id))
			.map(({ id }) => id);

	it('goes as the server’s order does: by letter, # first, then by name ignoring A to Z’s case, then ID', () => {
		expect(
			order([
				filed('beatles', 'b-2'),
				filed('Zed'),
				filed('Émilie Simon'),
				filed('Beatles', 'b-1'),
				filed('808 Harbour'),
				filed('Ewan'),
				filed('alpha')
			])
		).toEqual(['808 Harbour', 'alpha', 'b-1', 'b-2', 'Ewan', 'Émilie Simon', 'Zed']);
	});
});
