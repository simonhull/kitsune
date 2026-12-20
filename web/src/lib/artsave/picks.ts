/** Which files of a plan the confirm ticks. Pure. */

import type { ArtSavePlan, ArtSaveRequest } from './types.ts';

export const nonePicked: ReadonlySet<string> = new Set();

/** The ticks with one file's set or cleared. */
export function withPick(
	picked: ReadonlySet<string>,
	name: string,
	on: boolean
): ReadonlySet<string> {
	const others = [...picked].filter((each) => each !== name);
	return new Set(on ? [...others, name] : others);
}

/** What a plan opens on: every file with nothing in its way. One already there waits for Replace. */
export function firstPicks({ files }: Pick<ArtSavePlan, 'files'>): ReadonlySet<string> {
	return new Set(files.filter(({ state }) => state === 'new').map(({ name }) => name));
}

/**
 * The ticks over a plan that changed: a file the person had unticked stays so, and every Replace is
 * asked again, since what it would replace may be another file now.
 */
export function picksAfter(
	before: Pick<ArtSavePlan, 'files'>,
	picked: ReadonlySet<string>,
	after: Pick<ArtSavePlan, 'files'>
): ReadonlySet<string> {
	const unticked = new Set(
		before.files
			.filter(({ name, state }) => state === 'new' && !picked.has(name))
			.map(({ name }) => name)
	);
	return new Set([...firstPicks(after)].filter((name) => !unticked.has(name)));
}

/** The save the ticks ask for, in the plan's order. */
export function requestOf(plan: ArtSavePlan, picked: ReadonlySet<string>): ArtSaveRequest {
	const files = plan.files.filter(({ name, state }) => state !== 'blocked' && picked.has(name));
	return {
		files: files.map(({ name }) => name),
		replace: files.filter(({ state }) => state === 'exists').map(({ name }) => name),
		tag: plan.tag
	};
}
