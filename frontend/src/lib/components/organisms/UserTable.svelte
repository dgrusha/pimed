<script lang="ts">
	import { tick } from 'svelte';
	import type { User } from '$lib/api';
	import Avatar from '../atoms/Avatar.svelte';
	import Badge from '../atoms/Badge.svelte';
	import Button from '../atoms/Button.svelte';
	import Icon from '../atoms/Icon.svelte';
	import UserActions from './UserActions.svelte';

	/**
	 * Accounts table. Every row except the signed-in user's has a "Manage" toggle that
	 * expands the admin actions below it (one row at a time).
	 */
	interface Props {
		users: User[];
		/** Id of the signed-in user, marked "you" (and not manageable here). */
		currentUserId?: number;
		/** Id of a row to highlight briefly (e.g. just created). */
		highlightId?: number | null;
		onsetdisabled: (user: User, disabled: boolean) => Promise<boolean>;
		onresetpassword: (user: User, password: string) => Promise<boolean>;
		onrevokesessions: (user: User) => Promise<boolean>;
		ondelete: (user: User) => Promise<boolean>;
	}

	let {
		users,
		currentUserId,
		highlightId = null,
		onsetdisabled,
		onresetpassword,
		onrevokesessions,
		ondelete
	}: Props = $props();

	let expandedId = $state<number | null>(null);
	const uid = $props.id();
	let wrap: HTMLDivElement;

	/** After a delete, focus the next manageable row's toggle (or the table). */
	async function handleDelete(user: User): Promise<boolean> {
		const index = users.findIndex((u) => u.id === user.id);
		const others = (list: User[]) => list.filter((u) => u.id !== user.id && u.id !== currentUserId);
		const next = others(users.slice(index + 1))[0] ?? others(users.slice(0, index)).at(-1);
		if (!(await ondelete(user))) return false;
		expandedId = null;
		await tick();
		const target = next && document.getElementById(`manage-${uid}-${next.id}`);
		(target ?? wrap).focus();
		return true;
	}

	const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' });

	function formatDate(iso: string): string {
		const d = new Date(iso);
		return Number.isNaN(d.getTime()) ? iso : dateFormat.format(d);
	}
</script>

<div class="wrap" bind:this={wrap} tabindex="-1">
	<table class="table">
		<caption class="visually-hidden">Users</caption>
		<thead>
			<tr>
				<th scope="col">User</th>
				<th scope="col">Role</th>
				<th scope="col" class="created">Created</th>
				<th scope="col"><span class="visually-hidden">Actions</span></th>
			</tr>
		</thead>
		<tbody>
			{#each users as user (user.id)}
				{@const expanded = expandedId === user.id}
				<tr class:highlight={user.id === highlightId} class:disabled={user.disabled} class:expanded>
					<td>
						<div class="user">
							<Avatar name={user.username} size={32} />
							<span class="name">{user.username}</span>
							{#if user.id === currentUserId}<span class="you">you</span>{/if}
							{#if user.disabled}<Badge tone="warning">Disabled</Badge>{/if}
						</div>
					</td>
					<td>
						<Badge tone={user.role === 'admin' ? 'accent' : 'neutral'}>
							{user.role === 'admin' ? 'Admin' : 'User'}
						</Badge>
					</td>
					<td class="created">
						<time datetime={user.createdAt}>{formatDate(user.createdAt)}</time>
					</td>
					<td class="manage">
						{#if user.id !== currentUserId}
							<Button
								id="manage-{uid}-{user.id}"
								variant="ghost"
								size="sm"
								aria-expanded={expanded}
								aria-controls="actions-{uid}-{user.id}"
								aria-label="Manage {user.username}"
								onclick={() => (expandedId = expanded ? null : user.id)}
							>
								<Icon name="sliders" size={16} />
								<span class="manage-label">Manage</span>
							</Button>
						{/if}
					</td>
				</tr>
				{#if expanded}
					<tr class="panel" id="actions-{uid}-{user.id}">
						<td colspan="4">
							<UserActions
								{user}
								{onsetdisabled}
								{onresetpassword}
								{onrevokesessions}
								ondelete={handleDelete}
							/>
						</td>
					</tr>
				{/if}
			{:else}
				<tr>
					<td colspan="4" class="empty">No users yet.</td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>

<style>
	.wrap {
		overflow-x: auto;
		-webkit-overflow-scrolling: touch;
	}

	.table {
		width: 100%;
		border-collapse: collapse;
		font-size: var(--text-sm);
	}

	th {
		padding: var(--space-2) var(--space-3);
		text-align: left;
		font-size: var(--text-xs);
		font-weight: var(--weight-semibold);
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--color-text-tertiary);
		border-bottom: 1px solid var(--color-border);
	}

	td {
		padding: var(--space-3);
		border-bottom: 1px solid rgba(255, 255, 255, 0.05);
		vertical-align: middle;
	}

	tbody tr {
		transition: background-color var(--duration-slow) var(--ease-out);
	}

	tbody tr:hover {
		background: rgba(255, 255, 255, 0.03);
	}

	tbody tr:last-child td {
		border-bottom: 0;
	}

	tr.highlight {
		background: var(--color-accent-soft);
	}

	tr.disabled .name {
		color: var(--color-text-secondary);
	}

	tr.expanded td {
		border-bottom: 0;
	}

	tr.panel,
	tr.panel:hover {
		background: rgba(255, 255, 255, 0.03);
	}

	tr.panel td {
		padding-top: 0;
	}

	.manage {
		width: 1%;
		text-align: right;
		white-space: nowrap;
	}

	.user {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
		min-width: 0;
	}

	.name {
		font-weight: var(--weight-semibold);
		word-break: break-all;
	}

	.you {
		font-size: var(--text-xs);
		color: var(--color-text-tertiary);
	}

	.created {
		white-space: nowrap;
		color: var(--color-text-secondary);
	}

	.empty {
		padding: var(--space-8) var(--space-3);
		text-align: center;
		color: var(--color-text-tertiary);
	}

	@media (max-width: 420px) {
		.created {
			display: none;
		}
		.manage-label {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip: rect(0 0 0 0);
			white-space: nowrap;
		}
	}
</style>
