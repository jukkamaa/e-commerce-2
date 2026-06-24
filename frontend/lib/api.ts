import axios from 'axios';

/**
 * Axios instance 'api' is used for CLIENT-SIDE requests.
 * It automatically includes Credentials (cookies) and implements an interceptor
 * for silent access token rotation (refreshing the token when it expires).
 */
const api = axios.create({
    // Important: Use the /api/v1 prefix to match the backend router.
    // In local dev, this is mapped and proxy-rewritten via Next.js configuration.
    baseURL: '/api/v1',
    withCredentials: true, // Sends HttpOnly session cookies (such as refresh_token) on requests.
});

export default api;

/**
 * apiFetch is a server-side fetch wrapper for use in Next.js Server Components.
 * Note: Axios response interceptors do NOT run during server-side execution.
 * Access tokens must be retrieved from cookies and passed manually in this helper.
 */
const API_BASE_URL = `${process.env.INTERNAL_API_URL || process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080'}/api/v1`;

/**
 * apiFetch executes native fetch requests on the server-side.
 * @param path - API path suffix (e.g. "/products").
 * @param options - Request options (headers, method, etc.).
 * @param accessToken - Optional JWT access token passed from Page server context.
 */
export async function apiFetch(
    path: string,
    options: RequestInit = {},
    accessToken?: string
) {
    return fetch(`${API_BASE_URL}${path}`, {
        ...options,
        credentials: "include", // Essential to forward refresh cookies from the browser to the backend.
        headers: {
            "Content-Type": "application/json",
            ...(accessToken ? { Authorization: `Bearer ${accessToken}` } : {}),
            ...options.headers,
        }
    });
}

// Variables for managing the refresh token state machine and avoiding race conditions.
let isRefreshing = false; // Flag to check if a token rotation request is already in-flight.
let failedQueue: Array<{ resolve: (token: string) => void; reject: (error: any) => void }> = []; // Queue of requests waiting for the new token.

/**
 * processQueue resolves or rejects all HTTP requests currently waiting for token rotation.
 * @param error - The token refresh failure error, if any.
 * @param token - The newly generated access token.
 */
const processQueue = (error: any, token: string | null = null) => {
    failedQueue.forEach((prom) => {
        if (error) {
            prom.reject(error);
        } else {
            prom.resolve(token as string);
        }
    });

    failedQueue = [];
};

/**
 * Axios Response Interceptor.
 * Principle: Automatically catches 401 Unauthorized responses due to expired access tokens,
 * pauses the request queue, invokes the `/auth/refresh` endpoint to acquire a fresh access token,
 * updates configuration headers, and transparently retries the failed requests.
 */
api.interceptors.response.use(
    (response) => response,
    async (error) => {
        const originalRequest = error.config;

        // If 401 Unauthorized, the request has not been retried yet, and the request is not the refresh endpoint...
        if (error.response?.status === 401 && !originalRequest._retry && originalRequest.url !== '/auth/refresh') {
            
            if (isRefreshing) {
                // If a refresh is already in progress, put this request in a queue.
                // It will resolve once the refresh completes, then retry with the new token.
                return new Promise(function (resolve, reject) {
                    failedQueue.push({ resolve, reject });
                })
                    .then((token) => {
                        originalRequest.headers['Authorization'] = 'Bearer ' + token;
                        return api(originalRequest);
                    })
                    .catch((err) => {
                        return Promise.reject(err);
                    });
            }

            originalRequest._retry = true;
            isRefreshing = true;

            try {
                // 1. Call the refresh endpoint to obtain a new access token (backend sets a rotated refresh cookie).
                const { data } = await axios.post(
                    '/auth/refresh',
                    {},
                    { baseURL: '/api/v1', withCredentials: true }
                );

                const newAccessToken = data.access_token;

                // 2. Update the default authorization header for future requests.
                api.defaults.headers.common['Authorization'] = `Bearer ${newAccessToken}`;

                // 3. Process queued requests with the new token.
                processQueue(null, newAccessToken);

                // 4. Retry the original failed request using the new access token.
                originalRequest.headers['Authorization'] = `Bearer ${newAccessToken}`;
                return api(originalRequest);
            } catch (refreshError) {
                // If the refresh call itself fails, reject the queue and bubble the error.
                // AuthContext will catch this failure and clear the local user context.
                processQueue(refreshError, null);
                return Promise.reject(refreshError);
            } finally {
                isRefreshing = false;
            }
        }
        return Promise.reject(error);
    }
);