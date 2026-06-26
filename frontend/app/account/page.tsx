"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useAuth } from "@/context/AuthContext";
import api from "@/lib/api";
import { generateTraceparent } from "@/lib/telemetry";
import { Address } from "@/types";
import { loadStripe } from "@stripe/stripe-js";
import { Elements, CardElement, useStripe, useElements } from "@stripe/react-stripe-js";

// Initialize Stripe Promise for client-side payment confirmation
const stripePromise = loadStripe(process.env.NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY || "");

type TabName = "profile" | "security" | "orders" | "addresses";

export default function AccountPage() {
    const { user, isLoading, checkUser } = useAuth();
    const router = useRouter();
    const [activeTab, setActiveTab] = useState<TabName>("profile");

    // Saved Addresses States
    const [addresses, setAddresses] = useState<Address[]>([]);
    const [addressesLoading, setAddressesLoading] = useState(false);
    const [showAddressForm, setShowAddressForm] = useState(false);
    const [editingAddress, setEditingAddress] = useState<Address | null>(null);

    // Address Form Inputs
    const [formFullName, setFormFullName] = useState("");
    const [formLine1, setFormLine1] = useState("");
    const [formLine2, setFormLine2] = useState("");
    const [formCity, setFormCity] = useState("");
    const [formRegion, setFormRegion] = useState("");
    const [formPostalCode, setFormPostalCode] = useState("");
    const [formCountry, setFormCountry] = useState("FI");
    const [formPhone, setFormPhone] = useState("");

    // 2FA Setup state
    const [totpSecret, setTotpSecret] = useState("");
    const [totpUrl, setTotpUrl] = useState("");
    const [totpStep, setTotpStep] = useState<"idle" | "verify">("idle");
    const [verificationCode, setVerificationCode] = useState("");
    
    // 2FA Disable state
    const [showDisableForm, setShowDisableForm] = useState(false);
    const [disablePassword, setDisablePassword] = useState("");

    // Message states
    const [successMsg, setSuccessMsg] = useState("");
    const [errorMsg, setErrorMsg] = useState("");
    const [actionLoading, setActionLoading] = useState(false);

    // E-Commerce Order History States
    const [orders, setOrders] = useState<any[]>([]); // User orders list
    const [ordersLoading, setOrdersLoading] = useState(false); // Orders fetch loading indicator
    const [expandedOrderId, setExpandedOrderId] = useState<string | null>(null); // Active expanded order ID
    const [expandedOrderDetails, setExpandedOrderDetails] = useState<any | null>(null); // Deep details of expanded order
    const [detailsLoading, setDetailsLoading] = useState(false); // Details fetch loading indicator
    const [retryLoading, setRetryLoading] = useState(false); // Payment retry reset loading state
    const [statusFilter, setStatusFilter] = useState("ALL"); // Order status filter
    const [sortByDate, setSortByDate] = useState("desc"); // Order date sorting direction

    // fetchOrders queries e-commerce backend API to retrieve all orders matching current user
    const fetchOrders = async () => {
        setOrdersLoading(true);
        try {
            const { data } = await api.get("/orders");
            setOrders(data || []);
        } catch (err: any) {
            console.error("Failed to load e-commerce orders:", err);
            setErrorMsg(err.response?.data?.error || "Failed to retrieve order history.");
        } finally {
            setOrdersLoading(false);
        }
    };

    // fetchOrderDetails retrieves full details (billing address, items, Stripe client secret) for a specific order
    const fetchOrderDetails = async (orderId: string) => {
        setDetailsLoading(true);
        try {
            const { data } = await api.get(`/orders/${orderId}`);
            setExpandedOrderDetails(data);
        } catch (err: any) {
            console.error("Failed to load order details:", err);
            setErrorMsg(err.response?.data?.error || "Failed to load order details.");
        } finally {
            setDetailsLoading(false);
        }
    };

    // handleCancelOrder triggers self-service order cancellation on eligible e-commerce orders
    const handleCancelOrder = async (orderId: string) => {
        if (!confirm("Are you sure you want to cancel this order? This action cannot be undone.")) return;
        clearMessages();
        setActionLoading(true);
        try {
            await api.post(`/orders/${orderId}/cancel`);
            setSuccessMsg("Order cancelled successfully! Stock quantities have been released.");
            await fetchOrders(); // Refresh status in list
            if (expandedOrderId === orderId) {
                await fetchOrderDetails(orderId); // Refresh expanded panel details
            }
        } catch (err: any) {
            setErrorMsg(err.response?.data?.error || "Failed to cancel e-commerce order.");
        } finally {
            setActionLoading(false);
        }
    };

    // handleInitiateRetry resets PAYMENT_FAILED orders back to PENDING_PAYMENT to allow Stripe checkout retries
    const handleInitiateRetry = async (orderId: string) => {
        setRetryLoading(true);
        clearMessages();
        try {
            // First transition order state back to PENDING_PAYMENT per e-commerce state diagram rules
            await api.patch(`/orders/${orderId}/status`, { status: "PENDING_PAYMENT" });
            // Retrieve fresh details with Stripe client secret
            await fetchOrderDetails(orderId);
            setSuccessMsg("Ready to retry payment. Enter your card details below.");
        } catch (err: any) {
            setErrorMsg(err.response?.data?.error || "Failed to reset payment state.");
        } finally {
            setRetryLoading(false);
        }
    };

    // Load orders when active tab switches to orders
    useEffect(() => {
        if (activeTab === "orders") {
            fetchOrders();
            setExpandedOrderId(null);
            setExpandedOrderDetails(null);
        }
    }, [activeTab]);


    const fetchAddresses = async () => {
        setAddressesLoading(true);
        try {
            const { data } = await api.get("/addresses");
            setAddresses(data || []);
        } catch (err: any) {
            console.error("Failed to fetch addresses:", err);
        } finally {
            setAddressesLoading(false);
        }
    };

    useEffect(() => {
        if (activeTab === "addresses") {
            fetchAddresses();
        }
    }, [activeTab]);

    const resetAddressForm = () => {
        setEditingAddress(null);
        setFormFullName("");
        setFormLine1("");
        setFormLine2("");
        setFormCity("");
        setFormRegion("");
        setFormPostalCode("");
        setFormCountry("FI");
        setFormPhone("");
        setShowAddressForm(false);
    };

    const handleEditAddress = (addr: Address) => {
        setEditingAddress(addr);
        setFormFullName(addr.full_name);
        setFormLine1(addr.line1);
        setFormLine2(addr.line2 || "");
        setFormCity(addr.city);
        setFormRegion(addr.region || "");
        setFormPostalCode(addr.postal_code);
        setFormCountry(addr.country);
        setFormPhone(addr.phone || "");
        setShowAddressForm(true);
        clearMessages();
    };

    const handleSaveAddress = async (e: React.FormEvent) => {
        e.preventDefault();
        clearMessages();
        setActionLoading(true);

        const payload = {
            full_name: formFullName,
            line1: formLine1,
            line2: formLine2 || undefined,
            city: formCity,
            region: formRegion || undefined,
            postal_code: formPostalCode,
            country: formCountry,
            phone: formPhone || undefined,
        };

        try {
            if (editingAddress?.id) {
                await api.put(`/addresses/${editingAddress.id}`, payload);
                setSuccessMsg("Address updated successfully!");
            } else {
                await api.post("/addresses", payload);
                setSuccessMsg("Address added successfully!");
            }
            resetAddressForm();
            await fetchAddresses();
        } catch (err: any) {
            const errMsg = err.response?.data?.error || "Failed to save address.";
            setErrorMsg(errMsg);
        } finally {
            setActionLoading(false);
        }
    };

    const handleDeleteAddress = async (id: string) => {
        if (!confirm("Are you sure you want to delete this address?")) return;
        clearMessages();
        setActionLoading(true);
        try {
            await api.delete(`/addresses/${id}`);
            setSuccessMsg("Address deleted successfully!");
            await fetchAddresses();
        } catch (err: any) {
            setErrorMsg(err.response?.data?.error || "Failed to delete address.");
        } finally {
            setActionLoading(false);
        }
    };

    useEffect(() => {
        if (!isLoading && !user) {
            router.replace("/login");
        }
    }, [user, isLoading, router]);

    const clearMessages = () => {
        setSuccessMsg("");
        setErrorMsg("");
    };

    const handleStart2FA = async () => {
        clearMessages();
        setActionLoading(true);
        try {
            const { data } = await api.post("/users/2fa/setup");
            setTotpSecret(data.secret);
            setTotpUrl(data.otpauth_url);
            setTotpStep("verify");
        } catch (err: any) {
            const errorData = err.response?.data?.error;
            const errorMsg = typeof errorData === 'object' && errorData !== null
                ? (errorData.message || "Failed to initialize 2FA setup.")
                : (errorData || "Failed to initialize 2FA setup.");
            setErrorMsg(errorMsg);
        } finally {
            setActionLoading(false);
        }
    };

    const handleVerify2FA = async (e: React.FormEvent) => {
        e.preventDefault();
        clearMessages();
        setActionLoading(true);
        try {
            await api.post("/users/2fa/verify", { code: verificationCode });
            setSuccessMsg("Two-Factor Authentication (2FA) is now enabled on your account!");
            setTotpStep("idle");
            setTotpSecret("");
            setTotpUrl("");
            setVerificationCode("");
            await checkUser(); // Refresh user state in AuthContext
        } catch (err: any) {
            const errorData = err.response?.data?.error;
            const errorMsg = typeof errorData === 'object' && errorData !== null
                ? (errorData.message || "Incorrect code. Please try again.")
                : (errorData || "Incorrect code. Please try again.");
            setErrorMsg(errorMsg);
        } finally {
            setActionLoading(false);
        }
    };

    const handleDisable2FA = async (e: React.FormEvent) => {
        e.preventDefault();
        clearMessages();
        setActionLoading(true);
        try {
            await api.post("/users/2fa/disable", { password: disablePassword });
            setSuccessMsg("Two-Factor Authentication (2FA) has been disabled.");
            setShowDisableForm(false);
            setDisablePassword("");
            await checkUser();
        } catch (err: any) {
            const errorData = err.response?.data?.error;
            const errorMsg = typeof errorData === 'object' && errorData !== null
                ? (errorData.message || "Incorrect password. Failed to disable 2FA.")
                : (errorData || "Incorrect password. Failed to disable 2FA.");
            setErrorMsg(errorMsg);
        } finally {
            setActionLoading(false);
        }
    };

    if (isLoading || !user) {
        return (
            <div className="flex min-h-screen items-center justify-center bg-gray-50">
                <div className="text-center">
                    <div className="h-10 w-10 animate-spin rounded-full border-4 border-blue-600 border-t-transparent mx-auto"></div>
                    <p className="mt-4 text-gray-600 font-medium">Loading your profile...</p>
                </div>
            </div>
        );
    }

    return (
        <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-10 min-h-screen">
            <div className="mb-8">
                <h1 className="text-3xl font-extrabold text-gray-900 tracking-tight">Account Hub</h1>
                <p className="mt-2 text-sm text-gray-500">
                    Manage your profile, security credentials, addresses, and view your order history.
                </p>
            </div>

            <div className="bg-white rounded-xl shadow-sm border border-gray-150 overflow-hidden lg:grid lg:grid-cols-12 min-h-[500px]">
                {/* Sidebar Navigation */}
                <aside className="py-6 lg:col-span-3 border-r border-gray-100 bg-gray-50/50">
                    <nav className="space-y-1 px-3">
                        <button
                            onClick={() => { setActiveTab("profile"); clearMessages(); }}
                            className={`w-full flex items-center px-4 py-3 text-sm font-semibold rounded-lg transition-colors duration-150 ${
                                activeTab === "profile"
                                    ? "bg-blue-50 text-blue-600"
                                    : "text-gray-700 hover:bg-gray-100"
                            }`}
                        >
                            <span className="mr-3">👤</span> Profile Details
                        </button>
                        <button
                            onClick={() => { setActiveTab("security"); clearMessages(); }}
                            className={`w-full flex items-center px-4 py-3 text-sm font-semibold rounded-lg transition-colors duration-150 ${
                                activeTab === "security"
                                    ? "bg-blue-50 text-blue-600"
                                    : "text-gray-700 hover:bg-gray-100"
                            }`}
                        >
                            <span className="mr-3">🔒</span> Login & Security
                        </button>
                        <button
                            onClick={() => { setActiveTab("orders"); clearMessages(); }}
                            className={`w-full flex items-center px-4 py-3 text-sm font-semibold rounded-lg transition-colors duration-150 ${
                                activeTab === "orders"
                                    ? "bg-blue-50 text-blue-600"
                                    : "text-gray-700 hover:bg-gray-100"
                            }`}
                        >
                            <span className="mr-3">📦</span> Order History
                        </button>
                        <button
                            onClick={() => { setActiveTab("addresses"); clearMessages(); }}
                            className={`w-full flex items-center px-4 py-3 text-sm font-semibold rounded-lg transition-colors duration-150 ${
                                activeTab === "addresses"
                                    ? "bg-blue-50 text-blue-600"
                                    : "text-gray-700 hover:bg-gray-100"
                            }`}
                        >
                            <span className="mr-3">📍</span> Saved Addresses
                        </button>
                    </nav>
                </aside>

                {/* Tab Content Area */}
                <div className="py-6 px-4 sm:p-6 lg:p-8 lg:col-span-9">
                    {/* Status Banners */}
                    {successMsg && (
                        <div className="mb-6 rounded-lg bg-green-50 p-4 border border-green-200 text-green-800 text-sm font-medium">
                            ✓ {successMsg}
                        </div>
                    )}
                    {errorMsg && (
                        <div className="mb-6 rounded-lg bg-red-50 p-4 border border-red-200 text-red-800 text-sm font-medium">
                            ⚠ {errorMsg}
                        </div>
                    )}

                    {/* PROFILE TAB */}
                    {activeTab === "profile" && (
                        <div className="space-y-6">
                            <div>
                                <h2 className="text-xl font-bold text-gray-900 border-b border-gray-100 pb-3">Profile Information</h2>
                                <p className="mt-1 text-sm text-gray-500">Your personal details and email subscription preferences.</p>
                            </div>
                            <div className="grid grid-cols-1 gap-y-6 sm:grid-cols-2 sm:gap-x-4">
                                <div>
                                    <label className="block text-sm font-medium text-gray-700">Email Address</label>
                                    <input
                                        type="text"
                                        disabled
                                        value={user.email}
                                        className="mt-1 block w-full rounded-md border-gray-300 bg-gray-50 py-2 px-3 text-gray-600 shadow-sm focus:border-blue-500 focus:ring-blue-500 sm:text-sm"
                                    />
                                    <span className="text-xs text-green-600 font-semibold mt-1 inline-block">Verified Account ✓</span>
                                </div>
                                <div>
                                    <label className="block text-sm font-medium text-gray-700">Account Type / Role</label>
                                    <input
                                        type="text"
                                        disabled
                                        value={user.role ? user.role.toUpperCase() : "USER"}
                                        className="mt-1 block w-full rounded-md border-gray-300 bg-gray-50 py-2 px-3 text-gray-600 shadow-sm sm:text-sm"
                                    />
                                </div>
                                <div>
                                    <label className="block text-sm font-medium text-gray-700">First Name</label>
                                    <input
                                        type="text"
                                        placeholder="Jane"
                                        disabled
                                        className="mt-1 block w-full rounded-md border-gray-300 bg-gray-50 py-2 px-3 text-gray-400 italic shadow-sm sm:text-sm"
                                    />
                                </div>
                                <div>
                                    <label className="block text-sm font-medium text-gray-700">Last Name</label>
                                    <input
                                        type="text"
                                        placeholder="Doe"
                                        disabled
                                        className="mt-1 block w-full rounded-md border-gray-300 bg-gray-50 py-2 px-3 text-gray-400 italic shadow-sm sm:text-sm"
                                    />
                                </div>
                            </div>
                            <div className="bg-blue-50 rounded-lg p-4 text-sm text-blue-800 border border-blue-100 mt-4">
                                <strong>💡 Note:</strong> Profile name edits and newsletter toggles are not yet operational. All updates will be pushed in future iterations.
                            </div>
                        </div>
                    )}

                    {/* SECURITY & 2FA TAB */}
                    {activeTab === "security" && (
                        <div className="space-y-6">
                            <div>
                                <h2 className="text-xl font-bold text-gray-900 border-b border-gray-100 pb-3">Two-Factor Authentication (2FA)</h2>
                                <p className="mt-1 text-sm text-gray-500">Secure your account by adding an additional authentication layer during sign in.</p>
                            </div>

                            {/* Current Status Banner */}
                            <div className={`p-5 rounded-xl border flex items-center justify-between ${
                                user.totp_enabled 
                                    ? "bg-green-50/50 border-green-200 text-green-900" 
                                    : "bg-yellow-50/50 border-yellow-200 text-yellow-900"
                            }`}>
                                <div className="flex items-center space-x-3">
                                    <span className="text-2xl">{user.totp_enabled ? "🛡️" : "⚠️"}</span>
                                    <div>
                                        <p className="font-bold text-sm">
                                            Status: {user.totp_enabled ? "Enabled" : "Disabled"}
                                        </p>
                                        <p className="text-xs text-gray-500 mt-0.5">
                                            {user.totp_enabled 
                                                ? "Your account is protected by an authenticator application layer."
                                                : "We strongly recommend enabling 2FA to keep your account safe."}
                                        </p>
                                    </div>
                                </div>
                                {!user.totp_enabled && totpStep === "idle" && (
                                    <button
                                        onClick={handleStart2FA}
                                        disabled={actionLoading}
                                        className="bg-blue-600 hover:bg-blue-700 text-white font-semibold text-xs py-2 px-4 rounded-lg shadow-sm transition-colors duration-150"
                                    >
                                        {actionLoading ? "Loading..." : "Enable 2FA"}
                                    </button>
                                )}
                            </div>

                            {/* Setup Step View */}
                            {!user.totp_enabled && totpStep === "verify" && (
                                <div className="p-6 border border-gray-200 rounded-xl bg-gray-50/30 space-y-6">
                                    <h3 className="font-bold text-gray-900">Set Up Authenticator App</h3>
                                    
                                    <div className="flex flex-col md:flex-row md:items-start md:space-x-8 space-y-4 md:space-y-0">
                                        {/* QR Code Placeholder */}
                                        <div className="flex flex-col items-center justify-center p-3 bg-white border border-gray-200 rounded-xl max-w-[230px] mx-auto md:mx-0">
                                            {totpUrl && (
                                                <img 
                                                    src={`https://api.qrserver.com/v1/create-qr-code/?size=180x180&data=${encodeURIComponent(totpUrl)}`} 
                                                    alt="Scan this 2FA QR code with your Authenticator App" 
                                                    referrerPolicy="no-referrer"
                                                    className="w-[180px] h-[180px]"
                                                />
                                            )}
                                            <span className="text-[10px] text-gray-400 mt-2">Scan with Google or Microsoft Authenticator</span>
                                        </div>

                                        <div className="flex-1 space-y-4">
                                            <p className="text-sm text-gray-600 leading-relaxed">
                                                1. Scan the QR code with your authenticator application.
                                            </p>
                                            <p className="text-sm text-gray-600 leading-relaxed">
                                                2. If you cannot scan the code, you can manually enter the secret key instead:
                                            </p>
                                            <div className="bg-gray-100 p-3 rounded-lg font-mono text-sm tracking-wider text-gray-800 text-center md:text-left select-all border border-gray-200">
                                                {totpSecret}
                                            </div>
                                        </div>
                                    </div>

                                    {/* Verification submission */}
                                    <form onSubmit={handleVerify2FA} className="border-t border-gray-200 pt-6">
                                        <label className="block text-sm font-semibold text-gray-700 mb-2">
                                            3. Verify code from your authenticator app
                                        </label>
                                        <div className="flex space-x-3 max-w-sm">
                                            <input
                                                type="text"
                                                placeholder="000 000"
                                                maxLength={6}
                                                required
                                                value={verificationCode}
                                                onChange={(e) => setVerificationCode(e.target.value.replace(/\D/g, ""))}
                                                className="block w-full text-center tracking-widest font-mono rounded-lg border-gray-300 py-2 shadow-sm focus:border-blue-500 focus:ring-blue-500 sm:text-sm"
                                            />
                                            <button
                                                type="submit"
                                                disabled={actionLoading}
                                                className="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-2 px-6 rounded-lg text-sm transition-colors duration-150 whitespace-nowrap"
                                            >
                                                Verify & Enable
                                            </button>
                                        </div>
                                    </form>

                                    <div className="pt-2">
                                        <button
                                            type="button"
                                            onClick={() => { setTotpStep("idle"); setTotpSecret(""); setTotpUrl(""); }}
                                            className="text-xs text-gray-500 hover:text-gray-700"
                                        >
                                            Cancel setup
                                        </button>
                                    </div>
                                </div>
                            )}

                            {/* Disable Form Step */}
                            {user.totp_enabled && (
                                <div className="border border-red-100 bg-red-50/20 rounded-xl p-5 space-y-4">
                                    <div className="flex justify-between items-center">
                                        <div>
                                            <h3 className="text-sm font-bold text-red-900">Deactivate Two-Factor Authentication</h3>
                                            <p className="text-xs text-red-700 mt-1">Disabling 2FA lowers the security of your user account.</p>
                                        </div>
                                        {!showDisableForm && (
                                            <button
                                                onClick={() => { setShowDisableForm(true); clearMessages(); }}
                                                className="bg-red-100 hover:bg-red-200 text-red-700 font-semibold text-xs py-2 px-4 rounded-lg shadow-sm transition-colors duration-150"
                                            >
                                                Disable 2FA
                                            </button>
                                        )}
                                    </div>

                                    {showDisableForm && (
                                        <form onSubmit={handleDisable2FA} className="border-t border-red-100 pt-4 space-y-4 max-w-md">
                                            <div>
                                                <label className="block text-sm font-medium text-gray-700">
                                                    Verify your identity: Please enter your account password to confirm
                                                </label>
                                                <input
                                                    type="password"
                                                    required
                                                    placeholder="Enter your current password"
                                                    value={disablePassword}
                                                    onChange={(e) => setDisablePassword(e.target.value)}
                                                    className="mt-2 block w-full rounded-md border-gray-300 py-2 px-3 text-sm shadow-sm focus:border-red-500 focus:ring-red-500"
                                                />
                                            </div>
                                            <div className="flex space-x-3">
                                                <button
                                                    type="submit"
                                                    disabled={actionLoading}
                                                    className="bg-red-600 hover:bg-red-700 text-white font-semibold py-1.5 px-4 rounded-lg text-xs transition-colors duration-150"
                                                >
                                                    Confirm Deactivation
                                                </button>
                                                <button
                                                    type="button"
                                                    onClick={() => { setShowDisableForm(false); setDisablePassword(""); }}
                                                    className="bg-white border border-gray-300 text-gray-700 font-semibold py-1.5 px-4 rounded-lg text-xs hover:bg-gray-50"
                                                >
                                                    Cancel
                                                </button>
                                            </div>
                                        </form>
                                    )}
                                </div>
                            )}
                        </div>
                    )}

                    {/* ORDER HISTORY REAL TIME TRACKING & MANAGEMENT TAB */}
                    {activeTab === "orders" && (
                        <div className="space-y-6 animate-fadeIn">
                            <div>
                                <h2 className="text-xl font-bold text-gray-900 border-b border-gray-100 pb-3">Order History</h2>
                                <p className="mt-1 text-sm text-gray-500">Track shipment states, retry failed payments, and cancel eligible orders.</p>
                            </div>

                            {/* Show loading spinner while querying user orders */}
                            {ordersLoading ? (
                                <div className="text-center py-12">
                                    <div className="h-8 w-8 animate-spin rounded-full border-4 border-blue-600 border-t-transparent mx-auto"></div>
                                    <p className="mt-4 text-gray-500 text-sm font-medium">Loading your orders...</p>
                                </div>
                            ) : orders.length === 0 ? (
                                /* Handle empty e-commerce order states */
                                <div className="text-center py-12 bg-gray-50 border border-dashed border-gray-200 rounded-xl text-gray-500 text-sm">
                                    <p className="font-bold text-gray-700">No orders found</p>
                                    <p className="text-xs text-gray-400 mt-1">Once you complete a purchase, your order history will appear here.</p>
                                </div>
                            ) : (() => {
                                const filteredAndSortedOrders = orders
                                    .filter((o) => statusFilter === "ALL" || o.status === statusFilter)
                                    .sort((a, b) => {
                                        const dateA = new Date(a.created_at).getTime();
                                        const dateB = new Date(b.created_at).getTime();
                                        return sortByDate === "desc" ? dateB - dateA : dateA - dateB;
                                    });

                                return (
                                    <div className="space-y-6">
                                        {/* Sorting and Filtering controls */}
                                        <div className="flex flex-wrap gap-4 items-center justify-between bg-gray-50 p-4 rounded-xl border border-gray-150">
                                            <div className="flex items-center space-x-2">
                                                <label htmlFor="status-filter" className="text-xs font-semibold text-gray-500">Filter Status:</label>
                                                <select
                                                    id="status-filter"
                                                    value={statusFilter}
                                                    onChange={(e) => setStatusFilter(e.target.value)}
                                                    className="bg-white border border-gray-200 rounded-lg px-2.5 py-1.5 text-xs font-medium text-gray-700 focus:outline-none focus:ring-2 focus:ring-blue-500"
                                                >
                                                    <option value="ALL">All Statuses</option>
                                                    <option value="PENDING_PAYMENT">Pending Payment</option>
                                                    <option value="PAID">Paid</option>
                                                    <option value="PAYMENT_FAILED">Payment Failed</option>
                                                    <option value="PROCESSING">Processing</option>
                                                    <option value="SHIPPED">Shipped</option>
                                                    <option value="DELIVERED">Delivered</option>
                                                    <option value="CANCELLED">Cancelled</option>
                                                </select>
                                            </div>
                                            <div className="flex items-center space-x-2">
                                                <label htmlFor="date-sort" className="text-xs font-semibold text-gray-500">Sort Date:</label>
                                                <select
                                                    id="date-sort"
                                                    value={sortByDate}
                                                    onChange={(e) => setSortByDate(e.target.value)}
                                                    className="bg-white border border-gray-200 rounded-lg px-2.5 py-1.5 text-xs font-medium text-gray-700 focus:outline-none focus:ring-2 focus:ring-blue-500"
                                                >
                                                    <option value="desc">Newest First</option>
                                                    <option value="asc">Oldest First</option>
                                                </select>
                                            </div>
                                        </div>

                                        {filteredAndSortedOrders.length === 0 ? (
                                            <div className="text-center py-12 bg-gray-50 border border-dashed border-gray-200 rounded-xl text-gray-500 text-sm">
                                                <p className="font-bold text-gray-700">No matching orders found</p>
                                                <p className="text-xs text-gray-400 mt-1">Try changing your status filter.</p>
                                            </div>
                                        ) : (
                                            <div className="space-y-4">
                                                {filteredAndSortedOrders.map((order) => {
                                                    const isExpanded = expandedOrderId === order.id;
                                                    return (
                                                        <div 
                                                            key={order.id} 
                                                            className="bg-white border border-gray-150 rounded-xl overflow-hidden shadow-sm hover:shadow-md transition duration-150"
                                                        >
                                                            {/* Card Header Summary */}
                                                            <div className="bg-gray-50/50 p-5 flex flex-col md:flex-row justify-between items-start md:items-center space-y-4 md:space-y-0 border-b border-gray-100">
                                                                <div>
                                                                    <div className="flex flex-wrap items-center gap-3">
                                                                        <span className="font-bold text-gray-900 text-sm font-mono select-all">#{order.id.slice(0, 8)}...</span>
                                                                        {/* Premium themed status badge */}
                                                                        <span className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-semibold border ${
                                                                            order.status === "PENDING_PAYMENT" ? "bg-yellow-100 text-yellow-800 border-yellow-200" :
                                                                            order.status === "PAID" ? "bg-green-100 text-green-800 border-green-200" :
                                                                            order.status === "PAYMENT_FAILED" ? "bg-rose-100 text-rose-800 border-rose-200" :
                                                                            order.status === "PROCESSING" ? "bg-blue-100 text-blue-800 border-blue-200" :
                                                                            order.status === "SHIPPED" ? "bg-purple-100 text-purple-800 border-purple-200" :
                                                                            order.status === "DELIVERED" ? "bg-teal-100 text-teal-800 border-teal-200" :
                                                                            order.status === "CANCELLED" ? "bg-red-100 text-red-800 border-red-200" :
                                                                            "bg-gray-100 text-gray-800 border-gray-200"
                                                                        }`}>
                                                                            {order.status.replace("_", " ")}
                                                                        </span>
                                                                    </div>
                                                                    <p className="text-2xs text-gray-400 mt-1.5 font-semibold uppercase tracking-wider">
                                                                        Placed {new Date(order.created_at).toLocaleDateString("en-US", { year: "numeric", month: "short", day: "numeric" })}
                                                                    </p>
                                                                </div>

                                                                <div className="flex items-center space-x-4 w-full md:w-auto justify-between md:justify-end">
                                                                    <span className="font-extrabold text-blue-600 text-base">€{parseFloat(order.grand_total).toFixed(2)}</span>
                                                                    
                                                                    <div className="flex items-center space-x-2">
                                                                        {/* Toggle details drawer */}
                                                                        <button
                                                                            onClick={() => {
                                                                                if (isExpanded) {
                                                                                    setExpandedOrderId(null);
                                                                                    setExpandedOrderDetails(null);
                                                                                } else {
                                                                                    setExpandedOrderId(order.id);
                                                                                    fetchOrderDetails(order.id);
                                                                                }
                                                                            }}
                                                                            className="text-xs font-bold text-gray-700 bg-white hover:bg-gray-50 border border-gray-300 rounded-lg py-1.5 px-3 transition shadow-2xs"
                                                                        >
                                                                            {isExpanded ? "Hide Details" : "View Details"}
                                                                        </button>

                                                                        {/* Self-service Cancellation Action Trigger */}
                                                                        {(order.status === "PENDING_PAYMENT" || order.status === "PAID" || order.status === "PROCESSING") && (
                                                                            <button
                                                                                onClick={() => handleCancelOrder(order.id)}
                                                                                disabled={actionLoading}
                                                                                className="text-xs font-bold text-red-600 hover:text-red-700 bg-red-50 hover:bg-red-100 border border-red-200 rounded-lg py-1.5 px-3 transition"
                                                                            >
                                                                                Cancel Order
                                                                            </button>
                                                                        )}

                                                                        {/* Self-service Payment Retry Initiation Trigger */}
                                                                        {order.status === "PAYMENT_FAILED" && (
                                                                            <button
                                                                                onClick={() => handleInitiateRetry(order.id)}
                                                                                disabled={retryLoading}
                                                                                className="text-xs font-bold text-white bg-blue-600 hover:bg-blue-700 border border-blue-700 rounded-lg py-1.5 px-3 transition shadow-sm"
                                                                            >
                                                                                {retryLoading ? "Resetting..." : "Pay / Retry"}
                                                                            </button>
                                                                        )}
                                                                    </div>
                                                                </div>
                                                            </div>

                                                            {/* Expanded Details Drawer */}
                                                            {isExpanded && (
                                                                <div className="p-6 border-t border-gray-100 bg-gray-50/20 divide-y divide-gray-150 space-y-6">
                                                                    {detailsLoading ? (
                                                                        <div className="text-center py-4">
                                                                            <span className="h-5 w-5 animate-spin rounded-full border-2 border-blue-600 border-t-transparent inline-block"></span>
                                                                            <p className="text-2xs font-semibold text-gray-400 mt-2">Loading items & address...</p>
                                                                        </div>
                                                                    ) : expandedOrderDetails ? (
                                                                        <div className="space-y-6 divide-y divide-gray-100">
                                                                            {/* Addresses grid summary */}
                                                                            <div className="grid grid-cols-1 md:grid-cols-2 gap-6 pb-6">
                                                                                <div className="space-y-1.5">
                                                                                    <h4 className="text-2xs font-bold text-gray-400 uppercase tracking-wider">Delivery Destination</h4>
                                                                                    <p className="text-sm font-bold text-gray-900">{expandedOrderDetails.shipping_address?.full_name}</p>
                                                                                    <p className="text-xs text-gray-600 leading-relaxed font-medium">
                                                                                        {expandedOrderDetails.shipping_address?.line1}<br />
                                                                                        {expandedOrderDetails.shipping_address?.line2 && <>{expandedOrderDetails.shipping_address.line2}<br /></>}
                                                                                        {expandedOrderDetails.shipping_address?.postal_code} {expandedOrderDetails.shipping_address?.city}<br />
                                                                                        {expandedOrderDetails.shipping_address?.country}
                                                                                    </p>
                                                                                </div>
                                                                                <div className="space-y-1.5">
                                                                                    <h4 className="text-2xs font-bold text-gray-400 uppercase tracking-wider">Billing Context</h4>
                                                                                    <p className="text-xs text-gray-600 space-y-1">
                                                                                        <strong>Order reference ID:</strong> <span className="font-mono text-gray-800 select-all">{expandedOrderDetails.order?.id}</span><br />
                                                                                        <strong>Subtotal:</strong> €{parseFloat(expandedOrderDetails.order?.subtotal).toFixed(2)}<br />
                                                                                        <strong>Shipping:</strong> €{parseFloat(expandedOrderDetails.order?.shipping_total).toFixed(2)}<br />
                                                                                        <strong>Est. VAT:</strong> €{parseFloat(expandedOrderDetails.order?.tax_total).toFixed(2)}
                                                                                    </p>
                                                                                </div>
                                                                            </div>

                                                                            {/* Items List layout */}
                                                                            <div className="pt-6 pb-6 space-y-3">
                                                                                <h4 className="text-2xs font-bold text-gray-400 uppercase tracking-wider">Order Items</h4>
                                                                                <div className="border border-gray-150 rounded-xl overflow-hidden divide-y divide-gray-100 bg-white">
                                                                                    {expandedOrderDetails.items?.map((item: any) => (
                                                                                        <div key={item.id} className="p-4 flex justify-between items-center text-sm">
                                                                                            <div className="flex items-center space-x-3">
                                                                                                <div className="w-9 h-9 bg-gray-100 rounded overflow-hidden flex-shrink-0 border border-gray-200">
                                                                                                    <img 
                                                                                                        src="/mockups/placeholder-product.webp" 
                                                                                                        alt="product" 
                                                                                                        className="w-full h-full object-cover" 
                                                                                                    />
                                                                                                </div>
                                                                                                <div>
                                                                                                    <h5 className="font-semibold text-gray-900">Product #{item.product_id.slice(0,8)}</h5>
                                                                                                    <p className="text-2xs text-gray-400 font-medium">Quantity: {item.qty} &times; €{parseFloat(item.unit_price).toFixed(2)}</p>
                                                                                                </div>
                                                                                            </div>
                                                                                            <span className="font-bold text-gray-900">€{(item.qty * parseFloat(item.unit_price)).toFixed(2)}</span>
                                                                                        </div>
                                                                                    ))}
                                                                                </div>
                                                                            </div>

                                                                            {/* Stripe elements card pay form if order is unpaid and client secret is retrieved */}
                                                                            {expandedOrderDetails.client_secret && (
                                                                                <div className="pt-6">
                                                                                    <Elements stripe={stripePromise}>
                                                                                        <AccountPaymentForm 
                                                                                            orderId={order.id}
                                                                                            clientSecret={expandedOrderDetails.client_secret}
                                                                                            grandTotal={parseFloat(order.grand_total)}
                                                                                            email={user.email}
                                                                                            onPaymentSuccess={async () => {
                                                                                                setSuccessMsg("Payment completed successfully! Thank you for your purchase.");
                                                                                                await fetchOrders();
                                                                                                await fetchOrderDetails(order.id);
                                                                                            }}
                                                                                            onCancel={() => {
                                                                                                setExpandedOrderId(null);
                                                                                                setExpandedOrderDetails(null);
                                                                                            }}
                                                                                        />
                                                                                    </Elements>
                                                                                </div>
                                                                            )}
                                                                        </div>
                                                                    ) : (
                                                                        <p className="text-xs text-red-500">Failed to load details.</p>
                                                                    )}
                                                                </div>
                                                            )}
                                                        </div>
                                                    );
                                                })}
                                            </div>
                                        )}
                                    </div>
                                );
                            })()}
                        </div>
                    )}

                    {/* ADDRESSES TAB */}
                    {activeTab === "addresses" && (
                        <div className="space-y-6">
                            <div className="flex justify-between items-center border-b border-gray-100 pb-3">
                                <div>
                                    <h2 className="text-xl font-bold text-gray-900">Manage Saved Addresses</h2>
                                    <p className="mt-1 text-sm text-gray-500">Configure delivery details to speed up checkout.</p>
                                </div>
                                {!showAddressForm && (
                                    <button
                                        onClick={() => { resetAddressForm(); setShowAddressForm(true); }}
                                        className="bg-blue-600 hover:bg-blue-700 text-white font-semibold text-xs py-2 px-3 rounded-lg shadow-sm transition"
                                    >
                                        + Add New Address
                                    </button>
                                )}
                            </div>

                            {showAddressForm && (
                                <form onSubmit={handleSaveAddress} className="bg-gray-50 border border-gray-150 rounded-xl p-5 space-y-4 max-w-xl">
                                    <h3 className="font-bold text-sm text-gray-900">
                                        {editingAddress ? "Edit Address Details" : "New Address Details"}
                                    </h3>
                                    
                                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                                        <div>
                                            <label className="block text-xs font-semibold text-gray-600 mb-1">Full Name *</label>
                                            <input
                                                type="text"
                                                required
                                                placeholder="Jane Doe"
                                                value={formFullName}
                                                onChange={(e) => setFormFullName(e.target.value)}
                                                className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                            />
                                        </div>
                                        <div>
                                            <label className="block text-xs font-semibold text-gray-600 mb-1">Phone Number</label>
                                            <input
                                                type="text"
                                                placeholder="+358 40 1234567"
                                                value={formPhone}
                                                onChange={(e) => setFormPhone(e.target.value)}
                                                className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                            />
                                        </div>
                                        <div className="sm:col-span-2">
                                            <label className="block text-xs font-semibold text-gray-600 mb-1">Address Line 1 *</label>
                                            <input
                                                type="text"
                                                required
                                                placeholder="123 Street name"
                                                value={formLine1}
                                                onChange={(e) => setFormLine1(e.target.value)}
                                                className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                            />
                                        </div>
                                        <div className="sm:col-span-2">
                                            <label className="block text-xs font-semibold text-gray-600 mb-1">Address Line 2</label>
                                            <input
                                                type="text"
                                                placeholder="Apt 4B, Floor 2"
                                                value={formLine2}
                                                onChange={(e) => setFormLine2(e.target.value)}
                                                className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                            />
                                        </div>
                                        <div>
                                            <label className="block text-xs font-semibold text-gray-600 mb-1">City *</label>
                                            <input
                                                type="text"
                                                required
                                                placeholder="Helsinki"
                                                value={formCity}
                                                onChange={(e) => setFormCity(e.target.value)}
                                                className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                            />
                                        </div>
                                        <div>
                                            <label className="block text-xs font-semibold text-gray-600 mb-1">Region / State</label>
                                            <input
                                                type="text"
                                                placeholder="Uusimaa"
                                                value={formRegion}
                                                onChange={(e) => setFormRegion(e.target.value)}
                                                className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                            />
                                        </div>
                                        <div>
                                            <label className="block text-xs font-semibold text-gray-600 mb-1">Postal Code *</label>
                                            <input
                                                type="text"
                                                required
                                                placeholder="00100"
                                                value={formPostalCode}
                                                onChange={(e) => setFormPostalCode(e.target.value)}
                                                className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                            />
                                        </div>
                                        <div>
                                            <label className="block text-xs font-semibold text-gray-600 mb-1">Country *</label>
                                            <select
                                                value={formCountry}
                                                onChange={(e) => setFormCountry(e.target.value)}
                                                className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500 bg-white"
                                            >
                                                <option value="FI">Finland (FI)</option>
                                                <option value="DE">Germany (DE)</option>
                                                <option value="US">United States (US)</option>
                                                <option value="SE">Sweden (SE)</option>
                                                <option value="NO">Norway (NO)</option>
                                                <option value="GB">United Kingdom (GB)</option>
                                            </select>
                                        </div>
                                    </div>

                                    <div className="flex space-x-3 pt-2">
                                        <button
                                            type="submit"
                                            disabled={actionLoading}
                                            className="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-1.5 px-4 rounded-lg text-xs shadow-sm transition"
                                        >
                                            {actionLoading ? "Saving..." : "Save Address"}
                                        </button>
                                        <button
                                            type="button"
                                            onClick={resetAddressForm}
                                            className="bg-white border border-gray-300 text-gray-700 font-semibold py-1.5 px-4 rounded-lg text-xs hover:bg-gray-50 transition"
                                        >
                                            Cancel
                                        </button>
                                    </div>
                                </form>
                            )}

                            {addressesLoading ? (
                                <div className="text-center py-6 text-gray-400 text-sm">
                                    Loading addresses...
                                </div>
                            ) : addresses.length === 0 ? (
                                <div className="text-center py-8 bg-gray-50 border border-dashed border-gray-200 rounded-xl text-gray-500 text-sm">
                                    No saved addresses found. Click "+ Add New Address" to save one.
                                </div>
                            ) : (
                                <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                                    {addresses.map((addr) => (
                                        <div key={addr.id} className="border border-gray-200 rounded-xl p-5 flex flex-col justify-between hover:shadow-sm transition">
                                            <div>
                                                <div className="flex items-center justify-between mb-3">
                                                    <span className="text-xs font-bold text-gray-500 uppercase tracking-wider">Address Book Record</span>
                                                    <span className="text-sm">📍</span>
                                                </div>
                                                <p className="font-bold text-gray-900 text-sm">{addr.full_name}</p>
                                                <p className="text-xs text-gray-600 mt-2 leading-relaxed">
                                                    {addr.line1}<br />
                                                    {addr.line2 && <>{addr.line2}<br /></>}
                                                    {addr.postal_code} {addr.city}{addr.region ? `, ${addr.region}` : ""}<br />
                                                    {addr.country}
                                                    {addr.phone && <><br />📞 {addr.phone}</>}
                                                </p>
                                            </div>
                                            <div className="flex space-x-3 mt-6 border-t border-gray-100 pt-4 text-xs font-semibold">
                                                <button
                                                    onClick={() => handleEditAddress(addr)}
                                                    className="text-blue-600 hover:text-blue-800 transition"
                                                >
                                                    Edit
                                                </button>
                                                <span className="text-gray-300">|</span>
                                                <button
                                                    onClick={() => addr.id && handleDeleteAddress(addr.id)}
                                                    className="text-red-600 hover:text-red-800 transition"
                                                >
                                                    Delete
                                                </button>
                                            </div>
                                        </div>
                                    ))}
                                </div>
                            )}
                        </div>
                    )}
                </div>
            </div>
        </div>
    );
}

interface AccountPaymentFormProps {
    orderId: string;
    clientSecret: string;
    grandTotal: number;
    email: string;
    onPaymentSuccess: () => void;
    onCancel: () => void;
}

// AccountPaymentForm is a child component that interacts directly with Stripe SDK via useStripe and useElements hooks.
// It renders the credit card input fields and coordinates payment confirmation.
function AccountPaymentForm({ orderId, clientSecret, grandTotal, email, onPaymentSuccess, onCancel }: AccountPaymentFormProps) {
    const stripe = useStripe();
    const elements = useElements();
    const [cardholderName, setCardholderName] = useState("");
    const [processing, setProcessing] = useState(false);
    const [paymentErr, setPaymentErr] = useState("");

    // Form submission handler
    const handlePay = async (e: React.FormEvent) => {
        e.preventDefault();
        if (!stripe || !elements) return;

        const cardElement = elements.getElement(CardElement);
        if (!cardElement) {
            setPaymentErr("Stripe Card Input not ready.");
            return;
        }

        setProcessing(true);
        setPaymentErr("");

        try {
            // Generate a unique W3C traceparent context to track this payment retry flow
            const traceparent = generateTraceparent();
            const headers = { traceparent };

            // Confirm payment details with Stripe service
            const { paymentIntent, error: stripeError } = await stripe.confirmCardPayment(clientSecret, {
                payment_method: {
                    card: cardElement,
                    billing_details: {
                        name: cardholderName,
                        email: email,
                    }
                }
            });

            if (stripeError) {
                // Confirm payment failure context inside our backend API (passing traceparent headers)
                await api.post("/payments/confirm", {
                    order_id: orderId,
                    payment_intent_id: clientSecret.split("_secret_")[0],
                    status: "failed",
                    failure_reason: stripeError.message,
                }, { headers });
                setPaymentErr(stripeError.message || "Payment declined.");
                setProcessing(false);
                return;
            }

            if (paymentIntent && paymentIntent.status === "succeeded") {
                // Confirm payment success details inside our backend API to transition order state and update inventory (passing traceparent headers)
                await api.post("/payments/confirm", {
                    order_id: orderId,
                    payment_intent_id: paymentIntent.id,
                    status: "success",
                }, { headers });
                onPaymentSuccess();
            } else {
                setPaymentErr("Payment confirmation failed.");
                setProcessing(false);
            }
        } catch (err: any) {
            console.error("Retry payment error:", err);
            setPaymentErr(err.response?.data?.error || "An unexpected error occurred during payment retry.");
            setProcessing(false);
        }
    };

    return (
        <form onSubmit={handlePay} className="mt-4 p-5 border border-blue-200 rounded-xl bg-blue-50/20 space-y-4 max-w-md">
            <div>
                <h4 className="text-sm font-bold text-gray-900">Enter Payment Details</h4>
                <p className="text-xs text-gray-500">Provide card information to retry payment for this order.</p>
            </div>

            {paymentErr && (
                <div className="bg-red-50 border border-red-200 text-red-800 rounded-lg p-3 text-xs font-semibold">
                    ⚠️ {paymentErr}
                </div>
            )}

            <div className="space-y-1">
                <label className="block text-2xs font-bold text-gray-500 uppercase tracking-wider">Cardholder Name</label>
                <input
                    type="text"
                    required
                    placeholder="Jane Doe"
                    value={cardholderName}
                    onChange={(e) => setCardholderName(e.target.value)}
                    className="w-full bg-white border border-gray-300 rounded-lg py-2 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                />
            </div>

            <div className="space-y-1">
                <label className="block text-2xs font-bold text-gray-500 uppercase tracking-wider">Card Details</label>
                <div className="bg-white border border-gray-300 rounded-lg py-3 px-3 text-sm focus-within:border-blue-500 focus-within:ring-1 focus-within:ring-blue-500">
                    <CardElement options={{
                        style: {
                            base: {
                                fontSize: "14px",
                                color: "#111827",
                                fontFamily: "Inter, system-ui, sans-serif",
                                "::placeholder": { color: "#9ca3af" }
                            }
                        }
                    }} />
                </div>
            </div>

            <div className="flex space-x-3 pt-2">
                <button
                    type="submit"
                    disabled={!stripe || processing}
                    className="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-2 px-4 rounded-lg text-xs shadow-sm transition flex items-center justify-center gap-1.5 disabled:bg-blue-400"
                >
                    {processing ? (
                        <>
                            <span className="h-3 w-3 animate-spin rounded-full border-2 border-white border-t-transparent inline-block"></span>
                            Processing...
                        </>
                    ) : (
                        `Pay €${grandTotal.toFixed(2)}`
                    )}
                </button>
                <button
                    type="button"
                    onClick={onCancel}
                    className="bg-white border border-gray-300 text-gray-700 font-semibold py-2 px-4 rounded-lg text-xs hover:bg-gray-50"
                >
                    Cancel
                </button>
            </div>
        </form>
    );
}

