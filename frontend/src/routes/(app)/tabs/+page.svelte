<script lang="ts">
	import { onMount } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import * as api from '$lib/api';
	import type { Feature, FeatureKey } from '$lib/api';
	import { handleAdminAuthError } from '$lib/adminErrors';
	import { toasts } from '$lib/stores/toast.svelte';
	import { FEATURE_INFO, FEATURE_KEYS, featuresByKey } from '$lib/features';
	import Button from '$lib/components/atoms/Button.svelte';
	import Heading from '$lib/components/atoms/Heading.svelte';
	import Icon from '$lib/components/atoms/Icon.svelte';
	import Spinner from '$lib/components/atoms/Spinner.svelte';
	import Switch from '$lib/components/atoms/Switch.svelte';
	import Text from '$lib/components/atoms/Text.svelte';
	import Alert from '$lib/components/molecules/Alert.svelte';
	import Card from '$lib/components/molecules/Card.svelte';

	let features = $state<Partial<Record<FeatureKey, Feature>>>({});
	let loading = $state(true);
	let loadError = $state<string | null>(null);
	let loadSeq = 0;
	/** Keys with a toggle request in flight. */
	const pending = new SvelteSet<FeatureKey>();

	/** Client order; keys the server did not send are skipped. */
	let rows = $derived(
		FEATURE_KEYS.flatMap((key) => {
			const feature = features[key];
			return feature ? [{ feature, info: FEATURE_INFO[key] }] : [];
		})
	);

	async function refresh() {
		const seq = ++loadSeq; // only the latest load may update state
		loading = true;
		loadError = null;
		try {
			const list = await api.listFeatures();
			if (seq === loadSeq) features = featuresByKey(list);
		} catch (err) {
			if (seq === loadSeq && !handleAdminAuthError(err)) {
				loadError = err instanceof Error ? err.message : 'Could not load features.';
			}
		} finally {
			if (seq === loadSeq) loading = false;
		}
	}

	async function toggle(feature: Feature, enabled: boolean) {
		const previous = feature.enabled;
		pending.add(feature.key);
		feature.enabled = enabled;
		try {
			const updated = await api.setFeatureEnabled(feature.key, enabled);
			feature.enabled = updated.enabled;
		} catch (err) {
			feature.enabled = previous;
			if (!handleAdminAuthError(err)) {
				const { title } = FEATURE_INFO[feature.key];
				toasts.error(err instanceof Error ? err.message : `Could not update ${title}.`);
			}
		} finally {
			pending.delete(feature.key);
		}
	}

	onMount(refresh);
</script>

<svelte:head>
	<title>Tabs · PiMed</title>
</svelte:head>

<div class="page">
	<header class="header">
		<a class="back" href="/">
			<Icon name="chevron-right" size={16} class="flip" />
			Home
		</a>
		<Heading level={1} size="xl">Tabs</Heading>
		<Text tone="secondary">Choose which tabs appear on everyone’s home screen.</Text>
	</header>

	<Card as="section" padding="md" aria-labelledby="tabs-heading">
		<div class="card-head">
			<Heading level={2} size="md" id="tabs-heading">Home screen tabs</Heading>
		</div>

		{#if loading}
			<div class="state"><Spinner size={22} label="Loading tabs" /></div>
		{:else if loadError}
			<div class="error">
				<Alert kind="error">{loadError}</Alert>
				<Button variant="secondary" size="sm" onclick={refresh}>
					<Icon name="refresh" size={16} />
					Retry
				</Button>
			</div>
		{:else}
			<ul class="list">
				{#each rows as { feature, info } (feature.key)}
					<li class="item">
						<span class="art" style:--hue={info.hue} aria-hidden="true">
							<Icon name={info.icon} size={22} />
						</span>
						<div class="meta">
							<Text as="span" weight="semibold" id="tab-{feature.key}">{info.title}</Text>
							<Text as="span" size="sm" tone="secondary" id="tab-{feature.key}-desc">
								{info.description}{feature.available ? '' : ' · Not available yet'}
							</Text>
						</div>
						<Switch
							checked={feature.enabled}
							busy={pending.has(feature.key)}
							aria-labelledby="tab-{feature.key}"
							aria-describedby="tab-{feature.key}-desc"
							onchange={(enabled) => toggle(feature, enabled)}
						/>
					</li>
				{/each}
			</ul>
		{/if}
	</Card>
</div>

<style>
	.page {
		display: flex;
		flex-direction: column;
		gap: var(--space-6);
		padding: 0 var(--gutter);
	}

	.header {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
	}

	.back {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		align-self: flex-start;
		margin-left: calc(var(--space-1) * -1);
		padding: var(--space-1);
		border-radius: var(--radius-sm);
		font-size: var(--text-sm);
		font-weight: var(--weight-medium);
	}

	.back :global(.flip) {
		transform: scaleX(-1);
	}

	.card-head {
		margin-bottom: var(--space-4);
	}

	.state {
		display: grid;
		place-items: center;
		min-height: 160px;
		color: var(--color-text-secondary);
	}

	.error {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: var(--space-3);
	}

	.list {
		display: flex;
		flex-direction: column;
		margin: 0;
		padding: 0;
		list-style: none;
	}

	.item {
		display: flex;
		align-items: center;
		gap: var(--space-4);
		padding: var(--space-3) 0;
	}

	.item + .item {
		border-top: 1px solid var(--color-border);
	}

	.art {
		display: grid;
		flex: none;
		place-items: center;
		width: 40px;
		height: 40px;
		border-radius: var(--radius-md);
		background: linear-gradient(
			160deg,
			hsl(var(--hue) 50% 35%),
			hsl(calc(var(--hue) + 30) 45% 20%)
		);
		color: #fff;
	}

	.meta {
		display: flex;
		flex: 1;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
	}
</style>
