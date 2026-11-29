<script lang="ts">
	import { tick } from 'svelte';
	import { isApiError } from '$lib/api';
	import { validateConfirm, validatePassword } from '$lib/validation';
	import Button from '../atoms/Button.svelte';
	import FormField from '../molecules/FormField.svelte';
	import Alert from '../molecules/Alert.svelte';

	/**
	 * Form for changing your own password. The page performs the request and resolves
	 * `true` on success (the form then resets). Any thrown `ApiError` is mapped here
	 * (403 → inline "current password is incorrect", 429 → rate-limit message, others →
	 * form alert).
	 */
	interface Props {
		onsubmit: (currentPassword: string, newPassword: string) => Promise<boolean>;
	}

	let { onsubmit }: Props = $props();

	let current = $state('');
	let password = $state('');
	let confirm = $state('');
	let submitting = $state(false);
	let attempted = $state(false);
	/** The current password the server rejected; the error clears once it is edited. */
	let rejected = $state<string | null>(null);
	let formError = $state<string | null>(null);

	let currentError = $derived(
		rejected !== null && rejected === current
			? 'Current password is incorrect.'
			: attempted && !current
				? 'Enter your current password.'
				: null
	);
	let passwordError = $derived(attempted ? validatePassword(password) : null);
	let confirmError = $derived(attempted ? validateConfirm(password, confirm) : null);

	let form: HTMLFormElement;

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		if (submitting) return;
		attempted = true;
		formError = null;
		if (!current || validatePassword(password) || validateConfirm(password, confirm)) {
			form.querySelector<HTMLInputElement>('[aria-invalid="true"]')?.focus();
			return;
		}

		submitting = true;
		try {
			if (!(await onsubmit(current, password))) return;
			current = '';
			password = '';
			confirm = '';
			attempted = false;
			rejected = null;
		} catch (err) {
			if (isApiError(err, 403)) {
				rejected = current;
			} else if (isApiError(err, 429)) {
				formError = 'Too many attempts. Please wait a few minutes and try again.';
			} else {
				formError = err instanceof Error ? err.message : 'Could not change the password.';
			}
		} finally {
			submitting = false;
		}
		if (rejected !== null && rejected === current) {
			await tick(); // the field is enabled again
			form.querySelector<HTMLInputElement>('input[name="current-password"]')?.focus();
		}
	}
</script>

<form class="form" bind:this={form} onsubmit={handleSubmit} novalidate>
	<FormField
		label="Current password"
		name="current-password"
		type="password"
		bind:value={current}
		error={currentError}
		autocomplete="current-password"
		required
		disabled={submitting}
	/>

	<FormField
		label="New password"
		name="new-password"
		type="password"
		bind:value={password}
		error={passwordError}
		hint="At least 8 characters. Your other devices will be signed out."
		autocomplete="new-password"
		required
		disabled={submitting}
	/>

	<FormField
		label="Confirm new password"
		name="confirm-password"
		type="password"
		bind:value={confirm}
		error={confirmError}
		autocomplete="new-password"
		required
		disabled={submitting}
	/>

	{#if formError}
		<Alert kind="error">{formError}</Alert>
	{/if}

	<Button type="submit" block loading={submitting}>Change password</Button>
</form>

<style>
	.form {
		display: flex;
		flex-direction: column;
		gap: var(--space-3);
	}
</style>
