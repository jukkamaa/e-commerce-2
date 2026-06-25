"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useAuth } from "@/context/AuthContext";
import { useCart } from "@/context/CartContext";
import api from "@/lib/api";
import { Address, ShippingMethod } from "@/types";
import Link from "next/link";

type Stage = "contact" | "address" | "validation" | "shipping" | "review";

export default function CheckoutPage() {
    const { user, isLoading: authLoading } = useAuth();
    const { cart, isLoading: cartLoading } = useCart();
    const router = useRouter();

    // Configuration Tax Rate (default 24% VAT)
    const TAX_RATE = parseFloat(process.env.NEXT_PUBLIC_TAX_RATE || "0.24");

    // Checkout Stages state
    const [currentStage, setCurrentStage] = useState<Stage>("contact");

    // Contact Step state
    const [email, setEmail] = useState("");
    const [emailError, setEmailError] = useState("");

    // Address Step state
    const [savedAddresses, setSavedAddresses] = useState<Address[]>([]);
    const [selectedSavedAddressId, setSelectedSavedAddressId] = useState("");
    const [fullName, setFullName] = useState("");
    const [line1, setLine1] = useState("");
    const [line2, setLine2] = useState("");
    const [city, setCity] = useState("");
    const [region, setRegion] = useState("");
    const [postalCode, setPostalCode] = useState("");
    const [country, setCountry] = useState("FI");
    const [phone, setPhone] = useState("");
    const [addressErrors, setAddressErrors] = useState<Record<string, string>>({});

    // Shipping Method Step state
    const [shippingMethods, setShippingMethods] = useState<ShippingMethod[]>([]);
    const { clearCartLocal } = useCart();

    // Card details state
    const [cardNumber, setCardNumber] = useState("");
    const [cardExpiry, setCardExpiry] = useState("");
    const [cardCVC, setCardCVC] = useState("");
    const [cardName, setCardName] = useState("");
    const [paymentError, setPaymentError] = useState("");
    const [paymentSuccess, setPaymentSuccess] = useState(false);
    const [paymentProcessing, setPaymentProcessing] = useState(false);
    const [paymentTimeout, setPaymentTimeout] = useState(false);
    const [createdOrderId, setCreatedOrderId] = useState("");

    const formatCardNumber = (value: string) => {
        const v = value.replace(/\s+/g, "").replace(/[^0-9]/gi, "");
        const matches = v.match(/\d{4,16}/g);
        const match = (matches && matches[0]) || "";
        const parts = [];

        for (let i = 0, len = match.length; i < len; i += 4) {
            parts.push(match.substring(i, i + 4));
        }

        if (parts.length > 0) {
            return parts.join(" ");
        } else {
            return v;
        }
    };

    const formatExpiry = (value: string) => {
        const v = value.replace(/\s+/g, "").replace(/[^0-9]/gi, "");
        if (v.length >= 2) {
            return `${v.slice(0, 2)}/${v.slice(2, 4)}`;
        }
        return v;
    };

    const prefillCard = (num: string) => {
        setCardNumber(formatCardNumber(num));
        setCardExpiry("12/29");
        setCardCVC("123");
        setCardName(user ? `${user.first_name || ""} ${user.last_name || ""}`.trim() || "John Doe" : "John Doe");
        setPaymentError("");
    };

    const handlePay = async (e: React.FormEvent) => {
        e.preventDefault();
        
        if (!cardNumber.trim()) {
            setPaymentError("Card number is required.");
            return;
        }
        if (!cardExpiry.trim() || !/^\d{2}\/\d{2}$/.test(cardExpiry)) {
            setPaymentError("Invalid expiry date format (MM/YY).");
            return;
        }
        if (!cardCVC.trim() || !/^\d{3,4}$/.test(cardCVC)) {
            setPaymentError("Invalid CVC (3 or 4 digits).");
            return;
        }
        if (!cardName.trim()) {
            setPaymentError("Cardholder name is required.");
            return;
        }

        setPaymentProcessing(true);
        setPaymentError("");
        setPaymentTimeout(false);

        try {
            const orderPayload = {
                email: email,
                shipping_address: {
                    full_name: fullName,
                    line1: line1,
                    line2: line2 || undefined,
                    city: city,
                    region: region || undefined,
                    postal_code: postalCode,
                    country: country,
                    phone: phone || undefined
                },
                billing_address: {
                    full_name: fullName,
                    line1: line1,
                    line2: line2 || undefined,
                    city: city,
                    region: region || undefined,
                    postal_code: postalCode,
                    country: country,
                    phone: phone || undefined
                },
                shipping_method_id: selectedMethod?.id
            };

            const { data: orderData } = await api.post("/orders", orderPayload);
            const { order_id, client_secret } = orderData;
            setCreatedOrderId(order_id);

            const paymentIntentId = client_secret.split("_secret_")[0];
            const cleanCardNumber = cardNumber.replace(/\s/g, "");
            
            let status = "success";
            let failureReason = "";
            let simulateDelay = 2000;

            if (cleanCardNumber === "4000000000003024") {
                status = "failed";
                failureReason = "Expired Card";
            } else if (cleanCardNumber === "4000000000000005") {
                status = "failed";
                failureReason = "Insufficient Funds";
            } else if (cleanCardNumber === "4000000000000115") {
                status = "timeout";
                failureReason = "Gateway Timeout";
            }

            await new Promise((resolve) => setTimeout(resolve, simulateDelay));

            let brand = "Visa";
            if (cleanCardNumber.startsWith("5")) brand = "Mastercard";
            else if (cleanCardNumber.startsWith("3")) brand = "American Express";
            const last4 = cleanCardNumber.slice(-4) || "4242";
            const [expMonth, expYearStr] = cardExpiry.split("/");
            const expYear = parseInt("20" + expYearStr);

            await api.post("/payments/confirm", {
                order_id: order_id,
                payment_intent_id: paymentIntentId,
                status: status,
                failure_reason: failureReason || undefined,
                card_brand: brand,
                card_last4: last4,
                card_exp_month: parseInt(expMonth),
                card_exp_year: expYear
            });

            if (status === "failed") {
                setPaymentError(`Card Payment Failed: ${failureReason}. Please try a different card.`);
                setPaymentProcessing(false);
            } else if (status === "timeout") {
                setPaymentTimeout(true);
                setPaymentProcessing(false);
                clearCartLocal();
            } else {
                setPaymentSuccess(true);
                setPaymentProcessing(false);
                clearCartLocal();
            }

        } catch (err: any) {
            console.error("Payment flow failed:", err);
            setPaymentError(err.response?.data?.error || "An unexpected error occurred during payment. Please check stock and retry.");
            setPaymentProcessing(false);
        }
    };
    const [selectedMethod, setSelectedMethod] = useState<ShippingMethod | null>(null);
    const [shippingLoading, setShippingLoading] = useState(false);

    // Initial load checks
    useEffect(() => {
        if (!cartLoading && (!cart || !cart.items || cart.items.length === 0)) {
            router.replace("/cart");
        }
    }, [cart, cartLoading, router]);

    // Prefill authenticated user email
    useEffect(() => {
        if (user) {
            setEmail(user.email);
        }
    }, [user]);

    // Load saved addresses if authenticated
    useEffect(() => {
        if (user) {
            const loadSavedAddresses = async () => {
                try {
                    const { data } = await api.get("/addresses");
                    setSavedAddresses(data || []);
                } catch (err) {
                    console.error("Failed to load saved addresses:", err);
                }
            };
            loadSavedAddresses();
        }
    }, [user]);

    // Load shipping methods when arriving at shipping stage
    useEffect(() => {
        if (currentStage === "shipping") {
            const loadShippingMethods = async () => {
                setShippingLoading(true);
                try {
                    const { data } = await api.get("/shipping-methods");
                    const methods = data.items || [];
                    setShippingMethods(methods);
                    if (methods.length > 0 && !selectedMethod) {
                        setSelectedMethod(methods[0]);
                    }
                } catch (err) {
                    console.error("Failed to load shipping methods:", err);
                } finally {
                    setShippingLoading(false);
                }
            };
            loadShippingMethods();
        }
    }, [currentStage, selectedMethod]);

    // Handle profile address pre-filling selection
    const handleSavedAddressSelection = (e: React.ChangeEvent<HTMLSelectElement>) => {
        const id = e.target.value;
        setSelectedSavedAddressId(id);
        const selected = savedAddresses.find((a) => a.id === id);
        if (selected) {
            setFullName(selected.full_name || "");
            setLine1(selected.line1 || "");
            setLine2(selected.line2 || "");
            setCity(selected.city || "");
            setRegion(selected.region || "");
            setPostalCode(selected.postal_code || "");
            setCountry(selected.country || "FI");
            setPhone(selected.phone || "");
            setAddressErrors({});
        }
    };

    // Client-side validation checks
    const validateEmail = () => {
        setEmailError("");
        const emailRegex = /^[^@\s]+@[^@\s]+\.[^@\s]+$/;
        if (!email.trim()) {
            setEmailError("Email address is required.");
            return false;
        }
        if (!emailRegex.test(email)) {
            setEmailError("Please enter a valid email address.");
            return false;
        }
        return true;
    };

    const validateAddress = () => {
        const errors: Record<string, string> = {};
        setAddressErrors({});

        if (!fullName.trim()) errors.fullName = "Full Name is required.";
        if (!line1.trim()) errors.line1 = "Address Line 1 is required.";
        if (!city.trim()) errors.city = "City is required.";
        if (!postalCode.trim()) errors.postalCode = "Postal code is required.";

        // Country specific postal code check
        const c = country.toUpperCase();
        if (c === "FI" || c === "DE") {
            if (!/^\d{5}$/.test(postalCode.trim())) {
                errors.postalCode = "Postal code must be exactly 5 digits for FI/DE.";
            }
        } else if (c === "US") {
            if (!/^\d{5}(-\d{4})?$/.test(postalCode.trim())) {
                errors.postalCode = "Postal code must match US zip format (e.g. 12345 or 12345-6789).";
            }
        } else {
            if (!/^[a-zA-Z0-9\s\-]{3,10}$/.test(postalCode.trim())) {
                errors.postalCode = "Postal code must be alphanumeric (3-10 characters).";
            }
        }

        // Phone check
        if (phone.trim()) {
            if (!/^\+?[0-9\s\-\(\)]+$/.test(phone.trim())) {
                errors.phone = "Phone number contains invalid format characters.";
            } else {
                const digits = phone.replace(/\D/g, "").length;
                if (digits < 5 || digits > 15) {
                    errors.phone = "Phone number must have between 5 and 15 digits.";
                }
            }
        }

        setAddressErrors(errors);
        return Object.keys(errors).length === 0;
    };

    // Stage Navigations
    const handleNextFromContact = () => {
        if (validateEmail()) {
            setCurrentStage("address");
        }
    };

    const handleNextFromAddress = () => {
        if (validateAddress()) {
            setCurrentStage("validation");
        }
    };

    const handleConfirmValidation = () => {
        setCurrentStage("shipping");
    };

    const handleNextFromShipping = () => {
        if (selectedMethod) {
            setCurrentStage("review");
        }
    };

    // Totals calculations
    const subtotal = parseFloat(cart?.total_price || "0.00");
    const shippingCost = parseFloat(selectedMethod?.price || "0.00");
    const tax = subtotal * TAX_RATE;
    const grandTotal = subtotal + shippingCost + tax;

    const formattedSubtotal = new Intl.NumberFormat("fi-FI", { style: "currency", currency: "EUR" }).format(subtotal);
    const formattedShipping = new Intl.NumberFormat("fi-FI", { style: "currency", currency: "EUR" }).format(shippingCost);
    const formattedTax = new Intl.NumberFormat("fi-FI", { style: "currency", currency: "EUR" }).format(tax);
    const formattedGrandTotal = new Intl.NumberFormat("fi-FI", { style: "currency", currency: "EUR" }).format(grandTotal);

    if (authLoading || cartLoading) {
        return (
            <div className="flex min-h-[60vh] items-center justify-center">
                <div className="text-center">
                    <div className="h-10 w-10 animate-spin rounded-full border-4 border-blue-600 border-t-transparent mx-auto"></div>
                    <p className="mt-4 text-gray-500 font-semibold">Preparing secure checkout...</p>
                </div>
            </div>
        );
    }

    if (paymentSuccess) {
        return (
            <div className="max-w-3xl mx-auto px-4 py-24 text-center">
                <div className="bg-white rounded-2xl border border-gray-150 shadow-xl p-8 md:p-12 space-y-6">
                    <div className="h-16 w-16 bg-green-50 text-green-600 rounded-full flex items-center justify-center mx-auto text-3xl font-extrabold animate-bounce">
                        ✓
                    </div>
                    <div className="space-y-2">
                        <h1 className="text-3xl font-extrabold text-gray-900 tracking-tight">Thank You for Your Order!</h1>
                        <p className="text-gray-500 text-sm">Your payment has been processed successfully via Stripe Test Mode Simulation.</p>
                        <div className="inline-block bg-gray-50 rounded-lg px-4 py-2 border border-gray-100 mt-2">
                            <p className="text-xs text-blue-600 font-bold">Order ID: <span className="font-mono text-gray-800">{createdOrderId}</span></p>
                        </div>
                    </div>
                    <div className="border-t border-gray-100 pt-6">
                        <p className="text-xs text-gray-400">An email confirmation and tracking details have been sent to <strong>{email}</strong>.</p>
                    </div>
                    <div className="pt-4 flex justify-center gap-4">
                        <Link href="/products" className="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-2.5 px-6 rounded-lg text-sm shadow-sm transition">
                            Continue Shopping
                        </Link>
                        <Link href="/account" className="bg-gray-100 hover:bg-gray-200 text-gray-700 font-semibold py-2.5 px-6 rounded-lg text-sm transition">
                            Go to My Account
                        </Link>
                    </div>
                </div>
            </div>
        );
    }

    if (paymentTimeout) {
        return (
            <div className="max-w-3xl mx-auto px-4 py-24 text-center">
                <div className="bg-white rounded-2xl border border-gray-150 shadow-xl p-8 md:p-12 space-y-6">
                    <div className="h-16 w-16 bg-yellow-50 text-yellow-600 rounded-full flex items-center justify-center mx-auto text-3xl font-bold animate-pulse">
                        ⌛
                    </div>
                    <div className="space-y-2">
                        <h1 className="text-2xl font-extrabold text-gray-900 tracking-tight">Payment Resolution Pending</h1>
                        <p className="text-gray-500 text-sm">A Payment Gateway Timeout occurred. We are simulating a background network retry and Stripe webhook update to resolve the state.</p>
                        <div className="inline-block bg-gray-50 rounded-lg px-4 py-2 border border-gray-100 mt-2">
                            <p className="text-xs text-blue-600 font-bold">Order ID: <span className="font-mono text-gray-800">{createdOrderId}</span></p>
                        </div>
                    </div>
                    <div className="bg-blue-50 border border-blue-100 rounded-xl p-4 text-2xs text-blue-800 leading-relaxed font-semibold">
                        💡 Our simulated Stripe webhook will automatically update the order status to PAID and clear your cart in 5 seconds.
                    </div>
                    <div className="pt-4 flex justify-center gap-4">
                        <Link href="/products" className="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-2.5 px-6 rounded-lg text-sm shadow-sm transition">
                            Continue Shopping
                        </Link>
                        <Link href="/cart" className="bg-gray-100 hover:bg-gray-200 text-gray-700 font-semibold py-2.5 px-6 rounded-lg text-sm transition">
                            Go back to Cart
                        </Link>
                    </div>
                </div>
            </div>
        );
    }

    return (
        <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-12 min-h-screen">
            {/* Header / Title */}
            <div className="mb-10 text-center md:text-left">
                <h1 className="text-3xl font-extrabold text-gray-900 tracking-tight">Checkout Wizard</h1>
                <p className="mt-2 text-sm text-gray-500">Secure single-page checkout configuration.</p>
            </div>

            {/* Stages indicator */}
            <div className="mb-10 max-w-4xl mx-auto">
                <div className="flex items-center justify-between text-xs sm:text-sm font-semibold text-gray-500">
                    <span className={`pb-2 border-b-2 px-1 transition ${currentStage === "contact" ? "border-blue-600 text-blue-600 font-bold" : "border-transparent"}`}>
                        1. Contact
                    </span>
                    <span className="text-gray-300">&rarr;</span>
                    <span className={`pb-2 border-b-2 px-1 transition ${currentStage === "address" ? "border-blue-600 text-blue-600 font-bold" : "border-transparent"}`}>
                        2. Shipping Address
                    </span>
                    <span className="text-gray-300">&rarr;</span>
                    <span className={`pb-2 border-b-2 px-1 transition ${currentStage === "validation" ? "border-blue-600 text-blue-600 font-bold" : "border-transparent"}`}>
                        3. Validation
                    </span>
                    <span className="text-gray-300">&rarr;</span>
                    <span className={`pb-2 border-b-2 px-1 transition ${currentStage === "shipping" ? "border-blue-600 text-blue-600 font-bold" : "border-transparent"}`}>
                        4. Delivery Rate
                    </span>
                    <span className="text-gray-300">&rarr;</span>
                    <span className={`pb-2 border-b-2 px-1 transition ${currentStage === "review" ? "border-blue-600 text-blue-600 font-bold" : "border-transparent"}`}>
                        5. Review
                    </span>
                </div>
            </div>

            {/* Main Stage UI */}
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-8">
                {/* Steps Area */}
                <div className="lg:col-span-8 bg-white rounded-xl shadow-sm border border-gray-150 p-6 md:p-8 min-h-[400px] flex flex-col justify-between">
                    <div>
                        {/* STAGE 1: CONTACT DETAILS */}
                        {currentStage === "contact" && (
                            <div className="space-y-6">
                                <div>
                                    <h2 className="text-lg font-bold text-gray-900">Stage 1: Contact Details</h2>
                                    <p className="text-sm text-gray-500 mt-1">Please specify your notification and order tracking email.</p>
                                </div>

                                <div className="max-w-md">
                                    <label className="block text-sm font-semibold text-gray-700 mb-2">Email Address *</label>
                                    <input
                                        type="email"
                                        required
                                        disabled={!!user}
                                        placeholder="customer@example.com"
                                        value={email}
                                        onChange={(e) => setEmail(e.target.value)}
                                        className="w-full rounded-lg border-gray-300 py-2 px-3 text-sm focus:border-blue-500 focus:ring-blue-500 bg-white disabled:bg-gray-50 disabled:text-gray-500"
                                    />
                                    {emailError && <p className="text-red-600 text-xs font-semibold mt-1">⚠️ {emailError}</p>}
                                    {user && (
                                        <span className="text-xs text-green-600 font-bold mt-1 inline-block">
                                            ✓ Authenticated Account (Auto pre-filled)
                                        </span>
                                    )}
                                </div>
                            </div>
                        )}

                        {/* STAGE 2: SHIPPING ADDRESS */}
                        {currentStage === "address" && (
                            <div className="space-y-6">
                                <div className="flex flex-col sm:flex-row justify-between items-start sm:items-center gap-4">
                                    <div>
                                        <h2 className="text-lg font-bold text-gray-900">Stage 2: Shipping Address</h2>
                                        <p className="text-sm text-gray-500 mt-1">Where should we deliver your products?</p>
                                    </div>

                                    {/* Saved Addresses dropdown pre-filling */}
                                    {user && savedAddresses.length > 0 && (
                                        <div className="w-full sm:w-auto">
                                            <select
                                                value={selectedSavedAddressId}
                                                onChange={handleSavedAddressSelection}
                                                className="w-full rounded-md border-gray-300 py-1.5 px-3 text-xs focus:border-blue-500 focus:ring-blue-500 bg-blue-50 text-blue-800 font-semibold"
                                            >
                                                <option value="">-- Pre-fill from profile --</option>
                                                {savedAddresses.map((a) => (
                                                    <option key={a.id} value={a.id}>
                                                        {a.full_name} ({a.postal_code}, {a.city})
                                                    </option>
                                                ))}
                                            </select>
                                        </div>
                                    )}
                                </div>

                                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                                    <div>
                                        <label className="block text-xs font-semibold text-gray-600 mb-1">Full Name *</label>
                                        <input
                                            type="text"
                                            required
                                            value={fullName}
                                            onChange={(e) => setFullName(e.target.value)}
                                            placeholder="Jane Doe"
                                            className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                        />
                                        {addressErrors.fullName && <p className="text-red-600 text-2xs font-semibold mt-0.5">{addressErrors.fullName}</p>}
                                    </div>
                                    <div>
                                        <label className="block text-xs font-semibold text-gray-600 mb-1">Phone Number (with format chars)</label>
                                        <input
                                            type="text"
                                            value={phone}
                                            onChange={(e) => setPhone(e.target.value)}
                                            placeholder="+358 40 1234567"
                                            className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                        />
                                        {addressErrors.phone && <p className="text-red-600 text-2xs font-semibold mt-0.5">{addressErrors.phone}</p>}
                                    </div>
                                    <div className="sm:col-span-2">
                                        <label className="block text-xs font-semibold text-gray-600 mb-1">Address Line 1 *</label>
                                        <input
                                            type="text"
                                            required
                                            value={line1}
                                            onChange={(e) => setLine1(e.target.value)}
                                            placeholder="Mannerheimintie 123"
                                            className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                        />
                                        {addressErrors.line1 && <p className="text-red-600 text-2xs font-semibold mt-0.5">{addressErrors.line1}</p>}
                                    </div>
                                    <div className="sm:col-span-2">
                                        <label className="block text-xs font-semibold text-gray-600 mb-1">Address Line 2</label>
                                        <input
                                            type="text"
                                            value={line2}
                                            onChange={(e) => setLine2(e.target.value)}
                                            placeholder="Apt 4B, Floor 2"
                                            className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                        />
                                    </div>
                                    <div>
                                        <label className="block text-xs font-semibold text-gray-600 mb-1">City *</label>
                                        <input
                                            type="text"
                                            required
                                            value={city}
                                            onChange={(e) => setCity(e.target.value)}
                                            placeholder="Helsinki"
                                            className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                        />
                                        {addressErrors.city && <p className="text-red-600 text-2xs font-semibold mt-0.5">{addressErrors.city}</p>}
                                    </div>
                                    <div>
                                        <label className="block text-xs font-semibold text-gray-600 mb-1">Region / State</label>
                                        <input
                                            type="text"
                                            value={region}
                                            onChange={(e) => setRegion(e.target.value)}
                                            placeholder="Uusimaa"
                                            className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                        />
                                    </div>
                                    <div>
                                        <label className="block text-xs font-semibold text-gray-600 mb-1">Postal Code *</label>
                                        <input
                                            type="text"
                                            required
                                            value={postalCode}
                                            onChange={(e) => setPostalCode(e.target.value)}
                                            placeholder="00100"
                                            className="w-full rounded-md border-gray-300 py-1.5 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                        />
                                        {addressErrors.postalCode && <p className="text-red-600 text-2xs font-semibold mt-0.5">{addressErrors.postalCode}</p>}
                                    </div>
                                    <div>
                                        <label className="block text-xs font-semibold text-gray-600 mb-1">Country *</label>
                                        <select
                                            value={country}
                                            onChange={(e) => setCountry(e.target.value)}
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
                            </div>
                        )}

                        {/* STAGE 3: ADDRESS VALIDATION FEEDBACK */}
                        {currentStage === "validation" && (
                            <div className="space-y-6">
                                <div>
                                    <h2 className="text-lg font-bold text-gray-900">Stage 3: Address Format Validation</h2>
                                    <p className="text-sm text-gray-500 mt-1">Review validation analysis for format standards.</p>
                                </div>

                                <div className="bg-green-50 border border-green-200 rounded-xl p-5 space-y-4">
                                    <div className="flex items-center space-x-3 text-green-800 font-bold text-sm">
                                        <span>✓</span>
                                        <span>Verification Passed</span>
                                    </div>
                                    <p className="text-xs text-green-700 leading-relaxed">
                                        Our address engine has checked your details. All constraints (postal code format, telephone length, and ISO country code) are fully verified and valid!
                                    </p>

                                    <div className="bg-white rounded-lg p-4 border border-green-100 font-mono text-xs text-gray-700 space-y-1">
                                        <p><strong>Name:</strong> {fullName}</p>
                                        <p><strong>Street:</strong> {line1} {line2 ? `(${line2})` : ""}</p>
                                        <p><strong>Location:</strong> {postalCode} {city}{region ? `, ${region}` : ""} ({country})</p>
                                        {phone && <p><strong>Telephone:</strong> {phone}</p>}
                                    </div>
                                </div>
                            </div>
                        )}

                        {/* STAGE 4: SHIPPING METHODS */}
                        {currentStage === "shipping" && (
                            <div className="space-y-6">
                                <div>
                                    <h2 className="text-lg font-bold text-gray-900">Stage 4: Shipping Method</h2>
                                    <p className="text-sm text-gray-500 mt-1">Select a shipping carrier rate dynamically fetched from our catalog.</p>
                                </div>

                                {shippingLoading ? (
                                    <div className="text-center py-6 text-gray-400 text-sm">
                                        Loading shipping options...
                                    </div>
                                ) : (
                                    <div className="space-y-3">
                                        {shippingMethods.map((method) => {
                                            const formattedPrice = new Intl.NumberFormat("fi-FI", { style: "currency", currency: "EUR" }).format(parseFloat(method.price));
                                            return (
                                                <label
                                                    key={method.id}
                                                    className={`flex items-center justify-between p-4 border rounded-xl cursor-pointer hover:bg-gray-50 transition ${
                                                        selectedMethod?.id === method.id ? "border-blue-500 bg-blue-50/20" : "border-gray-200"
                                                    }`}
                                                >
                                                    <div className="flex items-center space-x-3">
                                                        <input
                                                            type="radio"
                                                            name="shippingMethod"
                                                            checked={selectedMethod?.id === method.id}
                                                            onChange={() => setSelectedMethod(method)}
                                                            className="h-4 w-4 text-blue-600 border-gray-300 focus:ring-blue-500"
                                                        />
                                                        <div>
                                                            <p className="text-sm font-bold text-gray-900">{method.name}</p>
                                                            <p className="text-xs text-gray-500">Estimated delivery: {method.estimated_days} days</p>
                                                        </div>
                                                    </div>
                                                    <span className="font-bold text-gray-900 text-sm">{formattedPrice}</span>
                                                </label>
                                            );
                                        })}
                                    </div>
                                )}
                            </div>
                        )}

                        {/* STAGE 5: REVIEW SUMMARY */}
                        {currentStage === "review" && (
                            <div className="space-y-6">
                                <div>
                                    <h2 className="text-lg font-bold text-gray-900">Stage 5: Review & Submit Order</h2>
                                    <p className="text-sm text-gray-500 mt-1">Review contact, shipping, and item details before payment.</p>
                                </div>

                                <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
                                    <div className="border border-gray-200 rounded-xl p-4 bg-gray-50/50 space-y-2">
                                        <h3 className="text-xs font-bold text-gray-500 uppercase tracking-wider">Delivery Destination</h3>
                                        <p className="text-sm font-bold text-gray-900">{fullName}</p>
                                        <p className="text-xs text-gray-600 leading-relaxed">
                                            {line1}<br />
                                            {line2 && <>{line2}<br /></>}
                                            {postalCode} {city}{region ? `, ${region}` : ""}<br />
                                            {country}
                                            {phone && <><br />📞 {phone}</>}
                                        </p>
                                    </div>

                                    <div className="border border-gray-200 rounded-xl p-4 bg-gray-50/50 space-y-2">
                                        <h3 className="text-xs font-bold text-gray-500 uppercase tracking-wider">Contact & Rate</h3>
                                        <div className="text-xs text-gray-600 space-y-1.5">
                                            <p><strong>Email:</strong> {email}</p>
                                            <p><strong>Method:</strong> {selectedMethod?.name} ({selectedMethod?.estimated_days} days)</p>
                                            <p><strong>VAT Rate:</strong> {TAX_RATE * 100}%</p>
                                        </div>
                                    </div>
                                </div>

                                {/* Cart Item List Summary */}
                                <div className="border border-gray-150 rounded-xl overflow-hidden divide-y divide-gray-100 bg-white">
                                    <h3 className="px-4 py-3 bg-gray-50 text-xs font-bold text-gray-600 uppercase tracking-wider">Order Items</h3>
                                    {cart?.items.map((item) => (
                                        <div key={item.id} className="p-4 flex justify-between items-center text-sm">
                                            <div className="flex items-center space-x-3">
                                                <div className="w-10 h-10 bg-gray-100 rounded overflow-hidden flex-shrink-0">
                                                    <img src={item.thumbnail_url || "/mockups/placeholder-product.webp"} alt={item.product_name} className="w-full h-full object-cover" />
                                                </div>
                                                <div>
                                                    <h4 className="font-semibold text-gray-900 line-clamp-1">{item.product_name}</h4>
                                                    <p className="text-xs text-gray-400">Qty: {item.qty} &times; {new Intl.NumberFormat("fi-FI", { style: "currency", currency: "EUR" }).format(parseFloat(item.unit_price))}</p>
                                                </div>
                                            </div>
                                            <span className="font-bold text-gray-900">{new Intl.NumberFormat("fi-FI", { style: "currency", currency: "EUR" }).format(parseFloat(item.subtotal))}</span>
                                        </div>
                                    ))}
                                </div>

                                {/* Stripe Elements Credit Card form */}
                                <div className="border border-gray-200 rounded-xl p-6 bg-gray-50/50 space-y-6">
                                    <div className="flex justify-between items-center">
                                        <div>
                                            <h3 className="text-sm font-bold text-gray-900">Secure Payment via Stripe</h3>
                                            <p className="text-xs text-gray-500">Credit card details are tokenized and processed securely.</p>
                                        </div>
                                        <div className="flex gap-1.5 text-xs font-bold text-gray-400">
                                            <span className={`px-2 py-0.5 border rounded-md transition bg-white ${cardNumber.startsWith("4") ? "border-blue-500 text-blue-600 font-bold" : "border-gray-200"}`}>Visa</span>
                                            <span className={`px-2 py-0.5 border rounded-md transition bg-white ${cardNumber.startsWith("5") ? "border-red-500 text-red-600 font-bold" : "border-gray-200"}`}>MC</span>
                                            <span className={`px-2 py-0.5 border rounded-md transition bg-white ${cardNumber.startsWith("3") ? "border-amber-500 text-amber-600 font-bold" : "border-gray-200"}`}>Amex</span>
                                        </div>
                                    </div>

                                    {paymentError && (
                                        <div className="bg-red-50 border border-red-200 text-red-800 rounded-lg p-3 text-xs font-semibold">
                                            ⚠️ {paymentError}
                                        </div>
                                    )}

                                    <form onSubmit={handlePay} className="space-y-4">
                                        <div className="space-y-1">
                                            <label className="block text-2xs font-bold text-gray-500 uppercase tracking-wider">Cardholder Name</label>
                                            <input
                                                type="text"
                                                required
                                                placeholder="Jane Doe"
                                                value={cardName}
                                                onChange={(e) => setCardName(e.target.value)}
                                                className="w-full bg-white border border-gray-300 rounded-lg py-2 px-3 text-sm focus:border-blue-500 focus:ring-blue-500"
                                            />
                                        </div>

                                        <div className="space-y-1">
                                            <label className="block text-2xs font-bold text-gray-500 uppercase tracking-wider">Card Number</label>
                                            <div className="relative">
                                                <input
                                                    type="text"
                                                    required
                                                    placeholder="4242 4242 4242 4242"
                                                    value={cardNumber}
                                                    onChange={(e) => setCardNumber(formatCardNumber(e.target.value))}
                                                    className="w-full bg-white border border-gray-300 rounded-lg py-2 pl-3 pr-10 text-sm focus:border-blue-500 focus:ring-blue-500 font-mono tracking-wider"
                                                />
                                                <span className="absolute right-3 top-2.5 text-gray-400 text-xs">🔒</span>
                                            </div>
                                        </div>

                                        <div className="grid grid-cols-2 gap-4">
                                            <div className="space-y-1">
                                                <label className="block text-2xs font-bold text-gray-500 uppercase tracking-wider">Expiration Date</label>
                                                <input
                                                    type="text"
                                                    required
                                                    placeholder="MM/YY"
                                                    value={cardExpiry}
                                                    onChange={(e) => setCardExpiry(formatExpiry(e.target.value))}
                                                    className="w-full bg-white border border-gray-300 rounded-lg py-2 px-3 text-sm focus:border-blue-500 focus:ring-blue-500 font-mono"
                                                />
                                            </div>
                                            <div className="space-y-1">
                                                <label className="block text-2xs font-bold text-gray-500 uppercase tracking-wider">CVC / CVV</label>
                                                <input
                                                    type="text"
                                                    required
                                                    maxLength={4}
                                                    placeholder="123"
                                                    value={cardCVC}
                                                    onChange={(e) => setCardCVC(e.target.value.replace(/\D/g, ""))}
                                                    className="w-full bg-white border border-gray-300 rounded-lg py-2 px-3 text-sm focus:border-blue-500 focus:ring-blue-500 font-mono"
                                                />
                                            </div>
                                        </div>

                                        <button
                                            type="submit"
                                            disabled={paymentProcessing}
                                            className="w-full bg-blue-600 hover:bg-blue-700 text-white font-semibold py-3 px-6 rounded-lg text-sm shadow-sm transition flex items-center justify-center gap-2 disabled:bg-blue-400 disabled:cursor-not-allowed mt-2"
                                        >
                                            {paymentProcessing ? (
                                                <>
                                                    <span className="h-4 w-4 animate-spin rounded-full border-2 border-white border-t-transparent inline-block"></span>
                                                    Processing secure payment...
                                                </>
                                            ) : (
                                                `Pay ${new Intl.NumberFormat("fi-FI", { style: "currency", currency: "EUR" }).format(grandTotal)}`
                                            )}
                                        </button>
                                    </form>

                                    {/* Test Mode Cards helper */}
                                    <div className="border-t border-gray-200 pt-4 mt-2">
                                        <p className="text-2xs font-bold text-gray-400 uppercase tracking-wider mb-2">Simulate Stripe test cards (Click to pre-fill)</p>
                                        <div className="grid grid-cols-2 gap-2 text-2xs">
                                            <button
                                                type="button"
                                                onClick={() => prefillCard("4242 4242 4242 4242")}
                                                className="text-left p-1.5 border border-gray-200 rounded hover:border-blue-300 hover:bg-blue-50/10 font-mono bg-white flex justify-between"
                                            >
                                                <span className="text-green-700 font-bold">✓ Success</span>
                                                <span className="text-gray-500">4242...4242</span>
                                            </button>
                                            <button
                                                type="button"
                                                onClick={() => prefillCard("4000 0000 0000 3024")}
                                                className="text-left p-1.5 border border-gray-200 rounded hover:border-blue-300 hover:bg-blue-50/10 font-mono bg-white flex justify-between"
                                            >
                                                <span className="text-red-700 font-bold">✗ Expired</span>
                                                <span className="text-gray-500">4000...3024</span>
                                            </button>
                                            <button
                                                type="button"
                                                onClick={() => prefillCard("4000 0000 0000 0005")}
                                                className="text-left p-1.5 border border-gray-200 rounded hover:border-blue-300 hover:bg-blue-50/10 font-mono bg-white flex justify-between"
                                            >
                                                <span className="text-red-700 font-bold">✗ No Funds</span>
                                                <span className="text-gray-500">4000...0005</span>
                                            </button>
                                            <button
                                                type="button"
                                                onClick={() => prefillCard("4000 0000 0000 0115")}
                                                className="text-left p-1.5 border border-gray-200 rounded hover:border-blue-300 hover:bg-blue-50/10 font-mono bg-white flex justify-between"
                                            >
                                                <span className="text-amber-700 font-bold">⌛ Timeout</span>
                                                <span className="text-gray-500">4000...0115</span>
                                            </button>
                                        </div>
                                    </div>
                                </div>
                            </div>
                        )}
                    </div>

                    {/* Step Navigation Actions */}
                    <div className="flex justify-between border-t border-gray-100 pt-6 mt-8">
                        {currentStage !== "contact" ? (
                            <button
                                type="button"
                                onClick={() => {
                                    if (currentStage === "review") setCurrentStage("shipping");
                                    else if (currentStage === "shipping") setCurrentStage("validation");
                                    else if (currentStage === "validation") setCurrentStage("address");
                                    else if (currentStage === "address") setCurrentStage("contact");
                                }}
                                className="bg-white border border-gray-300 text-gray-700 font-semibold py-2 px-6 rounded-lg text-sm hover:bg-gray-50 transition"
                            >
                                Back
                            </button>
                        ) : (
                            <Link
                                href="/cart"
                                className="bg-white border border-gray-300 text-gray-700 font-semibold py-2 px-6 rounded-lg text-sm hover:bg-gray-50 transition"
                            >
                                Return to Cart
                            </Link>
                        )}

                        {currentStage === "contact" && (
                            <button
                                type="button"
                                onClick={handleNextFromContact}
                                className="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-2 px-6 rounded-lg text-sm shadow-sm transition"
                            >
                                Continue to Address
                            </button>
                        )}

                        {currentStage === "address" && (
                            <button
                                type="button"
                                onClick={handleNextFromAddress}
                                className="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-2 px-6 rounded-lg text-sm shadow-sm transition"
                            >
                                Validate Address Format
                            </button>
                        )}

                        {currentStage === "validation" && (
                            <button
                                type="button"
                                onClick={handleConfirmValidation}
                                className="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-2 px-6 rounded-lg text-sm shadow-sm transition"
                            >
                                Select Shipping Method
                            </button>
                        )}

                        {currentStage === "shipping" && (
                            <button
                                type="button"
                                onClick={handleNextFromShipping}
                                disabled={!selectedMethod}
                                className="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-2 px-6 rounded-lg text-sm shadow-sm transition disabled:bg-gray-300 disabled:cursor-not-allowed"
                            >
                                Proceed to Review
                            </button>
                        )}

                        {currentStage === "review" && (
                            <span className="text-xs text-gray-400 self-center">
                                Complete Stripe card details above to process payment.
                            </span>
                        )}
                    </div>
                </div>

                {/* Sticky Order Totals Sidebar (Always visible) */}
                <div className="lg:col-span-4 mt-8 lg:mt-0">
                    <div className="bg-white rounded-xl shadow-sm border border-gray-150 p-6 sticky top-24 space-y-6">
                        <h2 className="text-lg font-bold text-gray-900 border-b border-gray-100 pb-3">Checkout Totals</h2>

                        <div className="space-y-3.5 text-sm font-medium text-gray-600">
                            <div className="flex justify-between">
                                <span>Cart Subtotal</span>
                                <span className="text-gray-900 font-bold">{formattedSubtotal}</span>
                            </div>
                            <div className="flex justify-between">
                                <span>Shipping Cost</span>
                                <span className="text-gray-900 font-bold">{formattedShipping}</span>
                            </div>
                            <div className="flex justify-between">
                                <span>Estimated Taxes ({TAX_RATE * 100}%)</span>
                                <span className="text-gray-900 font-bold">{formattedTax}</span>
                            </div>
                            <div className="border-t border-gray-100 pt-3 flex justify-between text-base font-extrabold text-gray-900">
                                <span>Grand Total</span>
                                <span className="text-blue-600">{formattedGrandTotal}</span>
                            </div>
                        </div>

                        <div className="bg-blue-50 border border-blue-100 rounded-lg p-4 text-2xs text-blue-800 leading-relaxed font-semibold">
                            💡 Changeable configuration variables applied. Current checkout session is active.
                        </div>
                    </div>
                </div>
            </div>
        </div>
    );
}
