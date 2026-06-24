"use client";

import { useEffect, useState } from "react";
import { getCurrentUser, User, clearAuth } from "@/lib/auth";
import { useRouter } from "next/navigation";

export default function DashboardPage() {
    const [user, setUser] = useState<User | null>(null);
    const router = useRouter();

    useEffect(() => {
        const u = getCurrentUser();
        if (!u) {
            router.replace("/");
            return;
        }
        setUser(u);
    }, [router]);

    if (!user) return <div>Loading...</div>;

    return (
        <div style={{ padding: "2rem" }}>
            <h1>Dashboard</h1>
            <p>Welcome back, <strong>{user.email}</strong>!</p>
            <p>Your role is: {user.role}</p>

            <button 
                onClick={() => {
                    clearAuth();
                    router.replace("/");
                }}
                style={{ marginTop: "20px", padding: "10px 20px", cursor: "pointer" }}
            >
                Logout
            </button>
        </div>
    );
}
