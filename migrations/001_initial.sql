CREATE TABLE tenants (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 name text NOT NULL CHECK (length(name) BETWEEN 2 AND 120),
 mode text NOT NULL CHECK (mode IN ('testing','live')),
 active boolean NOT NULL DEFAULT true,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE users (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 tenant_id bigint UNIQUE REFERENCES tenants(id),
 name text NOT NULL,
 email text NOT NULL UNIQUE CHECK (email = lower(email)),
 password_hash text NOT NULL,
 role text NOT NULL CHECK (role IN ('superadmin','owner')),
 must_change_password boolean NOT NULL DEFAULT true,
 CHECK ((role = 'superadmin' AND tenant_id IS NULL) OR (role = 'owner' AND tenant_id IS NOT NULL))
);
CREATE UNIQUE INDEX one_superadmin ON users(role) WHERE role = 'superadmin';
CREATE TABLE sessions (
 token_hash text PRIMARY KEY,
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 csrf text NOT NULL,
 expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_expiry ON sessions(expires_at);
CREATE TABLE products (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 tenant_id bigint NOT NULL REFERENCES tenants(id),
 name text NOT NULL CHECK (length(name) BETWEEN 2 AND 120),
 kind text NOT NULL CHECK (kind IN ('frozen','cooked','other')),
 unit text NOT NULL CHECK (unit IN ('pack','pcs','porsi','gram','tusuk')),
 pack_size integer NOT NULL DEFAULT 0 CHECK (pack_size BETWEEN 0 AND 1000000),
 price bigint NOT NULL CHECK (price BETWEEN 0 AND 1000000000),
 stock bigint NOT NULL DEFAULT 0 CHECK (stock BETWEEN 0 AND 1000000000),
 minimum bigint NOT NULL DEFAULT 5 CHECK (minimum BETWEEN 0 AND 1000000),
 active boolean NOT NULL DEFAULT true,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (tenant_id,id),
 UNIQUE (tenant_id,name,kind,unit,pack_size)
);
CREATE TABLE operations (
 id text PRIMARY KEY,
 tenant_id bigint NOT NULL REFERENCES tenants(id),
 kind text NOT NULL CHECK (kind IN ('product','edit','receipt','conversion','expense','opname','sale','cancel','seed','reset')),
 note text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,id)
);
CREATE INDEX operations_tenant_date ON operations(tenant_id,created_at DESC);
CREATE TABLE stock_movements (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 tenant_id bigint NOT NULL REFERENCES tenants(id),
 operation_id text NOT NULL,
 product_id bigint NOT NULL,
 delta bigint NOT NULL CHECK (delta <> 0),
 balance bigint NOT NULL CHECK (balance >= 0),
 unit_cost bigint CHECK (unit_cost >= 0),
 FOREIGN KEY (tenant_id,operation_id) REFERENCES operations(tenant_id,id),
 FOREIGN KEY (tenant_id,product_id) REFERENCES products(tenant_id,id)
);
CREATE INDEX movements_tenant_product ON stock_movements(tenant_id,product_id,id DESC);
CREATE TABLE sales (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 tenant_id bigint NOT NULL REFERENCES tenants(id),
 operation_id text NOT NULL UNIQUE,
 customer text NOT NULL DEFAULT '',
 payment text NOT NULL CHECK (payment IN ('cash','qris','transfer')),
 total bigint NOT NULL CHECK (total > 0 AND total <= 1000000000000),
 paid bigint NOT NULL CHECK (paid >= total AND paid <= 1000000000000),
 status text NOT NULL DEFAULT 'completed' CHECK (status IN ('completed','cancelled')),
 cancelled_at timestamptz,
 cancel_reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,id),
 FOREIGN KEY (tenant_id,operation_id) REFERENCES operations(tenant_id,id)
);
CREATE INDEX sales_tenant_date ON sales(tenant_id,created_at DESC);
CREATE TABLE sale_items (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 tenant_id bigint NOT NULL,
 sale_id bigint NOT NULL,
 product_id bigint NOT NULL,
 name text NOT NULL,
 unit text NOT NULL,
 quantity bigint NOT NULL CHECK (quantity BETWEEN 1 AND 1000000),
 price bigint NOT NULL CHECK (price >= 0),
 FOREIGN KEY (tenant_id,sale_id) REFERENCES sales(tenant_id,id),
 FOREIGN KEY (tenant_id,product_id) REFERENCES products(tenant_id,id)
);
CREATE TABLE login_attempts (
 key text PRIMARY KEY,
 attempts integer NOT NULL DEFAULT 0,
 window_start timestamptz NOT NULL DEFAULT now()
);
