"use client";

import { useEffect, useState, useRef, Suspense } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useAuth } from "@/context/AuthContext";

function CallbackContent() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { loginWithToken } = useAuth();
  const [error, setError] = useState<string | null>(null);
  const processedToken = useRef<string | null>(null);

  useEffect(() => {
    async function handleCallback() {
      const token = searchParams.get("access_token");

      if (!token) {
        setError("Missing access token");
        return;
      }

      // Prevent double execution
      if (processedToken.current === token) return;
      processedToken.current = token;

      try {
        await loginWithToken(token);
        router.replace("/");
      } catch (err) {
        setError("Login failed");
        processedToken.current = null; // Allow retry if failed
      }
    }

    handleCallback();
  }, [searchParams, router, loginWithToken]);

  if (error) {
    return <div>{error}</div>;
  }

  return <div>Signing you in…</div>;
}

export default function AuthCallbackPage() {
  return (
    <Suspense fallback={<div>Loading authentication...</div>}>
      <CallbackContent />
    </Suspense>
  );
}
