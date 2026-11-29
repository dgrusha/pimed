import { request } from './client';
import type {
	CreateUserInput,
	Credentials,
	Feature,
	FeatureKey,
	SetupInput,
	SetupStatus,
	User
} from './types';

export { ApiError, isApiError, onUnauthorized, UNREACHABLE_MESSAGE } from './client';
export type {
	CreateUserInput,
	Credentials,
	Feature,
	FeatureKey,
	Role,
	SetupInput,
	SetupStatus,
	User
} from './types';

// ── First-run setup ────────────────────────────────────
export function setupStatus(): Promise<SetupStatus> {
	return request<SetupStatus>('GET', '/setup/status');
}

export async function setup(input: SetupInput): Promise<User> {
	const { user } = await request<{ user: User }>('POST', '/setup', input, { allow401: true });
	return user;
}

// ── Authentication ─────────────────────────────────────
export async function login(input: Credentials): Promise<User> {
	// 401 here means wrong credentials, not an expired session.
	const { user } = await request<{ user: User }>('POST', '/auth/login', input, { allow401: true });
	return user;
}

export function logout(): Promise<void> {
	return request<void>('POST', '/auth/logout', {});
}

export async function me(): Promise<User> {
	// 401 here just means "not signed in" (startup probe).
	const { user } = await request<{ user: User }>('GET', '/auth/me', undefined, { allow401: true });
	return user;
}

/** Changes the signed-in user's password; their other sessions are signed out. */
export function changePassword(currentPassword: string, newPassword: string): Promise<void> {
	return request<void>('PUT', '/auth/password', { currentPassword, newPassword });
}

/** Signs out all of the signed-in user's sessions except the current one. */
export function revokeOtherSessions(): Promise<void> {
	return request<void>('DELETE', '/auth/sessions');
}

// ── Users (admin) ──────────────────────────────────────
export async function listUsers(): Promise<User[]> {
	const { users } = await request<{ users: User[] }>('GET', '/users');
	return users;
}

export async function createUser(input: CreateUserInput): Promise<User> {
	const { user } = await request<{ user: User }>('POST', '/users', input);
	return user;
}

export async function updateUser(id: number, input: { disabled: boolean }): Promise<User> {
	const { user } = await request<{ user: User }>('PATCH', `/users/${id}`, input);
	return user;
}

export function deleteUser(id: number): Promise<void> {
	return request<void>('DELETE', `/users/${id}`);
}

/** Sets a new password and signs the user out everywhere. */
export function resetPassword(id: number, password: string): Promise<void> {
	return request<void>('PUT', `/users/${id}/password`, { password });
}

/** Signs the user out everywhere. */
export function revokeSessions(id: number): Promise<void> {
	return request<void>('DELETE', `/users/${id}/sessions`);
}

// ── Features ───────────────────────────────────────────
export async function listFeatures(): Promise<Feature[]> {
	const { features } = await request<{ features: Feature[] }>('GET', '/features');
	return features;
}

export async function setFeatureEnabled(key: FeatureKey, enabled: boolean): Promise<Feature> {
	const { feature } = await request<{ feature: Feature }>('PATCH', `/features/${key}`, {
		enabled
	});
	return feature;
}
