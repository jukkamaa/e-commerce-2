/**
 * This file implements an in-memory authentication state store.
 * Storing sensitive JWT tokens in standard JavaScript memory variables (rather than localStorage)
 * protects them against Cross-Site Scripting (XSS) extraction attacks.
 * State is lost on page reload, which triggers a background `/refresh` request.
 * Principle: Restrict key storage to memory to decrease the token leakage surface.
 */

// User models basic profile parameters used in client state.
export type User = {
    id: string;    // User UUID.
    role: string;  // User access role.
    email: string; // User email.
};

let accessToken: string | null = null;
let currentUser: User | null = null;

/**
 * setAccessToken stores the raw JWT access token inside client memory.
 */
export function setAccessToken(token: string) {
    accessToken = token;
}

/**
 * getAccessToken retrieves the current JWT access token for Axios headers.
 */
export function getAccessToken() {
    return accessToken;
}

/**
 * setCurrentUser stores the authenticated user profile object inside memory.
 */
export function setCurrentUser(user: User) {
    currentUser = user;
}

/**
 * getCurrentUser retrieves the currently stored user profile parameters.
 */
export function getCurrentUser() {
    return currentUser;
}

/**
 * clearAuth purges all authentication state. Triggered on user logout or session timeout.
 */
export function clearAuth() {
    accessToken = null;
    currentUser = null;
}