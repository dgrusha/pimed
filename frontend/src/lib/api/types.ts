/** Types mirroring docs/api.md (v0). */

export type Role = 'admin' | 'user';

export interface User {
	id: number;
	username: string;
	role: Role;
	/** RFC 3339 timestamp. */
	createdAt: string;
	/** Disabled accounts cannot sign in. */
	disabled: boolean;
}

export interface Credentials {
	username: string;
	password: string;
}

export interface SetupInput extends Credentials {
	/** One-time code printed by the installer / server log. */
	setupCode: string;
}

export interface CreateUserInput extends Credentials {
	role?: Role;
}

export interface SetupStatus {
	needsSetup: boolean;
}

export type FeatureKey = 'files' | 'videos' | 'music' | 'devices' | 'console';

export interface Feature {
	key: FeatureKey;
	/** Implemented in this build. */
	available: boolean;
	/** Admin toggle. */
	enabled: boolean;
}
