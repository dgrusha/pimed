/** Presentation data for the home-screen features (tabs); state comes from the API. */
import type { Feature, FeatureKey } from '$lib/api';
import type { IconName } from '$lib/components/atoms/Icon.svelte';

export interface FeatureInfo {
	title: string;
	description: string;
	icon: IconName;
	hue: number;
}

/** Display order, matching the backend catalogue. */
export const FEATURE_KEYS: FeatureKey[] = ['files', 'videos', 'music', 'devices', 'console'];

export const FEATURE_INFO: Record<FeatureKey, FeatureInfo> = {
	files: { title: 'Files', description: 'Browse, upload & download', icon: 'files', hue: 215 },
	videos: { title: 'Videos', description: 'Your movies and clips', icon: 'video', hue: 345 },
	music: { title: 'Music', description: 'Albums and playlists', icon: 'music', hue: 285 },
	devices: {
		title: 'Devices',
		description: 'Connected laptops & phones',
		icon: 'devices',
		hue: 165
	},
	console: { title: 'Console', description: 'Terminal into the Pi', icon: 'terminal', hue: 30 }
};

/**
 * Indexes server features by key. Callers iterate `FEATURE_KEYS` and look states up
 * here, so keys this client does not know are ignored.
 */
export function featuresByKey(list: Feature[]): Partial<Record<FeatureKey, Feature>> {
	return Object.fromEntries(list.map((f) => [f.key, f]));
}
