"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useAuth } from "@/context/AuthContext";
import api from "@/lib/api";
import { Address } from "@/types";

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

                    {/* ORDER HISTORY PLACEHOLDER TAB */}
                    {activeTab === "orders" && (
                        <div className="space-y-6">
                            <div>
                                <h2 className="text-xl font-bold text-gray-900 border-b border-gray-100 pb-3">Order History</h2>
                                <p className="mt-1 text-sm text-gray-500">Track and view invoices for your past store orders.</p>
                            </div>

                            {/* Premium looking orders list */}
                            <div className="space-y-4">
                                <div className="bg-gray-50 border border-gray-150 rounded-xl p-5 flex flex-col md:flex-row justify-between items-start md:items-center space-y-4 md:space-y-0">
                                    <div>
                                        <div className="flex items-center space-x-3">
                                            <span className="font-bold text-gray-900">Order #1209-A4</span>
                                            <span className="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-semibold bg-green-100 text-green-800">
                                                Delivered
                                            </span>
                                        </div>
                                        <p className="text-xs text-gray-500 mt-1">Placed on May 28, 2026 • 2 Items</p>
                                    </div>
                                    <div className="flex items-center space-x-6 w-full md:w-auto justify-between md:justify-end">
                                        <span className="font-bold text-gray-900 text-lg">$149.00</span>
                                        <button disabled className="text-xs font-semibold text-blue-600 hover:text-blue-500 border border-blue-600 rounded-lg py-1.5 px-3 bg-white cursor-not-allowed opacity-60">
                                            View Invoice (Mock)
                                        </button>
                                    </div>
                                </div>

                                <div className="bg-gray-50 border border-gray-150 rounded-xl p-5 flex flex-col md:flex-row justify-between items-start md:items-center space-y-4 md:space-y-0">
                                    <div>
                                        <div className="flex items-center space-x-3">
                                            <span className="font-bold text-gray-900">Order #1105-C2</span>
                                            <span className="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-semibold bg-blue-100 text-blue-800">
                                                In Transit
                                            </span>
                                        </div>
                                        <p className="text-xs text-gray-500 mt-1">Placed on June 09, 2026 • 1 Item</p>
                                    </div>
                                    <div className="flex items-center space-x-6 w-full md:w-auto justify-between md:justify-end">
                                        <span className="font-bold text-gray-900 text-lg">$89.99</span>
                                        <button disabled className="text-xs font-semibold text-blue-600 hover:text-blue-500 border border-blue-600 rounded-lg py-1.5 px-3 bg-white cursor-not-allowed opacity-60">
                                            Track Shipment (Mock)
                                        </button>
                                    </div>
                                </div>
                            </div>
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
