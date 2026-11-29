<script lang="ts">
	import type { Snippet } from 'svelte';

	/**
	 * PS4-style horizontal row of tiles.
	 * - Left/Right (and Home/End) move focus between tiles; the focused tile scrolls into view.
	 * - Horizontally scrollable with scroll-snap on touch devices, plus a glassy
	 *   draggable scroller below the row when the tiles overflow.
	 * Children should render elements carrying the `data-tile` attribute (see Tile).
	 */
	interface Props {
		label: string;
		/** Content is still loading (sets `aria-busy`). */
		busy?: boolean;
		children: Snippet;
	}

	let { label, busy = false, children }: Props = $props();

	const headingId = $props.id();
	let row: HTMLElement;

	// ── Custom horizontal scroller (pointer aid; keyboard uses the arrow keys) ──
	const MIN_THUMB = 48;
	let trackWidth = $state(0);
	let visibleRatio = $state(1); // clientWidth / scrollWidth
	let progress = $state(0); // scrollLeft / max scrollLeft, 0..1
	let dragging = $state(false);

	let overflowing = $derived(visibleRatio < 0.999);
	let thumbWidth = $derived(Math.max(MIN_THUMB, trackWidth * visibleRatio));
	let thumbLeft = $derived(progress * Math.max(0, trackWidth - thumbWidth));

	function measure() {
		const max = row.scrollWidth - row.clientWidth;
		visibleRatio = row.scrollWidth > 0 ? row.clientWidth / row.scrollWidth : 1;
		progress = max > 0 ? row.scrollLeft / max : 0;
	}

	$effect(() => {
		measure();
		const resize = new ResizeObserver(measure);
		resize.observe(row);
		// Tiles are added/removed (e.g. after loading) without the row resizing.
		const mutations = new MutationObserver(measure);
		mutations.observe(row, { childList: true });
		return () => {
			resize.disconnect();
			mutations.disconnect();
		};
	});

	let dragStartX = 0;
	let dragStartScroll = 0;

	function startDrag(event: PointerEvent) {
		if (event.button !== 0) return;
		event.preventDefault();
		event.stopPropagation();
		(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
		dragging = true;
		dragStartX = event.clientX;
		dragStartScroll = row.scrollLeft;
		// Snapping would fight the drag; it is restored (and settles) on release.
		row.style.scrollSnapType = 'none';
	}

	function drag(event: PointerEvent) {
		if (!dragging) return;
		const free = trackWidth - thumbWidth;
		if (free <= 0) return;
		const max = row.scrollWidth - row.clientWidth;
		row.scrollLeft = dragStartScroll + ((event.clientX - dragStartX) / free) * max;
	}

	function endDrag() {
		if (!dragging) return;
		dragging = false;
		row.style.scrollSnapType = '';
	}

	/** Clicking the track (outside the thumb) pages one screen in that direction. */
	function pageTo(event: PointerEvent) {
		if (event.button !== 0) return;
		const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
		const direction = event.clientX - rect.left < thumbLeft ? -1 : 1;
		const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
		row.scrollBy({ left: direction * row.clientWidth * 0.8, behavior: reduce ? 'auto' : 'smooth' });
	}

	function tiles(): HTMLElement[] {
		return Array.from(row.querySelectorAll<HTMLElement>('[data-tile]'));
	}

	function handleKeydown(event: KeyboardEvent) {
		const items = tiles();
		const current = items.indexOf(document.activeElement as HTMLElement);
		if (current === -1) return;

		let next = current;
		switch (event.key) {
			case 'ArrowRight':
				next = Math.min(items.length - 1, current + 1);
				break;
			case 'ArrowLeft':
				next = Math.max(0, current - 1);
				break;
			case 'Home':
				next = 0;
				break;
			case 'End':
				next = items.length - 1;
				break;
			default:
				return;
		}
		event.preventDefault();
		if (next === current) return;

		const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
		items[next].focus({ preventScroll: true });
		items[next].scrollIntoView({
			behavior: reduce ? 'auto' : 'smooth',
			block: 'nearest',
			inline: 'center'
		});
	}
</script>

<section class="section" aria-labelledby="row-{headingId}">
	<h2 id="row-{headingId}" class="label">{label}</h2>
	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<ul
		class="row"
		bind:this={row}
		aria-busy={busy || undefined}
		onkeydown={handleKeydown}
		onscroll={measure}
	>
		{@render children()}
	</ul>
	<!-- Pointer-only aid, hidden from assistive tech: the row itself stays scrollable
	     by touch, wheel and trackpad, and tiles are reachable with the arrow keys. -->
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<div
		class={['scroller', { visible: overflowing, dragging }]}
		aria-hidden="true"
		bind:clientWidth={trackWidth}
		onpointerdown={pageTo}
	>
		<div
			class="thumb"
			style:width="{thumbWidth}px"
			style:transform="translateX({thumbLeft}px)"
			onpointerdown={startDrag}
			onpointermove={drag}
			onpointerup={endDrag}
			onpointercancel={endDrag}
		></div>
	</div>
</section>

<style>
	.section {
		display: flex;
		flex-direction: column;
		gap: var(--space-3);
	}

	.label {
		padding: 0 var(--gutter, var(--space-4));
		font-size: var(--text-sm);
		font-weight: var(--weight-semibold);
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--color-text-tertiary);
	}

	.row {
		display: grid;
		grid-auto-flow: column;
		grid-auto-columns: clamp(180px, 44vw, 240px);
		gap: var(--space-4);
		margin: 0;
		/* Vertical padding leaves room for the focus scale + glow. */
		padding: var(--space-5) var(--gutter, var(--space-4)) var(--space-8);
		list-style: none;
		overflow-x: auto;
		overscroll-behavior-x: contain;
		scroll-snap-type: x mandatory;
		scroll-padding-inline: var(--gutter, var(--space-4));
		scrollbar-width: none;
		-webkit-overflow-scrolling: touch;
	}

	.row::-webkit-scrollbar {
		display: none;
	}

	.row > :global(li) {
		scroll-snap-align: start;
	}

	/* Glassy track; the 20px box is the hit area, the visible bar is ::before. */
	.scroller {
		position: relative;
		height: 20px;
		/* Sit inside the row's bottom padding (kept for the focus glow). */
		margin: calc(var(--space-6) * -1) var(--gutter, var(--space-4)) 0;
		opacity: 0;
		pointer-events: none;
		cursor: pointer;
		touch-action: none;
		transition: opacity var(--duration-normal) var(--ease-out);
	}

	.scroller.visible {
		opacity: 1;
		pointer-events: auto;
	}

	.scroller::before {
		content: '';
		position: absolute;
		inset: 7px 0;
		border-radius: var(--radius-full);
		background: rgba(255, 255, 255, 0.06);
		box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.06);
		-webkit-backdrop-filter: blur(var(--blur-sm));
		backdrop-filter: blur(var(--blur-sm));
		transition: inset var(--duration-fast) var(--ease-out);
	}

	.thumb {
		position: absolute;
		top: 7px;
		bottom: 7px;
		left: 0;
		border-radius: var(--radius-full);
		background: linear-gradient(90deg, rgba(255, 255, 255, 0.28), rgba(255, 255, 255, 0.4));
		box-shadow:
			inset 0 0 0 1px rgba(255, 255, 255, 0.18),
			0 2px 10px rgba(0, 0, 0, 0.35);
		cursor: grab;
		transition:
			top var(--duration-fast) var(--ease-out),
			bottom var(--duration-fast) var(--ease-out),
			background var(--duration-fast) var(--ease-out);
	}

	/* Grow and brighten on hover / while dragging. */
	.scroller:hover::before,
	.scroller.dragging::before {
		inset: 5px 0;
	}

	.scroller:hover .thumb,
	.scroller.dragging .thumb {
		top: 5px;
		bottom: 5px;
		background: linear-gradient(90deg, rgba(255, 255, 255, 0.45), rgba(255, 255, 255, 0.6));
	}

	.scroller.dragging .thumb {
		cursor: grabbing;
	}
</style>
