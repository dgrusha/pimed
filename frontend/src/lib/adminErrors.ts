/** Shared error handling for pages calling admin-only endpoints. */
import { goto } from '$app/navigation';
import { isApiError } from '$lib/api';
import { toasts } from '$lib/stores/toast.svelte';

/**
 * Handles auth failures of an admin API call. Returns true when `err` was a 401 or
 * 403 and the caller must not report it again:
 * - 401: the API client has already expired the session (the guard redirects to login);
 * - 403: the user is no longer an admin, so show a toast and go home.
 */
export function handleAdminAuthError(err: unknown): boolean {
	if (isApiError(err, 401)) return true;
	if (isApiError(err, 403)) {
		toasts.error('You need administrator rights for that.');
		goto('/', { replaceState: true });
		return true;
	}
	return false;
}
