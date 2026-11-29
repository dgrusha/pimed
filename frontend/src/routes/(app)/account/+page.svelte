<script lang="ts">
	import * as api from '$lib/api';
	import { auth } from '$lib/stores/auth.svelte';
	import { toasts } from '$lib/stores/toast.svelte';
	import Button from '$lib/components/atoms/Button.svelte';
	import Heading from '$lib/components/atoms/Heading.svelte';
	import Icon from '$lib/components/atoms/Icon.svelte';
	import Text from '$lib/components/atoms/Text.svelte';
	import Card from '$lib/components/molecules/Card.svelte';
	import ChangePasswordForm from '$lib/components/organisms/ChangePasswordForm.svelte';

	let revoking = $state(false);

	/** Resolves true once changed; other failures are thrown to the form (401 is handled centrally). */
	async function handleChangePassword(currentPassword: string, newPassword: string) {
		try {
			await api.changePassword(currentPassword, newPassword);
		} catch (err) {
			if (api.isApiError(err, 401)) return false; // signed out; the guard redirects
			throw err;
		}
		toasts.success('Password changed. Your other devices were signed out.');
		return true;
	}

	async function handleRevoke() {
		revoking = true;
		try {
			await api.revokeOtherSessions();
			toasts.success('Signed out of all other devices.');
		} catch (err) {
			if (!api.isApiError(err, 401)) {
				toasts.error(err instanceof Error ? err.message : 'Could not sign out other devices.');
			}
		} finally {
			revoking = false;
		}
	}
</script>

<svelte:head>
	<title>Account · PiMed</title>
</svelte:head>

<div class="page">
	<header class="header">
		<a class="back" href="/">
			<Icon name="chevron-right" size={16} class="flip" />
			Home
		</a>
		<Heading level={1} size="xl">Account</Heading>
		<Text tone="secondary">Signed in as {auth.user?.username}.</Text>
	</header>

	<div class="grid">
		<Card as="section" padding="md" aria-labelledby="password-heading">
			<div class="card-head">
				<Heading level={2} size="md" id="password-heading">Change password</Heading>
			</div>
			<ChangePasswordForm onsubmit={handleChangePassword} />
		</Card>

		<Card as="section" padding="md" aria-labelledby="devices-heading">
			<div class="card-head">
				<Heading level={2} size="md" id="devices-heading">Devices</Heading>
			</div>
			<div class="devices">
				<Text size="sm" tone="secondary">
					Lost a phone or signed in on a shared computer? Sign out everywhere except on this device.
				</Text>
				<Button variant="secondary" loading={revoking} onclick={handleRevoke}>
					<Icon name="logout" size={18} />
					Sign out other devices
				</Button>
			</div>
		</Card>
	</div>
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

	.grid {
		display: grid;
		gap: var(--space-5);
		align-items: start;
	}

	@media (min-width: 900px) {
		.grid {
			grid-template-columns: minmax(0, 1.2fr) minmax(280px, 1fr);
		}
	}

	.card-head {
		margin-bottom: var(--space-4);
	}

	.devices {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: var(--space-4);
	}
</style>
