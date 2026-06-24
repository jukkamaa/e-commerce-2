"use client";

import {
    createContext,
    useContext,
    useState,
    useEffect,
    useCallback,
    useMemo,
    ReactNode,
} from "react";

// Injected Axios client configured with automatic request/response token interceptors.
import api from "@/lib/api";
import { User } from "@/types"; // Application-wide shared User TypeScript type definition.

// AuthContextType details the state variables and functions managed by the authentication provider.
type AuthContextType = {
    user: User | null;                          // The currently authenticated user profile object, or null.
    isLoading: boolean;                         // Boolean indicating if the initial session validity check is active.
    login: (userData: User) => void;            // Local setter function to set user state on successful login.
    logout: () => Promise<void>;                // Asynchronous function to clear auth state and revoke token cookies.
    checkUser: () => Promise<void>;             // Asynchronous check to fetch current user profile via `/me` endpoint.
    loginWithToken: (token: string) => Promise<void>; // Function to set a specific token into header and fetch profile.
};

// React context serving as the container for sharing auth state.
const AuthContext = createContext<AuthContextType | undefined>(undefined);

/**
 * AuthProvider component wraps children components, providing global authentication states,
 * session checkers, and authentication action dispatchers.
 * It mounts a listener to check session validity when the application first starts up.
 */
export function AuthProvider({ children }: { children: ReactNode }) {
    const [user, setUser] = useState<User | null>(null);
    const [isLoading, setIsLoading] = useState(true);

    /**
     * checkUser requests `/api/v1/me` to check if a valid session exists.
     * In case of expired access tokens, the Axios request interceptors will automatically trigger
     * a silent token rotation request `/refresh` to fetch a replacement token before resolving the request.
     */
    const checkUser = useCallback(async () => {
        try {
            // Retrieve user profile. The Axios instance has the "/api/v1" prefix configured by default.
            const { data } = await api.get("/me");
            setUser(data);
        } catch (error) {
            setUser(null);
        } finally {
            setIsLoading(false);
        }
    }, []);

    /**
     * Check the session status on application mount (first startup).
     * Prevents losing user login context when they refresh the browser page.
     */
    useEffect(() => {
        checkUser();
    }, [checkUser]);

    /**
     * login saves the authenticated user details inside the context state.
     */
    const login = useCallback((userData: User) => {
        setUser(userData);
    }, []);

    /**
     * logout executes an API post to the `/auth/logout` endpoint to clear the server-side session
     * and delete HTTP cookie tokens. It then clears local state and redirects to `/login`.
     */
    const logout = useCallback(async () => {
        try {
            await api.post("/auth/logout");
        } finally {
            setUser(null);
            window.location.href = "/login";
        }
    }, []);

    /**
     * loginWithToken sets a specific authorization token string inside the default Axios header
     * and fetches the user profile parameters to establish the session context.
     */
    const loginWithToken = useCallback(async (token: string) => {
        // Apply access token directly into common Axios header.
        api.defaults.headers.common['Authorization'] = `Bearer ${token}`;
        await checkUser();
    }, [checkUser]);

    // Memoize the context value payload to optimize React render performance.
    const value = useMemo(() => ({
        user,
        isLoading,
        login,
        logout,
        checkUser,
        loginWithToken,
    }), [user, isLoading, login, logout, checkUser, loginWithToken]);

    return (
        <AuthContext.Provider value={value}>
            {children}
        </AuthContext.Provider>
    );
}

/**
 * useAuth hook provides child components with access to authentication states and functions.
 * Throws a runtime error if consumed outside of an AuthProvider context wrapper.
 */
export function useAuth() {
    const context = useContext(AuthContext);
    if (!context) {
        throw new Error("useAuth must be used inside AuthProvider");
    }
    return context;
}