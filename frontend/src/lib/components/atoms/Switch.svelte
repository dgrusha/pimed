<script lang="ts">
	/**
	 * Accessible on/off switch (`role="switch"`). Controlled: the parent owns `checked`
	 * and updates it from `onchange`. Space/Enter toggle it like any button.
	 * `busy` (e.g. a request in flight) ignores activation but keeps keyboard focus,
	 * unlike `disabled`, which removes the switch from the tab order.
	 */
	interface Props {
		checked: boolean;
		disabled?: boolean;
		busy?: boolean;
		/** Accessible name; or reference a visible label with `aria-labelledby`. */
		label?: string;
		'aria-labelledby'?: string;
		'aria-describedby'?: string;
		onchange?: (checked: boolean) => void;
	}

	let { checked, disabled = false, busy = false, label, onchange, ...rest }: Props = $props();
</script>

<button
	type="button"
	role="switch"
	class="switch"
	aria-checked={checked}
	aria-label={label}
	aria-disabled={busy || undefined}
	aria-busy={busy || undefined}
	{disabled}
	onclick={() => {
		if (!busy) onchange?.(!checked);
	}}
	{...rest}
>
	<span class="thumb" aria-hidden="true"></span>
</button>

<style>
	.switch {
		position: relative;
		flex: none;
		width: 51px;
		height: 31px;
		padding: 0;
		border: 1px solid var(--color-border);
		border-radius: var(--radius-full);
		background: var(--color-surface-strong);
		cursor: pointer;
		touch-action: manipulation;
		transition:
			background-color var(--duration-normal) var(--ease-standard),
			border-color var(--duration-normal) var(--ease-standard),
			opacity var(--duration-fast) var(--ease-standard);
	}

	.switch[aria-checked='true'] {
		background: var(--color-success);
		border-color: transparent;
	}

	.switch:disabled {
		cursor: not-allowed;
		opacity: 0.55;
	}

	.switch[aria-busy='true'] {
		cursor: progress;
		opacity: 0.7;
	}

	.switch:focus-visible {
		box-shadow: var(--focus-ring);
	}

	.thumb {
		position: absolute;
		top: 2px;
		left: 2px;
		width: 25px;
		height: 25px;
		border-radius: var(--radius-full);
		background: #fff;
		box-shadow: var(--shadow-sm);
		transition: transform var(--duration-normal) var(--ease-spring);
	}

	.switch[aria-checked='true'] .thumb {
		transform: translateX(20px);
	}
</style>
