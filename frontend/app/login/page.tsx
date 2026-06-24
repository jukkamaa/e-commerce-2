'use client';

import { useState } from 'react';
import { useRouter } from 'next/navigation';
import api from '@/lib/api';
import Link from 'next/link';
import { useAuth } from '@/context/AuthContext';

export default function LoginPage() {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [mfaToken, setMfaToken] = useState('');
  const [mfaCode, setMfaCode] = useState('');
  const [showMfa, setShowMfa] = useState(false);
  const [error, setError] = useState('');
  const router = useRouter();
  const { checkUser } = useAuth(); // Retrieve checkUser from context

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    try {
      // Kutsutaan Go-backendin login-reittiä
      const res = await api.post('/auth/login', { email, password });

      if (res.data?.mfa_pending) {
        setMfaToken(res.data.mfa_token);
        setShowMfa(true);
        return;
      }

      // Save the returned access token to subsequent API requests
      if (res.data?.access_token) {
        api.defaults.headers.common['Authorization'] = `Bearer ${res.data.access_token}`;
      }

      // Update the user session in the auth context
      await checkUser();

      // Onnistuneen kirjautumisen jälkeen ohjataan etusivulle tai profiiliin
      router.push('/');
      router.refresh(); // Päivitetään palvelinkomponentit (kuten Navbar)
    } catch (err: any) {
      const errorData = err.response?.data?.error;
      const errorMsg = typeof errorData === 'object' && errorData !== null
        ? (errorData.message || 'Login failed. Please check your credentials.')
        : (errorData || 'Login failed. Please check your credentials.');
      setError(errorMsg);
    }
  };

  const handleMfaSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    try {
      const res = await api.post('/auth/mfa/verify', {
        mfa_token: mfaToken,
        code: mfaCode,
      });

      if (res.data?.access_token) {
        api.defaults.headers.common['Authorization'] = `Bearer ${res.data.access_token}`;
      }

      await checkUser();
      router.push('/');
      router.refresh();
    } catch (err: any) {
      const errorData = err.response?.data?.error;
      const errorMsg = typeof errorData === 'object' && errorData !== null
        ? (errorData.message || 'Invalid 2FA code. Please try again.')
        : (errorData || 'Invalid 2FA code. Please try again.');
      setError(errorMsg);
    }
  };

  return (
    <div className="flex min-h-full flex-col justify-center px-6 py-12 lg:px-8">
      <div className="sm:mx-auto sm:w-full sm:max-w-sm text-center">
        <h2 className="text-2xl font-bold tracking-tight text-gray-900">
          {showMfa ? 'Two-Factor Authentication' : 'Sign in to your account'}
        </h2>
        {showMfa && (
          <p className="mt-2 text-sm text-gray-600">
            Enter the 6-digit verification code from your authenticator app to complete signing in.
          </p>
        )}
      </div>

      <div className="mt-10 sm:mx-auto sm:w-full sm:max-w-sm">
        {showMfa ? (
          <form className="space-y-6" onSubmit={handleMfaSubmit}>
            {error && <div className="text-red-500 text-sm bg-red-50 p-2 rounded">{error}</div>}

            <input
              type="text"
              placeholder="000 000"
              required
              maxLength={6}
              value={mfaCode}
              onChange={(e) => setMfaCode(e.target.value.replace(/\D/g, ''))}
              className="block w-full text-center tracking-widest text-lg font-mono rounded-md border-0 py-2.5 text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-blue-600 sm:text-sm sm:leading-6"
            />

            <button
              type="submit"
              className="flex w-full justify-center rounded-md bg-blue-600 px-3 py-1.5 text-sm font-semibold leading-6 text-white shadow-sm hover:bg-blue-500 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-600"
            >
              Verify code
            </button>

            <button
              type="button"
              onClick={() => {
                setShowMfa(false);
                setMfaCode('');
                setMfaToken('');
                setError('');
              }}
              className="flex w-full justify-center text-sm font-medium text-gray-600 hover:text-gray-500"
            >
              Back to sign in
            </button>
          </form>
        ) : (
          <form className="space-y-6" onSubmit={handleSubmit}>
            {error && <div className="text-red-500 text-sm bg-red-50 p-2 rounded">{error}</div>}

            <input
              type="email"
              placeholder="Email address"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="block w-full rounded-md border-0 py-1.5 text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-blue-600 sm:text-sm sm:leading-6"
            />

            <input
              type="password"
              placeholder="Password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="block w-full rounded-md border-0 py-1.5 text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-blue-600 sm:text-sm sm:leading-6"
            />

            <div className="text-sm text-right">
              <Link href="/forgot-password" className="font-semibold text-blue-600 hover:text-blue-500">
                Forgot password?
              </Link>
            </div>

            <button
              type="submit"
              className="flex w-full justify-center rounded-md bg-blue-600 px-3 py-1.5 text-sm font-semibold leading-6 text-white shadow-sm hover:bg-blue-500 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-600"
            >
              Sign in
            </button>
          </form>
        )}

        {!showMfa && (
          <>
            <div className="mt-6">
              <div className="relative">
                <div className="absolute inset-0 flex items-center" aria-hidden="true">
                  <div className="w-full border-t border-gray-200" />
                </div>
                <div className="relative flex justify-center text-sm font-medium leading-6">
                  <span className="bg-white px-6 text-gray-900">Or continue with</span>
                </div>
              </div>

              <div className="mt-6 gap-4">
                <a
                  href="/api/v1/auth/google/start"
                  className="flex w-full items-center justify-center gap-3 rounded-md bg-white px-3 py-2 text-sm font-semibold text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 hover:bg-gray-50 focus-visible:ring-transparent"
                >
                  <svg className="h-5 w-5" aria-hidden="true" viewBox="0 0 24 24">
                    <path
                      d="M12.0003 4.75C13.7703 4.75 15.3553 5.36002 16.6053 6.54998L20.0303 3.125C17.9502 1.19 15.2353 0 12.0003 0C7.31028 0 3.25527 2.69 1.28027 6.60998L5.27028 9.70498C6.21525 6.86002 8.87028 4.75 12.0003 4.75Z"
                      fill="#EA4335"
                    />
                    <path
                      d="M23.49 12.275C23.49 11.49 23.415 10.73 23.3 10H12V14.51H18.47C18.18 15.99 17.34 17.25 16.08 18.1L19.945 21.1C22.2 19.01 23.49 15.92 23.49 12.275Z"
                      fill="#4285F4"
                    />
                    <path
                      d="M5.26498 14.2949C5.02498 13.5699 4.88501 12.7999 4.88501 11.9999C4.88501 11.1999 5.01998 10.4299 5.26498 9.7049L1.275 6.60986C0.46 8.22986 0 10.0599 0 11.9999C0 13.9399 0.46 15.7699 1.28 17.3899L5.26498 14.2949Z"
                      fill="#FBBC05"
                    />
                    <path
                      d="M12.0004 24.0001C15.2404 24.0001 17.9654 22.935 19.9454 21.095L16.0804 18.095C15.0054 18.82 13.6204 19.245 12.0004 19.245C8.8704 19.245 6.21537 17.135 5.26538 14.29L1.27539 17.385C3.25539 21.31 7.3104 24.0001 12.0004 24.0001Z"
                      fill="#34A853"
                    />
                  </svg>
                  <span className="text-sm font-semibold leading-6">Google</span>
                </a>
              </div>
            </div>

            <p className="mt-10 text-center text-sm text-gray-500">
              Not a member?{' '}
              <Link href="/register" className="font-semibold leading-6 text-blue-600 hover:text-blue-500">
                Create an account
              </Link>
            </p>
          </>
        )}
      </div>
    </div>
  );
}