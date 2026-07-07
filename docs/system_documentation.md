# 📘 B2C E-Commerce Platform - System Documentation

This document contains the complete system documentation for the Business-to-Consumer (B2C) e-commerce platform. It explains the high-level architecture, database schema, payment flow, messaging topology, security controls, observability stack, and testing strategy.

---

## 1. System Overview & Technology Stack

The platform is designed with a decoupled client-server architecture, using a modern single-page frontend application, a fast REST API backend, an event-driven messaging layer, and a comprehensive observability suite.

### Technology Stack
* **Frontend:** Next.js 14+ (App Router), React, TypeScript, and Custom Vanilla CSS (for performance and responsiveness).
* **Backend:** Go 1.25, Gin Web Framework, `pgx` PostgreSQL connection pool driver.
* **Database:** PostgreSQL 16 (relational storage, constraints, transaction management).
* **Message Broker:** RabbitMQ (decoupled asynchronous queues, dead-letter routing).
* **Mail Catcher:** Mailpit (local SMTP service capturing outbound confirmation/verification emails).
* **Observability Suite:** 
  * **Grafana:** Visualization dashboard.
  * **Prometheus:** Custom application metrics.
  * **Loki:** Structured log aggregation.
  * **Tempo:** Distributed tracing storage (via OpenTelemetry).

---

## 2. High-Level System Architecture

The following diagram illustrates how components communicate with each other. The Next.js frontend interacts with the Go API backend. Telemetry is collected by Prometheus, Loki, and Tempo, and visualized in Grafana. Decoupled tasks are published to RabbitMQ and consumed by backend worker goroutines.

```mermaid
graph TD
    %% Clients
    User["🌐 End User (Browser)"]

    %% Frontend App
    subgraph FrontendSuite ["Next.js Frontend Container"]
        NextJS["React Storefront App (App Router)"]
        AuthContext["Auth Context (Memory JWT)"]
        CartContext["Cart Context (Cookie Guest Cart)"]
        NextJS --- AuthContext
        NextJS --- CartContext
    end

    %% Backend API
    subgraph BackendSuite ["Go API Backend Container"]
        GinAPI["Gin HTTP REST Router"]
        
        %% Sub-components
        subgraph Services ["Business Logic Layer"]
            OrderSvc["Order Service"]
            AuthSvc["Auth Service"]
            CartSvc["Cart Service"]
            MailSvc["Mail Service"]
        end

        subgraph Repo ["Data Access Layer"]
            DB_Repo["Database Repositories"]
        end

        subgraph EventHandlers ["Queue Subscribers"]
            PaymentConsumer["Payment Consumer"]
            EmailConsumer["Email Consumer"]
        end

        GinAPI --> Services
        Services --> DB_Repo
        PaymentConsumer --> Services
        EmailConsumer --> Services
    end

    %% External Infrastructure
    subgraph Infrastructure ["Infrastructure Core"]
        PostgreSQL[("PostgreSQL 16 Database")]
        RabbitMQ[["RabbitMQ Message Broker"]]
        Mailpit["✉️ Mailpit SMTP Catcher"]
        StripeAPI["💳 Stripe API (External Payment Gateway)"]
    end

    %% Observability Stack
    subgraph Telemetry ["Observability Stack"]
        Prometheus[("Prometheus (Metrics)")]
        Loki[("Loki (Logs)")]
        Tempo[("Tempo (Distributed Tracing)")]
        Grafana["Grafana Dashboards"]
        
        Grafana --- Prometheus
        Grafana --- Loki
        Grafana --- Tempo
    end

    %% Communications
    User -->|HTTPS Requests| NextJS
    NextJS -->|REST API Requests / JSON| GinAPI
    NextJS -->|Stripe Elements card details| StripeAPI
    
    DB_Repo -->|SQL / Transactions| PostgreSQL
    Services -->|HTTP requests| StripeAPI
    
    %% Queue Routing
    Services -->|Publish Events| RabbitMQ
    RabbitMQ -->|Deliver message| PaymentConsumer
    RabbitMQ -->|Deliver message| EmailConsumer
    
    %% Email Delivery
    MailSvc -->|SMTP| Mailpit
    EmailConsumer -->|SMTP| Mailpit

    %% Telemetry hooks
    GinAPI & Services & PaymentConsumer -.->|OTLP Traces| Tempo
    GinAPI & Services -.->|Metrics Scraping| Prometheus
    GinAPI & Services & PaymentConsumer -.->|Structured Logs| Loki
```

---

## 3. Database Schema & ERD

The PostgreSQL database maintains relational integrity across 20 tables. The ERD details users, authorization, products, carts, checkout, shipping, payments, reviews, and audit logs.

### Database Design Rules
1. **Strong Data Integrity:** All foreign key constraints are enforced.
2. **PII Security:** User addresses and payment transaction metadata are encrypted before insertion (using AES-256-GCM symmetric encryption).
3. **Token Blacklisting:** JWT ID (`jti`) tokens are saved in a blacklist table upon logout to revoke access immediately.

```mermaid
erDiagram
    USERS {
        uuid id PK
        text email UK
        text password_hash
        user_role role
        boolean is_email_verified
        boolean is_verified
        boolean totp_enabled
        text totp_secret_encrypted
        timestamptz created_at
        timestamptz updated_at
    }

    OAUTH_ACCOUNTS {
        uuid id PK
        uuid user_id FK
        text provider
        text provider_user_id
        text access_token_encrypted
        text refresh_token_encrypted
        timestamptz created_at
    }

    REFRESH_TOKENS {
        uuid id PK
        uuid user_id FK
        text token_hash
        timestamptz expires_at
        timestamptz revoked_at
        uuid replaced_by FK
        timestamptz created_at
    }

    PASSWORD_RESETS {
        uuid id PK
        uuid user_id FK
        varchar token_hash
        timestamptz expires_at
        timestamptz created_at
    }

    EMAIL_VERIFICATIONS {
        uuid id PK
        uuid user_id FK
        varchar token_hash
        timestamptz expires_at
        timestamptz created_at
    }

    REVOKED_TOKENS {
        uuid id PK
        text jti UK
        timestamptz expires_at
        timestamptz created_at
    }

    CATEGORIES {
        uuid id PK
        text name
        uuid parent_id FK
    }

    PRODUCTS {
        uuid id PK
        text name
        text description
        numeric price
        int stock_qty
        uuid category_id FK
        text brand
        jsonb attributes
        numeric weight_metric
        numeric width_metric
        numeric height_metric
        numeric depth_metric
        numeric weight_imperial
        numeric width_imperial
        numeric height_imperial
        numeric depth_imperial
        timestamptz created_at
        timestamptz updated_at
    }

    PRODUCT_IMAGES {
        uuid id PK
        uuid product_id FK
        text url
        int sort_order
    }

    CARTS {
        uuid id PK
        uuid user_id FK
        text cart_token UK
        timestamptz created_at
        timestamptz updated_at
    }

    CART_ITEMS {
        uuid id PK
        uuid cart_id FK
        uuid product_id FK
        int qty
        numeric unit_price
        timestamptz created_at
    }

    ORDERS {
        uuid id PK
        uuid user_id FK
        text guest_email
        order_status status
        text currency
        numeric subtotal
        numeric shipping_total
        numeric tax_total
        numeric grand_total
        timestamptz created_at
        timestamptz updated_at
    }

    ORDER_ITEMS {
        uuid id PK
        uuid order_id FK
        uuid product_id FK
        int qty
        numeric unit_price
        timestamptz created_at
    }

    PAYMENTS {
        uuid id PK
        uuid order_id FK
        text provider
        text provider_ref
        payment_status status
        text failure_reason
        timestamptz created_at
        timestamptz updated_at
    }

    ADDRESSES {
        uuid id PK
        uuid user_id FK
        text full_name
        text line1
        text line2
        text city
        text region
        text postal_code
        text country
        text phone
        timestamptz created_at
    }

    ORDER_ADDRESSES {
        uuid order_id PK
        jsonb shipping_address
        jsonb billing_address
    }

    SHIPPING_METHODS {
        uuid id PK
        text name
        numeric price
        int estimated_days
        boolean active
    }

    REVIEWS {
        uuid id PK
        uuid product_id FK
        uuid user_id FK
        int rating
        text title
        text body
        boolean is_hidden
        timestamptz created_at
    }

    REVIEW_VOTES {
        uuid id PK
        uuid review_id FK
        uuid user_id FK
        boolean is_helpful
        timestamptz created_at
    }

    ADMIN_AUDIT_LOGS {
        uuid id PK
        uuid admin_user_id FK
        text action
        text target_type
        uuid target_id
        jsonb before
        jsonb after
        timestamptz created_at
    }

    USERS ||--o{ OAUTH_ACCOUNTS : "integrates"
    USERS ||--o{ REFRESH_TOKENS : "authenticates_via"
    USERS ||--o{ PASSWORD_RESETS : "requests"
    USERS ||--o{ EMAIL_VERIFICATIONS : "validates"
    USERS ||--o{ ADDRESSES : "saves"
    USERS ||--o{ CARTS : "owns"
    USERS ||--o{ ORDERS : "places"
    USERS ||--o{ REVIEWS : "writes"
    USERS ||--o{ REVIEW_VOTES : "submits"
    USERS ||--o{ ADMIN_AUDIT_LOGS : "performed_by"

    REFRESH_TOKENS ||--o| REFRESH_TOKENS : "rotated_to"

    CATEGORIES ||--o{ CATEGORIES : "subcategories"
    CATEGORIES ||--o{ PRODUCTS : "groups"
    PRODUCTS ||--o{ PRODUCT_IMAGES : "has"

    CARTS ||--o{ CART_ITEMS : "contains"
    PRODUCTS ||--o{ CART_ITEMS : "added_to"

    ORDERS ||--|| ORDER_ADDRESSES : "delivered_to"
    ORDERS ||--o{ ORDER_ITEMS : "contains"
    PRODUCTS ||--o{ ORDER_ITEMS : "ordered_in"
    ORDERS ||--o{ PAYMENTS : "billed_by"

    PRODUCTS ||--o{ REVIEWS : "evaluated_by"
    REVIEWS ||--o{ REVIEW_VOTES : "receives"
```

---

## 4. Checkout & Payment Flow (PCI DSS Compliant)

### PCI DSS Compliance & Scope Reduction
To ensure security, sensitive cardholder data (Primary Account Number - PAN, CVV, Card Expiration) must **never** be stored or transmitted through our servers. 

The application utilizes **Stripe Elements** to achieve this:
1. Card input fields are loaded in isolated `cardElement` `<iframe>` overlays hosted entirely by Stripe.
2. The user's input travels from the browser directly to Stripe's servers.
3. Our backend API only handles references (such as the PaymentIntent ID `pi_xxxx` and the ClientSecret `seti_xxxx`), ensuring we remain out of scope for strict PCI DSS audits.

### Payment & Order Lifecycle Sequence
The checkout sequence occurs in two stages: **synchronous checkout initiation** and **asynchronous fulfillment/email notification**.

```mermaid
sequenceDiagram
    autonumber
    actor Customer as Customer (Browser)
    participant Front as Next.js Storefront
    participant Back as Go API Backend
    participant DB as PostgreSQL DB
    participant Stripe as Stripe API (External)
    participant RMQ as RabbitMQ Broker

    Note over Customer, Stripe: Step 1: Synchronous Checkout & Payment Intent Creation
    Customer->>Front: Enter checkout details & click "Submit Payment"
    Front->>Back: POST /api/v1/orders (addresses, cart, shipping method)
    Back->>Back: Validate stock availability
    Back->>Stripe: Create PaymentIntent (Amount Cents, EUR)
    Stripe-->>Back: Return PaymentIntent Details (ID, ClientSecret)
    
    Back->>DB: Begin Transaction
    Back->>DB: Save Order metadata (Status: PENDING_PAYMENT)
    Back->>DB: Save Order Items
    Back->>DB: Save Encrypted Addresses (AES-GCM)
    Back->>DB: Save Encrypted Payment Transaction Record (Status: PENDING)
    Back->>DB: Commit Transaction
    
    Back-->>Front: Return Order ID & Stripe ClientSecret
    
    Note over Customer, Stripe: Step 2: Client-side Card Authorization
    Front->>Stripe: stripe.confirmCardPayment(clientSecret, cardElement)
    Stripe-->>Front: Return Authorization Outcome (Success/Failure)

    Note over Customer, Stripe: Step 3: Server Confirmation & Async Event Broadcast
    Front->>Back: POST /api/v1/payments/confirm (OrderID, PaymentIntentID)
    Back->>Stripe: Get PaymentIntent (Verify actual payment state)
    Stripe-->>Back: Return payment status (e.g. Succeeded) & Card Metadata
    Back->>DB: Encrypt & update Payment record (Status: SUCCESS, Card Brand, Last4)
    Back->>RMQ: Publish payment.status event to topic exchange
    Back-->>Front: Respond 200 OK (Updates checkout client UI)
    
    Note over Customer, RMQ: Step 4: Asynchronous Processing & Fulfillment (Worker Context)
    RMQ->>Back: Deliver payment.status event to consumer
    Back->>DB: Begin Transaction
    Back->>DB: Update Order Status to PAID
    Back->>DB: Decrement product stock levels atomically (resilience check)
    Back->>DB: Clear Customer's Shopping Cart
    Back->>DB: Commit Transaction
    Back->>RMQ: Publish email.notifications event (ORDER_CONFIRMATION)
    
    RMQ->>Back: Deliver email.notifications event to consumer
    Back->>Back: Dispatch order confirmation email (SMTP)
    Back-->>Customer: (User receives transaction confirmation email in client)
```

### Concurrency-Safe Stock Reservation
To prevent race conditions where multiple customers attempt to purchase the final item in stock simultaneously, the inventory decrement is executed atomically at the database query level:
```sql
UPDATE products 
SET stock_qty = stock_qty - $1 
WHERE id = $2 AND stock_qty >= $1;
```
If the remaining stock is less than the requested quantity `$1`, the update affects zero rows. The service layer verifies this row count and rolls back the order transaction, preventing overselling.

### Sensitive Data Encryption at Rest (AES-GCM 256)
Personal Identifiable Information (PII) is encrypted before storing it in the database.
* **Algorithm:** AES-GCM (Galois/Counter Mode) with 256-bit keys. GCM provides authenticated encryption, guaranteeing both **confidentiality** and **integrity** validation.
* **Fields Encrypted:**
  * **Addresses table:** `full_name`, `line1`, `line2`, `city`, `region`, `postal_code`, `country`, and `phone` are encrypted.
  * **Payments table:** `provider_ref` (Stripe intent references), `customer_email`, and the parsed JSON object `card_network_metadata` (consisting of brand name, last 4 digits, expiration dates) are encrypted.
* **Process:** During insertion, a secure random nonce is generated, prepended to the ciphertext, and stored as a Base64-encoded string. Upon querying, the repository extracts the nonce and decrypts the cipher text using the workspace encryption key.

---

## 5. Asynchronous Messaging & RabbitMQ Topology

The application decouples long-running operations (like stock deductions, cart clearing, and email notifications) from the main API thread using RabbitMQ.

### RabbitMQ Topology Design
* **Exchange:** `commerce.events` (Topic Exchange).
* **Queues & Bindings:**
  1. `payment.status` queue bound with routing key `payment.status`.
  2. `email.notifications` queue bound with routing key `email.notifications`.
* **DLX (Dead Letter Exchange):** `commerce.dlx` (Fanout Exchange).
* **DLQ (Dead Letter Queue):** `commerce.dlq` bound to `commerce.dlx`.

### Asynchronous Event Routing Flow
```mermaid
flowchart TD
    Exchange["commerce.events (Topic Exchange)"]
    DLX["commerce.dlx (Fanout DLX Exchange)"]
    
    Q_Payment["payment.status (Queue)"]
    Q_Email["email.notifications (Queue)"]
    Q_DLQ["commerce.dlq (Dead Letter Queue)"]
    
    Exchange -->|routing: payment.status| Q_Payment
    Exchange -->|routing: email.notifications| Q_Email
    
    Q_Payment -.->|Process Fails: Nack requeue=false| DLX
    Q_Email -.->|Process Fails: Nack requeue=false| DLX
    
    DLX --> Q_DLQ
```

### Dead Letter Queue (DLQ) Fallback Design
If consumer processing fails (for example, if the database is temporarily locked or the SMTP email server is down):
1. The backend consumer captures the error and issues a `Nack(multiple=false, requeue=false)` to RabbitMQ.
2. Because `requeue = false` and the queue is declared with the `x-dead-letter-exchange` argument, RabbitMQ redirects the message to `commerce.dlx`.
3. The fanout DLX delivers the message to the audit dead letter queue `commerce.dlq`.
4. This keeps the active queue unblocked and stores the failed payload for administrative analysis and retries.

---

## 6. Security Architecture & Controls

The system implements a **secure-by-default** model to prevent credential theft, session hijacking, and automated abuse.

### Access Token Storage & Rotation (XSS Prevention)
* **JWT Access Tokens:** Stored strictly in **frontend memory** (`auth.ts`). They are never saved in `localStorage` or `sessionStorage`, making it impossible for malicious scripts to steal them via Cross-Site Scripting (XSS).
* **Refresh Tokens:** Issued inside HTTP-only, secure, SameSite cookies. These cookies are inaccessible to frontend JavaScript.
* **Refresh Token Rotation (RTR):** Every silent token refresh revokes the old refresh token and issues a new pair.
* **Token Reuse Detection:** If a revoked refresh token is reused, the backend detects the breach, immediately invalidates all active sessions for that user to prevent session hijacking, and triggers a security alert.

### Two-Factor Authentication (2FA/TOTP)
Users can secure their accounts using time-based one-time passwords (TOTP):
1. The user requests 2FA setup; the backend generates a secure seed.
2. The seed is encrypted with the application key and saved in the `totp_secret_encrypted` database column.
3. The user scans the generated QR code using an authenticator app.
4. Future logins require the primary credentials followed by a 6-digit verification code.

### Anti-Bot Google reCAPTCHA
User registration is protected by Google reCAPTCHA v2. The frontend renders the widget, and the backend verifies the client token before processing registration details.

---

## 7. Observability, Tracing & Metrics Stack

Telemetry is built in from the ground up, allowing developers to monitor the health and performance of the e-commerce engine.

### OpenTelemetry (OTel) Distributed Tracing
Distributed tracing tracks requests across boundaries.
* **Context Propagation:** When the frontend issues a fetch request, it passes trace context headers (e.g. W3C traceparent). The Go backend extracts this trace id to correlate frontend and backend logs.
* **RabbitMQ Context Preservation:** When the backend publishes a message to RabbitMQ, it injects trace context details into the AMQP headers. The consumer worker extracts these headers on delivery and spins up a child trace span, preserving the trace path.

```mermaid
flowchart LR
    NextJS["Next.js Frontend"]
    Gin["Gin REST HTTP API"]
    RMQ["RabbitMQ Queue"]
    Worker["Async Worker Task"]

    NextJS -->|TraceContext HTTP Headers| Gin
    Gin -->|TraceContext AMQP Headers| RMQ
    RMQ -->|Read headers & trace span| Worker
```

### Custom Prometheus Metrics
The application exposes an endpoint `/metrics` scraped by Prometheus. Custom metrics include:
* `ecommerce_checkout_started_total` (Counter): Tracks checkout flows started.
* `ecommerce_payment_processed_total` (Counter Vector): Labeled by `status` (success/failed) and `provider` (stripe) to monitor payment success rates.
* `ecommerce_order_processing_latency_seconds` (Histogram): Tracks time elapsed from queue delivery to inventory deduction and cart clearing.

---

## 8. Testing and Verification Strategy

The application includes a comprehensive test suite of **32 automated tests** covering multiple layers:

### 1. Unit Testing
* **Cart Calculations (`cart_service_test.go`):** Validates guest-to-user cart merging, quantity updates, and items clearance.
* **Pricing Calculations (`order_calc_test.go`):** Validates subtotals, tax adjustments (24% VAT), shipping additions, and overall grand totals.

### 2. Integration Flow Testing
* **Checkout Flow (`checkout_flow_test.go`):** Simulates registration, checkout processing, Stripe payment intent setup, address validation, and email dispatch.
* **Edge-case Payment Handling (`order_payment_test.go`):**
  * `TestOrderPayment_RealSuccess`: Simulates successful Stripe card payments.
  * `TestOrderPayment_RealExpiredCard`: Simulates card validation failures using Stripe's mock expired cards (e.g., card ending in `0069`).
  * `TestOrderPayment_Idempotence`: Asserts that confirming the same payment intent multiple times is handled idempotently.
  * `TestOrderPayment_StripeAPIDown_Rollback`: Simulates payment failures or network errors, verifying that the database rolls back correctly.

### 3. Queue Topology Testing
* **DLQ Routing (`rabbitmq_dlq_test.go`):** Publishes a message that triggers a consumer error. Asserts that the consumer issues a `Nack(requeue=false)` and that RabbitMQ routes the failed message to `commerce.dlq`.

### Complete Test Registry
Below is the comprehensive list of backend test files and their purposes in the [backend/tests](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests) directory:

| Test File | Test Targets / Functions | Verification Purpose |
| :--- | :--- | :--- |
| [api_integration_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/api_integration_test.go) | `TestAPIIntegration_Endpoints` | Validates end-to-end API routing, middleware execution, context propagation, and JSON responses. |
| [cart_service_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/cart_service_test.go) | `TestCartService_DuplicatesAndSubtotals` | Verifies cart-specific business logic including item duplicates, subtotal calculations, and cart merging. |
| [cart_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/cart_test.go) | `TestCart_FullFlow`, `TestCartService_StockValidation` | Validates complete lifecycle cart changes, item addition/subtraction, and thread-safe stock validation locks. |
| [checkout_flow_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/checkout_flow_test.go) | `TestCheckoutFlow_RegistrationAndAuth`, `TestCheckoutFlow_CheckoutAndPayment` | Simulates guest user flow: registration, auth token retrieval, checkout validation, order placement, and email dispatch. |
| [encryption_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/encryption_test.go) | `TestEncryptionAtRest` | Asserts that sensitive columns (email, addresses) are encrypted in the database and transparently decrypted in models. |
| [faceted_search_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/faceted_search_test.go) | `TestFacetedSearchAndSuggestions` | Verifies database search query filters, category facets, and search suggestion completions. |
| [jwt_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/jwt_test.go) | `TestJWT_TokenHandling` | Verifies JWT access token generation, claims validation, and signature verification. |
| [order_calc_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/order_calc_test.go) | `TestOrderCalc_Pricing` | Validates tax/VAT computations (e.g. 24% VAT), shipping tier fees, and grand total calculations. |
| [order_management_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/order_management_test.go) | `TestOrderManagement_SelfServiceCancel_PendingPayment`, `TestOrderManagement_SelfServiceCancel_Paid_RollbackStock`, `TestOrderManagement_AdminTransitions_BlockCancelOnShipped`, `TestOrderManagement_PaymentRetryFlow` | Verifies state machine transitions for orders: cancellation by users, inventory restoration upon cancel, shipping limits, and retrying payment. |
| [order_payment_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/order_payment_test.go) | `TestOrderPayment_RealSuccess`, `TestOrderPayment_RealExpiredCard`, `TestOrderPayment_Idempotence`, `TestOrderPayment_StripeAPIDown_Rollback`, `TestOrderPayment_MismatchedIntent`, `TestOrderPayment_ConcurrentCheckout_LastItem` | Simulates payment flows: successful Stripe intents, expired cards, payment retry, idempotency keys, downstream rollbacks, and checkout race conditions. |
| [product_dimensions_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/product_dimensions_test.go) | `TestProductRepo_DimensionsAndWeights` | Verifies product package details (width, length, height, weight) used in shipping calculations. |
| [product_model_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/product_model_test.go) | `TestProductModel_Properties` | Asserts structural integrity and serialization tags of product models. |
| [product_repo_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/product_repo_test.go) | `TestProductRepo_List` | Verifies SQL database querying logic for listing and retrieving products. |
| [product_sorting_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/product_sorting_test.go) | `TestProductRepo_SortByRating`, `TestProductRepo_SortByRelevance` | Asserts correct ordering of products based on query relevance scores and average ratings. |
| [rabbitmq_dlq_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/rabbitmq_dlq_test.go) | `TestRabbitMQ_DLQ_Routing` | Verifies that consumer processing failures trigger a Nack without requeue and route to the DLQ exchange. |
| [security_input_validation_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/security_input_validation_test.go) | `TestSecurity_InputValidation` | Asserts that input sanitization functions correctly reject or neutralize XSS payloads. |
| [token_repo_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/token_repo_test.go) | `TestTokenRepo_Blacklist` | Verifies the token revocation registry used to implement refresh token rotation and revoke stolen tokens. |
| [validation_test.go](file:///home/jukka/koodSisu/AFS%20module/i-love-shopping2/backend/tests/validation_test.go) | `TestValidation_Email`, `TestValidation_Password`, `TestValidation_CountryCode`, `TestValidation_PostalCode`, `TestValidation_Phone` | Validates regex patterns and domain-specific rules for client input parameters. |
