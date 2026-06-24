'use client';

import { useEffect, useState, Suspense } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';

function VerifyEmailContent() {
    const [status, setStatus] = useState<'loading' | 'success' | 'error'>('loading');
    const [message, setMessage] = useState('');
    const searchParams = useSearchParams();
    const router = useRouter();
    const token = searchParams?.get('token');

    useEffect(() => {
        if (!token) {
            setStatus('error');
            setMessage('No verification token provided.');
            return;
        }

        const verify = async () => {
            try {
                const res = await fetch(`/api/v1/auth/verify-email`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ token }),
                });

                if (!res.ok) {
                    const data = await res.json();
                    throw new Error(data.error || 'Failed to verify email');
                }

                setStatus('success');
                setMessage('Your email has been successfully verified! You can now log in.');
                setTimeout(() => {
                    router.push('/login');
                }, 3000);
            } catch (err: any) {
                setStatus('error');
                setMessage(err.message);
            }
        };

        verify();
    }, [token, router]);

    return (
        <div className="flex min-h-full flex-col justify-center px-6 py-12 lg:px-8 text-center">
            <h2 className="text-2xl font-bold tracking-tight text-gray-900 mb-4">Email Verification</h2>
            
            {status === 'loading' && (
                <p className="text-gray-600">Verifying your email, please wait...</p>
            )}

            {status === 'success' && (
                <div className="text-green-600">
                    <p className="font-semibold text-lg">{message}</p>
                    <p className="text-sm mt-4 text-gray-500">Redirecting to login...</p>
                </div>
            )}

            {status === 'error' && (
                <div className="text-red-500">
                    <p className="font-semibold text-lg">Verification Failed</p>
                    <p className="mt-2">{message}</p>
                    <div className="mt-6">
                        <Link href="/login" className="text-blue-600 hover:text-blue-500 font-semibold">
                            Back to login
                        </Link>
                    </div>
                </div>
            )}
        </div>
    );
}

export default function VerifyEmailPage() {
    return (
        <Suspense fallback={<div className="text-center mt-10">Loading...</div>}>
            <VerifyEmailContent />
        </Suspense>
    );
}
