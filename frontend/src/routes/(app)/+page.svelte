<script lang="ts">
	import { onMount } from 'svelte';
	import * as api from '$lib/api';
	import type { Feature, FeatureKey } from '$lib/api';
	import { auth } from '$lib/stores/auth.svelte';
	import { FEATURE_INFO, FEATURE_KEYS, featuresByKey } from '$lib/features';
	import Button from '$lib/components/atoms/Button.svelte';
	import Heading from '$lib/components/atoms/Heading.svelte';
	import Icon, { type IconName } from '$lib/components/atoms/Icon.svelte';
	import Text from '$lib/components/atoms/Text.svelte';
	import Alert from '$lib/components/molecules/Alert.svelte';
	import Tile from '$lib/components/molecules/Tile.svelte';
	import CardRow from '$lib/components/organisms/CardRow.svelte';

	interface TileDef {
		id: string;
		title: string;
		description: string;
		icon: IconName;
		hue: number;
		href: string;
		disabled?: boolean;
		loading?: boolean;
		badge?: string;
	}

	let features = $state<Partial<Record<FeatureKey, Feature>>>({});
	let loading = $state(true);
	let loadError = $state<string | null>(null);
	let loadSeq = 0;

	function featureTile(key: FeatureKey): TileDef {
		const f = features[key];
		let badge: string | undefined;
		if (f && !f.enabled) badge = 'Turned off';
		else if (f && !f.available) badge = 'Coming soon';
		return {
			id: key,
			...FEATURE_INFO[key],
			href: `/${key}`,
			// Unknown state (load failed, or a key the server did not send) is not clickable.
			disabled: !f?.available || !f.enabled,
			loading,
			badge
		};
	}

	let tiles = $derived<TileDef[]>([
		...FEATURE_KEYS.map(featureTile),
		...(auth.isAdmin
			? [
					{
						id: 'users',
						title: 'Users',
						description: 'Manage accounts',
						icon: 'users' as const,
						hue: 200,
						href: '/users'
					},
					{
						id: 'tabs',
						title: 'Tabs',
						description: 'Turn features on or off',
						icon: 'sliders' as const,
						hue: 250,
						href: '/tabs'
					}
				]
			: [])
	]);

	async function load() {
		const seq = ++loadSeq; // only the latest load may update state
		loading = true;
		loadError = null;
		try {
			const list = await api.listFeatures();
			if (seq === loadSeq) features = featuresByKey(list);
		} catch (err) {
			// 401 is handled centrally (the session expires); otherwise tiles stay disabled.
			if (seq === loadSeq && !api.isApiError(err, 401)) {
				loadError = err instanceof Error ? err.message : 'Could not load features.';
			}
		} finally {
			if (seq === loadSeq) loading = false;
		}
	}

	onMount(load);

	function greeting(): string {
		const h = new Date().getHours();
		if (h < 5) return 'Good night';
		if (h < 12) return 'Good morning';
		if (h < 18) return 'Good afternoon';
		return 'Good evening';
	}
</script>

<svelte:head>
	<title>Home · PiMed</title>
</svelte:head>

<div class="home">
	<header class="hero">
		<Text size="sm" tone="tertiary" weight="semibold" class="eyebrow">{greeting()}</Text>
		<Heading level={1} size="xxl">Hi, {auth.user?.username}</Heading>
		<Text tone="secondary">Your private media, right here on your Pi.</Text>
	</header>

	{#if loadError}
		<div class="error">
			<Alert kind="error">{loadError}</Alert>
			<Button variant="secondary" size="sm" onclick={load}>
				<Icon name="refresh" size={16} />
				Retry
			</Button>
		</div>
	{/if}

	<CardRow label="Library" busy={loading}>
		{#each tiles as tile (tile.id)}
			<li>
				<Tile
					title={tile.title}
					description={tile.description}
					icon={tile.icon}
					hue={tile.hue}
					href={tile.href}
					disabled={tile.disabled}
					loading={tile.loading}
					badge={tile.badge}
				/>
			</li>
		{/each}
	</CardRow>
</div>

<style>
	.home {
		display: flex;
		flex-direction: column;
		gap: var(--space-6);
	}

	.hero {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		padding: 0 var(--gutter);
		animation: rise var(--duration-slow) var(--ease-out) both;
	}

	.error {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: var(--space-3);
		padding: 0 var(--gutter);
	}

	.hero :global(.eyebrow) {
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}

	@keyframes rise {
		from {
			opacity: 0;
			transform: translateY(10px);
		}
	}
</style>
