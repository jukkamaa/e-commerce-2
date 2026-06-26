# 🛒 B2C E-Commerce Platform

A secure, high-performance, and fully observable Business-to-Consumer (B2C) e-commerce platform. The application is built using a modern **Go (Gin) REST API** backend coupled with a **Next.js (React)** frontend, and is containerized using **Docker Compose** alongside an observability stack (Grafana, Prometheus, Loki, Tempo) and developer tools like Mailpit.

> [!NOTE]
> For the complete system architecture, database schema, payment flow diagrams, and detailed security/observability explanations, refer to the System Documentation which is located in **/i-love-shopping2/docs/system_documentation.md**

---

## 📌 Table of Contents

- [🏗️ Tech Stack & Architecture](#-tech-stack--architecture)
  - [Backend (Go API)](#backend-go-api)
  - [Frontend (Next.js)](#frontend-nextjs)
  - [Infrastructure & Operations](#infrastructure--operations)
- [🛍️ Commerce & Order Management Features](#-commerce--order-management-features)
- [🔒 Security Features (Requirement Highlights)](#-security-features-requirement-highlights)
- [📊 Entity Relationship Diagram (ERD)](#-entity-relationship-diagram-erd)
- [📣 RabbitMQ Asynchronous Processing & DLQ Topology](#-rabbitmq-asynchronous-processing--dlq-topology)
  - [RabbitMQ Topology Design](#rabbitmq-topology-design)
  - [Asynchronous Event Routing Flow](#asynchronous-event-routing-flow)
  - [Dead Letter Queue (DLQ) Fallback](#dead-letter-queue-dlq-fallback)
- [🚀 Getting Started (Setup Instructions)](#-getting-started-setup-instructions)
  - [1. Prerequisites](#1-prerequisites)
  - [2. Environment Configuration](#2-environment-configuration)
  - [3. Running the Stack](#3-running-the-stack)
  - [4. Direct Access & Ports](#4-direct-access--ports)
- [🛠️ Database Administration & Utilities](#-database-administration--utilities)
  - [Accessing the Database CLI](#accessing-the-database-cli)
  - [Seeding Catalog Data manually](#seeding-catalog-data-manually)
- [🧪 Running Automated Tests](#-running-automated-tests)
  - [How to Run the Test Suite](#how-to-run-the-test-suite)
  - [Running Specific Tests (Recommended)](#running-specific-tests-recommended)

---

## 🏗️ Tech Stack & Architecture

### Backend (Go API)
* **Language & Framework:** Go 1.25, Gin Web Framework.
* **Database Driver:** `pgx` (PostgreSQL connection pool management).
* **Telemetry & Observability:** OpenTelemetry (OTel) for distributed tracing, Prometheus client for custom metrics, structured logging.

### Frontend (Next.js)
* **Framework:** Next.js 14+ (App Router), React, TypeScript.
* **Styling:** Custom Vanilla CSS for clean and highly interactive aesthetics.
* **Integrations:** `react-google-recaptcha` for anti-bot registration security, context-based state management.

### Infrastructure & Operations
* **Database:** PostgreSQL 16.
* **Mail Server:** Mailpit for local SMTP mail capture and testing.
* **Observability Suite:**
  * **Prometheus:** Metrics scraping and alerting.
  * **Loki:** Centralized log aggregation.
  * **Tempo:** Distributed trace storage.
  * **Grafana:** Visual dashboards mapping metrics, logs, and traces.

---

## 🛍️ Commerce & Order Management Features

The platform fully implements robust B2C e-commerce checkout and order processing workflows:

1. **Dual Cart Strategy:** Guest cart details are cached in HTTP-only cookies and merged securely into the PostgreSQL database upon user registration or login, respecting catalog stock levels.
2. **Single-Page Checkout:** Streamlined billing/shipping collection validating phone formats, ISO country codes, and country-specific postal codes (e.g. 5 digits for FI/DE, 5/9 digits for US). Saved profile details auto-fill for logged-in users.
3. **Secure Stripe Integration (Tokenization):** Utilizes secure Stripe Elements (hosted CardElement iframes) to handle card inputs, ensuring no sensitive cardholder details touch or reside on our application servers.
4. **Resilient Concurrency Safety:** Decrements catalog inventory atomically using database-level checks:
   ```sql
   UPDATE products SET stock_qty = stock_qty - $1 WHERE id = $2 AND stock_qty >= $1;
   ```
   This guarantees that simultaneous checkouts never drop inventory below zero, preventing overselling.
5. **Self-Service Order Management:** Provides order history tracking, status transitions, self-service cancellations on unprocessed orders (restoring catalog stock atomically), and payment retries for failed transactions.
6. **Order Filtering & Sorting:** Allows users to filter their order history list by status and sort by placement date (newest first / oldest first) directly within their account dashboard.
7. **Reliable RabbitMQ Queue Architecture:** Connects to RabbitMQ with a Dead Letter Exchange (`commerce.dlx`) and Dead Letter Queue (`commerce.dlq`) routing failures (e.g. SMTP downtimes) via `Nack(requeue=false)` to ensure no events are lost.
8. **Automated Verification:** Verified by a suite of 32 tests (Unit, Integration, and Security) covering cart services, pricing calculations, authentication, and DLQ routing.

---

## 🔒 Security Features (Requirement Highlights)

The platform is designed with a **secure-by-default** model to prevent common web vulnerabilities:

1. **Memory-Only Access Token Storage (XSS Prevention):** JWT access tokens are kept purely in frontend JavaScript memory (`auth.ts`). They are never stored in `localStorage` or `sessionStorage` to prevent credential leakage via XSS.
2. **Single-Use Refresh Token Rotation:** persistent sessions use HTTP-only, secure, SameSite cookies containing refresh tokens. Every token refresh revokes the old refresh token and issues a new pair.
3. **Automatic Token Reuse Detection:** If an actor attempts to reuse an already-revoked refresh token, the backend detects the breach, immediately invalidates all active sessions for that user, and raises a security alert.
4. **Token Revocation (Logout & Blacklisting):** Immediate access token revocation is handled via a database-backed JWT ID (`jti`) blacklist (`revoked_tokens` table) verified by GIN middleware on every authenticated request.
5. **Anti-Bot Registration CAPTCHA:** User registration forms are protected by Google reCAPTCHA v2 (both client-side rendering and backend validation).
6. **Two-Factor Authentication (2FA/TOTP):** Users can optionally activate TOTP-based 2FA. The backend generates a QR code and securely encrypts the secret key using the application key.
7. **Strict Input Validation & Parameterized Queries:** Robust validation of email formats and password complexity is enforced on both the client and server. Database queries are fully parameterized (using pgx placeholders) to eliminate SQL Injection (SQLi) risks.

---

## 📊 Entity Relationship Diagram (ERD)

The PostgreSQL schema contains 20 entities managing users, authorization, products, carts, checkout, payments, reviews, and audit logs:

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

## 📣 RabbitMQ Asynchronous Processing & DLQ Topology

To build a fault-tolerant, decoupled architecture, all payment state updates and user notification events pass through RabbitMQ.

### RabbitMQ Topology Design

* **Main Exchange:** `commerce.events` (Topic Exchange)
* **Dead Letter Exchange (DLX):** `commerce.dlx` (Fanout Exchange)
* **Queues & Routing Keys:**
  1. `payment.status` queue bound to `commerce.events` with routing key `payment.status` (configured with DLX `commerce.dlx`).
  2. `email.notifications` queue bound to `commerce.events` with routing key `email.notifications` (configured with DLX `commerce.dlx`).
  3. `commerce.dlq` (Dead Letter Queue) bound to `commerce.dlx`.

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

### Dead Letter Queue (DLQ) Fallback

If consumer processing fails (e.g. database down, SMTP service timeout):
1. The consumer rejects the message via `d.Nack(false, false)`.
2. Since `requeue = false`, RabbitMQ routes the message to the DLX (`commerce.dlx`).
3. The DLX routes the message to the DLQ (`commerce.dlq`) to prevent message loss and allow administration retries.

```mermaid
flowchart LR
    Queue["Active Queue: payment.status"]
    Consumer["API Worker Consumer"]
    DLX_Box["DLX: commerce.dlx"]
    DLQ_Box["DLQ: commerce.dlq"]

    Queue -->|Delivers| Consumer
    Consumer -->|Process Fails| Nack["Nack(requeue=false)"]
    Nack -->|Rerouted by Broker| DLX_Box
    DLX_Box -->|Stores for Audit| DLQ_Box
```

---

## 🚀 Getting Started (Setup Instructions)

### 1. Prerequisites
Ensure you have the following installed on your host system:
* **Docker** & **Docker Compose**
* **Go 1.25** (Optional, for host-level unit testing)
* **Node.js 20+** (Optional, for local frontend experiments)

### 2. Environment Configuration
The project loads configurations from a `.env` file located in the root directory. A template has been configured with local development defaults:
* Host database port mapping: `5432` (default PostgreSQL port).
* External reCAPTCHA keys (configured for standard localhost testing).
* **Local Wildcard DNS (nip.io):** To test features like Google OAuth on a local network or multiple devices, a valid domain name is required (Google OAuth redirect URIs do not support bare local IP addresses). The configuration uses `<IP>.nip.io` (e.g., `192.168.1.12.nip.io`) which automatically maps to your local IP address. This allows seamless OAuth callbacks and mobile testing on the same Wi-Fi without manual `/etc/hosts` changes.

### 3. Running the Stack
Launch the application and its sidecars directly using Docker Compose:

```bash
# Start all containers in detached mode and build images
docker compose up --build -d
```

To shut down the stack:
```bash
# Stop containers
docker compose stop

# Stop and remove containers and network
docker compose down
```

### 4. Direct Access & Ports
Once the containers are running, you can access the components at the following local URIs:

| Service | Local Address | Description |
| :--- | :--- | :--- |
| **Frontend UI** | `http://localhost:3000` | E-commerce storefront client (Next.js) |
| **API Backend** | `http://localhost:8080` | Go REST API backend (`/healthz` for healthcheck) |
| **Mailpit UI** | `http://localhost:8025` | Mock inbox capturing SMTP emails (e.g. password resets) |
| **Grafana** | `http://localhost:3002` | Metrics/logs dashboard (default credentials: `admin/admin`) |
| **Prometheus** | `http://localhost:9090` | Relational metrics scraping interface |
| **Loki** | `http://localhost:3100` | Log management API |
| **Tempo** | `http://localhost:3200` | Trace visualization API |

---

## 🛠️ Database Administration & Utilities

### Accessing the Database CLI
Interact directly with the PostgreSQL console inside the running container:
```bash
docker exec -it ecommerce-postgres psql -U app -d app
```

### Seeding Catalog Data manually
Load mock products and electronics categories for testing:
```bash
cat backend/tests/product_test.sql | docker exec -i ecommerce-postgres psql -U app -d app
```

---

## 🧪 Running Automated Tests

The codebase includes a comprehensive battery of tests (Unit, API Integration, and Security/Input Sanitization tests).

Since the production-ready Docker image for the API is built using a secure, minimal `distroless` base, it does not contain the Go compiler or toolchain. Therefore, tests should be run on your host machine while the auxiliary services (database, message queue) run in Docker.

### How to Run the Test Suite:

1. Ensure the Docker containers (especially the PostgreSQL database and RabbitMQ) are running:
   ```bash
   docker compose up -d
   ```

2. Run the tests from the `backend` directory, pointing `POSTGRES_PORT` to the host-mapped port `5432`:
   ```bash
   cd backend
   POSTGRES_PORT=5432 go test -v ./...
   ```

### Running Specific Tests (Recommended)

In Go, all files in a test directory belong to the same package (e.g. `tests`) and share helper functions (like `getEnv` in `product_repo_test.go` or `setupTestRouterAndDBWithMockStripe` in `order_payment_test.go`). 


```bash
cd backend
# Run a single test
POSTGRES_PORT=5432 go test -v ./tests -run TestCart_FullFlow

# Run all tests matching a prefix
POSTGRES_PORT=5432 go test -v ./tests -run TestOrderPayment_
```