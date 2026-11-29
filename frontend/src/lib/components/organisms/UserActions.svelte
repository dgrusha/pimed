<script lang="ts">
	import { tick } from 'svelte';
	import type { User } from '$lib/api';
	import { validateConfirm, validatePassword } from '$lib/validation';
	import Button from '../atoms/Button.svelte';
	import Icon from '../atoms/Icon.svelte';
	import FormField from '../molecules/FormField.svelte';

	/**
	 * Admin actions for one (other) account: disable/enable, reset password, sign out
	 * everywhere and delete (two-step confirmation). The page performs the requests and
	 * reports errors; each callback resolves `true` on success. One action runs at a time.
	 */
	interface Props {
		user: User;
		onsetdisabled: (user: User, disabled: boolean) => Promise<boolean>;
		onresetpassword: (user: User, password: string) => Promise<boolean>;
		onrevokesessions: (user: User) => Promise<boolean>;
		ondelete: (user: User) => Promise<boolean>;
	}

	let { user, onsetdisabled, onresetpassword, onrevokesessions, ondelete }: Props = $props();

	type Action = 'disable' | 'reset' | 'revoke' | 'delete';
	type Panel = 'none' | 'reset' | 'delete';

	/** Clicks on "Confirm delete" this soon after "Delete" are ignored (double clicks). */
	const CONFIRM_DELAY_MS = 400;

	let busy = $state<Action | null>(null);
	let panel = $state<Panel>('none');
	let password = $state('');
	let confirm = $state('');
	let attempted = $state(false);
	let deleteOpenedAt = 0;

	let passwordError = $derived(attempted ? validatePassword(password) : null);
	let confirmError = $derived(attempted ? validateConfirm(password, confirm) : null);

	let root: HTMLDivElement;
	const uid = $props.id();

	async function run(action: Action, fn: () => Promise<boolean>): Promise<boolean> {
		if (busy) return false;
		busy = action;
		try {
			return await fn();
		} finally {
			busy = null;
		}
	}

	async function focus(selector: string) {
		await tick();
		root?.querySelector<HTMLElement>(selector)?.focus();
	}

	function open(next: Exclude<Panel, 'none'>) {
		panel = next;
		password = '';
		confirm = '';
		attempted = false;
		if (next === 'delete') {
			deleteOpenedAt = performance.now();
			focus('.cancel-delete'); // never the destructive button
		} else {
			focus('input');
		}
	}

	/** Closes the open panel and returns focus to the button that opened it. */
	function close() {
		const toggle = panel === 'reset' ? '.reset-toggle' : '.delete-toggle';
		panel = 'none';
		focus(toggle);
	}

	function confirmDelete() {
		if (performance.now() - deleteOpenedAt < CONFIRM_DELAY_MS) return;
		run('delete', () => ondelete(user));
	}

	async function handleReset(event: SubmitEvent) {
		event.preventDefault();
		attempted = true;
		if (validatePassword(password) || validateConfirm(password, confirm)) {
			root.querySelector<HTMLInputElement>('[aria-invalid="true"]')?.focus();
			return;
		}
		if (await run('reset', () => onresetpassword(user, password))) close();
	}
</script>

<div class="actions" bind:this={root}>
	<div class="buttons">
		<Button
			variant="secondary"
			size="sm"
			loading={busy === 'disable'}
			disabled={busy !== null}
			onclick={() => run('disable', () => onsetdisabled(user, !user.disabled))}
		>
			<Icon name={user.disabled ? 'check' : 'lock'} size={16} />
			{user.disabled ? 'Enable' : 'Disable'}
		</Button>
		<Button
			variant="secondary"
			size="sm"
			class="reset-toggle"
			disabled={busy !== null}
			aria-expanded={panel === 'reset'}
			aria-controls="reset-{uid}"
			onclick={() => (panel === 'reset' ? close() : open('reset'))}
		>
			<Icon name="refresh" size={16} />
			Reset password
		</Button>
		{#if !user.disabled}
			<!-- A disabled account has no sessions left. -->
			<Button
				variant="secondary"
				size="sm"
				loading={busy === 'revoke'}
				disabled={busy !== null}
				onclick={() => run('revoke', () => onrevokesessions(user))}
			>
				<Icon name="logout" size={16} />
				Sign out everywhere
			</Button>
		{/if}
		<Button
			variant="danger"
			size="sm"
			class="delete-toggle"
			disabled={busy !== null}
			aria-expanded={panel === 'delete'}
			aria-controls="delete-{uid}"
			onclick={() => (panel === 'delete' ? close() : open('delete'))}
		>
			<Icon name="x" size={16} />
			Delete
		</Button>
	</div>

	{#if panel === 'delete'}
		<div class="confirm" id="delete-{uid}" role="group" aria-labelledby="delete-{uid}-text">
			<p class="warning" id="delete-{uid}-text">
				Delete “{user.username}” for good? This cannot be undone.
			</p>
			<div class="buttons">
				<Button
					variant="ghost"
					size="sm"
					class="cancel-delete"
					disabled={busy !== null}
					onclick={close}
				>
					Cancel
				</Button>
				<Button
					variant="danger"
					size="sm"
					loading={busy === 'delete'}
					disabled={busy !== null}
					onclick={confirmDelete}
				>
					Confirm delete
				</Button>
			</div>
		</div>
	{/if}

	{#if panel === 'reset'}
		<form class="reset" id="reset-{uid}" onsubmit={handleReset} novalidate>
			<FormField
				label="New password for {user.username}"
				name="reset-password"
				type="password"
				bind:value={password}
				error={passwordError}
				hint="At least 8 characters. Signs {user.username} out everywhere."
				autocomplete="new-password"
				required
				disabled={busy !== null}
			/>
			<FormField
				label="Confirm password"
				name="reset-confirm"
				type="password"
				bind:value={confirm}
				error={confirmError}
				autocomplete="new-password"
				required
				disabled={busy !== null}
			/>
			<div class="buttons">
				<Button type="submit" size="sm" loading={busy === 'reset'} disabled={busy !== null}>
					Set password
				</Button>
				<Button variant="ghost" size="sm" disabled={busy !== null} onclick={close}>Cancel</Button>
			</div>
		</form>
	{/if}
</div>

<style>
	.actions {
		display: flex;
		flex-direction: column;
		gap: var(--space-3);
	}

	.buttons {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}

	.confirm {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		padding: var(--space-3);
		border: 1px solid rgba(255, 90, 95, 0.32);
		border-radius: var(--radius-md);
		background: var(--color-danger-soft);
	}

	.warning {
		font-size: var(--text-sm);
		color: var(--color-text);
	}

	.reset {
		display: flex;
		flex-direction: column;
		gap: var(--space-3);
		max-width: 420px;
	}
</style>
