-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS plants (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (btrim(name) <> ''),
    variety TEXT NOT NULL DEFAULT '',
    container_size TEXT NOT NULL CHECK (btrim(container_size) <> ''),
    default_grow_days INTEGER NOT NULL CHECK (default_grow_days > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE plants ADD COLUMN IF NOT EXISTS image_data BYTEA;
ALTER TABLE plants ADD COLUMN IF NOT EXISTS image_content_type TEXT;
ALTER TABLE plants ADD COLUMN IF NOT EXISTS image_updated_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS production_batches (
    id BIGSERIAL PRIMARY KEY,
    plant_id BIGINT NOT NULL REFERENCES plants(id) ON DELETE RESTRICT,
    started_quantity INTEGER NOT NULL CHECK (started_quantity > 0),
    current_quantity INTEGER NOT NULL CHECK (current_quantity >= 0),
    expected_yield DOUBLE PRECISION NOT NULL CHECK (expected_yield > 0 AND expected_yield <= 1),
    started_at DATE NOT NULL,
    expected_ready_at DATE NOT NULL CHECK (expected_ready_at >= started_at),
    actual_ready_at DATE CHECK (actual_ready_at IS NULL OR actual_ready_at >= started_at),
    actual_ready_quantity INTEGER CHECK (actual_ready_quantity IS NULL OR actual_ready_quantity >= 0),
    status TEXT NOT NULL CHECK (status IN ('growing', 'ready', 'completed', 'cancelled')),
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((status = 'completed' AND actual_ready_at IS NOT NULL AND actual_ready_quantity IS NOT NULL) OR status <> 'completed')
);

CREATE INDEX IF NOT EXISTS production_batches_plant_id_idx ON production_batches(plant_id);
CREATE INDEX IF NOT EXISTS production_batches_expected_ready_at_idx ON production_batches(expected_ready_at);
CREATE INDEX IF NOT EXISTS production_batches_status_idx ON production_batches(status);

CREATE TABLE IF NOT EXISTS users (id BIGSERIAL PRIMARY KEY,name TEXT NOT NULL CHECK (btrim(name)<>''),email TEXT NOT NULL,password_hash TEXT NOT NULL,created_at TIMESTAMPTZ NOT NULL DEFAULT now(),updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
ALTER TABLE users ADD COLUMN IF NOT EXISTS preferred_locale TEXT CHECK(preferred_locale IS NULL OR preferred_locale IN ('en','uk','es','he','pl','de','fr','pt-BR','it','nl'));
CREATE UNIQUE INDEX IF NOT EXISTS users_email_unique_idx ON users(lower(email));
CREATE TABLE IF NOT EXISTS nurseries (id BIGSERIAL PRIMARY KEY,name TEXT NOT NULL CHECK (btrim(name)<>''),country TEXT,timezone TEXT NOT NULL DEFAULT 'UTC',owner_user_id BIGINT NOT NULL UNIQUE REFERENCES users(id) ON DELETE RESTRICT,created_at TIMESTAMPTZ NOT NULL DEFAULT now(),updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS sessions (id BIGSERIAL PRIMARY KEY,user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,token_hash BYTEA NOT NULL UNIQUE,csrf_token TEXT NOT NULL,expires_at TIMESTAMPTZ NOT NULL,created_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE INDEX IF NOT EXISTS sessions_user_id_idx ON sessions(user_id);
CREATE INDEX IF NOT EXISTS sessions_expires_at_idx ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS subscriptions (id BIGSERIAL PRIMARY KEY,nursery_id BIGINT NOT NULL UNIQUE REFERENCES nurseries(id) ON DELETE RESTRICT,plan TEXT NOT NULL CHECK(plan IN ('free','grower','pro','business')),status TEXT NOT NULL CHECK(status IN ('beta','active','past_due','canceled')),trial_ends_at TIMESTAMPTZ,current_period_ends_at TIMESTAMPTZ,created_at TIMESTAMPTZ NOT NULL DEFAULT now(),updated_at TIMESTAMPTZ NOT NULL DEFAULT now());

-- Preserve pre-tenant data under a locked account that cannot authenticate.
INSERT INTO users(name,email,password_hash) VALUES('Legacy data owner','legacy-disabled@growforecast.invalid','!disabled!') ON CONFLICT ((lower(email))) DO NOTHING;
INSERT INTO nurseries(name,timezone,owner_user_id) SELECT 'Legacy nursery','UTC',id FROM users WHERE lower(email)='legacy-disabled@growforecast.invalid' ON CONFLICT(owner_user_id) DO NOTHING;
INSERT INTO subscriptions(nursery_id,plan,status) SELECT n.id,'free','beta' FROM nurseries n JOIN users u ON u.id=n.owner_user_id WHERE lower(u.email)='legacy-disabled@growforecast.invalid' ON CONFLICT(nursery_id) DO NOTHING;

ALTER TABLE plants ADD COLUMN IF NOT EXISTS nursery_id BIGINT REFERENCES nurseries(id) ON DELETE RESTRICT;
UPDATE plants SET nursery_id=(SELECT n.id FROM nurseries n JOIN users u ON u.id=n.owner_user_id WHERE lower(u.email)='legacy-disabled@growforecast.invalid') WHERE nursery_id IS NULL;
ALTER TABLE plants ALTER COLUMN nursery_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS plants_nursery_id_idx ON plants(nursery_id);
ALTER TABLE production_batches ADD COLUMN IF NOT EXISTS nursery_id BIGINT REFERENCES nurseries(id) ON DELETE RESTRICT;
UPDATE production_batches b SET nursery_id=p.nursery_id FROM plants p WHERE b.plant_id=p.id AND b.nursery_id IS NULL;
ALTER TABLE production_batches ALTER COLUMN nursery_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS production_batches_nursery_id_idx ON production_batches(nursery_id);
-- Enforce that a production batch and its plant belong to the same nursery.
CREATE UNIQUE INDEX IF NOT EXISTS plants_id_nursery_id_unique_idx ON plants(id,nursery_id);
DO $$ BEGIN
  ALTER TABLE production_batches ADD CONSTRAINT production_batches_plant_nursery_fk FOREIGN KEY (plant_id,nursery_id) REFERENCES plants(id,nursery_id) ON DELETE RESTRICT;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

-- Final pricing model: Free, Grower, Pro, Business. Preserve legacy Nursery as Business.
ALTER TABLE subscriptions DROP CONSTRAINT IF EXISTS subscriptions_plan_check;
UPDATE subscriptions SET plan='business' WHERE plan='nursery';
ALTER TABLE subscriptions ADD CONSTRAINT subscriptions_plan_check CHECK(plan IN ('free','grower','pro','business'));

-- Physical nursery locations. Growing areas remain subdivisions and do not count as sites.
CREATE TABLE IF NOT EXISTS sites (
    id BIGSERIAL PRIMARY KEY,
    nursery_id BIGINT NOT NULL REFERENCES nurseries(id) ON DELETE RESTRICT,
    name TEXT NOT NULL CHECK (btrim(name) <> ''),
    code TEXT,
    country TEXT,
    timezone TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    is_main BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(nursery_id,name)
);
CREATE UNIQUE INDEX IF NOT EXISTS sites_one_main_per_nursery_idx ON sites(nursery_id) WHERE is_main;
CREATE INDEX IF NOT EXISTS sites_nursery_id_idx ON sites(nursery_id);
INSERT INTO sites(nursery_id,name,timezone,is_main)
SELECT id,'Main Site',timezone,true FROM nurseries
ON CONFLICT(nursery_id,name) DO NOTHING;

ALTER TABLE sites ADD COLUMN IF NOT EXISTS code TEXT;
ALTER TABLE sites ADD COLUMN IF NOT EXISTS country TEXT;
ALTER TABLE sites ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT true;

CREATE TABLE IF NOT EXISTS growing_areas (
    id BIGSERIAL PRIMARY KEY,
    site_id BIGINT NOT NULL REFERENCES sites(id) ON DELETE RESTRICT,
    name TEXT NOT NULL CHECK (btrim(name) <> ''),
    type TEXT NOT NULL CHECK(type IN ('greenhouse','field','propagation_house','shade_house','bench','other')),
    capacity_units NUMERIC(14,2) NOT NULL CHECK(capacity_units > 0),
    notes TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(site_id,name)
);
ALTER TABLE growing_areas ADD COLUMN IF NOT EXISTS layout_polygon JSONB NOT NULL DEFAULT '[[2,2],[98,2],[98,98],[2,98]]'::jsonb;
CREATE INDEX IF NOT EXISTS growing_areas_site_idx ON growing_areas(site_id,sort_order,id);

ALTER TABLE plants ADD COLUMN IF NOT EXISTS space_units NUMERIC(10,2) NOT NULL DEFAULT 1 CHECK(space_units > 0);
ALTER TABLE production_batches ADD COLUMN IF NOT EXISTS growing_area_id BIGINT REFERENCES growing_areas(id) ON DELETE SET NULL;
ALTER TABLE production_batches ADD COLUMN IF NOT EXISTS layout_x DOUBLE PRECISION NOT NULL DEFAULT 4;
ALTER TABLE production_batches ADD COLUMN IF NOT EXISTS layout_y DOUBLE PRECISION NOT NULL DEFAULT 4;
ALTER TABLE production_batches ADD COLUMN IF NOT EXISTS layout_width DOUBLE PRECISION NOT NULL DEFAULT 46;
ALTER TABLE production_batches ADD COLUMN IF NOT EXISTS layout_height DOUBLE PRECISION NOT NULL DEFAULT 24;
ALTER TABLE production_batches ADD COLUMN IF NOT EXISTS layout_configured BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE production_batches ADD COLUMN IF NOT EXISTS layout_polygon JSONB NOT NULL DEFAULT '[[0,0],[100,0],[100,100],[0,100]]'::jsonb;
CREATE INDEX IF NOT EXISTS production_batches_growing_area_idx ON production_batches(growing_area_id) WHERE growing_area_id IS NOT NULL;

-- Internal Ops, product telemetry, and first-party customer support.
ALTER TABLE users ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','suspended'));
ALTER TABLE users ADD COLUMN IF NOT EXISTS suspended_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS suspension_reason TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ;
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS complimentary_plan TEXT CHECK(complimentary_plan IS NULL OR complimentary_plan IN ('free','grower','pro','business'));
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS complimentary_expires_at TIMESTAMPTZ;
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS complimentary_reason TEXT;
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS complimentary_granted_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS ops_admins (
    id BIGSERIAL PRIMARY KEY,email TEXT NOT NULL,provider TEXT NOT NULL CHECK(provider IN ('google','apple')),
    provider_subject TEXT,display_name TEXT,is_active BOOLEAN NOT NULL DEFAULT true,totp_secret TEXT,
    totp_enabled BOOLEAN NOT NULL DEFAULT false,created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),last_login_at TIMESTAMPTZ,
    UNIQUE(provider,email),UNIQUE(provider,provider_subject)
);
CREATE INDEX IF NOT EXISTS ops_admins_active_idx ON ops_admins(is_active);
CREATE TABLE IF NOT EXISTS ops_oauth_states (
    state_hash BYTEA PRIMARY KEY,provider TEXT NOT NULL,nonce TEXT NOT NULL,expires_at TIMESTAMPTZ NOT NULL,created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS ops_pending_logins (
    token_hash BYTEA PRIMARY KEY,admin_id BIGINT NOT NULL REFERENCES ops_admins(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS ops_sessions (
    id BIGSERIAL PRIMARY KEY,admin_id BIGINT NOT NULL REFERENCES ops_admins(id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL UNIQUE,csrf_token TEXT NOT NULL,expires_at TIMESTAMPTZ NOT NULL,
    last_2fa_at TIMESTAMPTZ NOT NULL,created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ops_sessions_admin_idx ON ops_sessions(admin_id);
CREATE INDEX IF NOT EXISTS ops_sessions_expiry_idx ON ops_sessions(expires_at);
CREATE TABLE IF NOT EXISTS ops_recovery_codes (
    id BIGSERIAL PRIMARY KEY,admin_id BIGINT NOT NULL REFERENCES ops_admins(id) ON DELETE CASCADE,
    code_hash BYTEA NOT NULL,used_at TIMESTAMPTZ,created_at TIMESTAMPTZ NOT NULL DEFAULT now(),UNIQUE(admin_id,code_hash)
);
CREATE TABLE IF NOT EXISTS ops_audit_log (
    id BIGSERIAL PRIMARY KEY,admin_id BIGINT REFERENCES ops_admins(id) ON DELETE SET NULL,action TEXT NOT NULL,
    target_type TEXT,target_id TEXT,metadata JSONB NOT NULL DEFAULT '{}'::jsonb,ip_address INET,user_agent TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ops_audit_created_idx ON ops_audit_log(created_at DESC);
CREATE INDEX IF NOT EXISTS ops_audit_action_idx ON ops_audit_log(action);

CREATE TABLE IF NOT EXISTS product_events (
    id BIGSERIAL PRIMARY KEY,nursery_id BIGINT REFERENCES nurseries(id) ON DELETE SET NULL,
    user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,event_type TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS product_events_type_created_idx ON product_events(event_type,created_at DESC);
CREATE INDEX IF NOT EXISTS product_events_nursery_created_idx ON product_events(nursery_id,created_at DESC);
CREATE TABLE IF NOT EXISTS system_errors (
    id BIGSERIAL PRIMARY KEY,level TEXT NOT NULL CHECK(level IN ('warning','error','critical')),source TEXT NOT NULL,
    code TEXT,message TEXT NOT NULL,request_id TEXT,user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    nursery_id BIGINT REFERENCES nurseries(id) ON DELETE SET NULL,path TEXT,metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    occurrence_count INTEGER NOT NULL DEFAULT 1,resolved_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS system_errors_status_idx ON system_errors(resolved_at,last_seen_at DESC);
CREATE TABLE IF NOT EXISTS security_events (
    id BIGSERIAL PRIMARY KEY,type TEXT NOT NULL,severity TEXT NOT NULL CHECK(severity IN ('info','warning','high','critical')),
    user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,nursery_id BIGINT REFERENCES nurseries(id) ON DELETE SET NULL,
    admin_id BIGINT REFERENCES ops_admins(id) ON DELETE SET NULL,ip_address INET,user_agent TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    reviewed_at TIMESTAMPTZ,reviewed_by BIGINT REFERENCES ops_admins(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS security_events_review_idx ON security_events(reviewed_at,created_at DESC);

CREATE TABLE IF NOT EXISTS support_tickets (
    id BIGSERIAL PRIMARY KEY,nursery_id BIGINT NOT NULL REFERENCES nurseries(id) ON DELETE RESTRICT,
    created_by_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,subject TEXT NOT NULL CHECK(btrim(subject)<>''),
    category TEXT NOT NULL CHECK(category IN ('general','billing','account','forecast','data','bug','feature_request')),
    status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','in_progress','waiting_for_customer','resolved','closed')),
    priority TEXT NOT NULL DEFAULT 'normal' CHECK(priority IN ('normal','high','urgent')),
    assigned_admin_id BIGINT REFERENCES ops_admins(id) ON DELETE SET NULL,created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),resolved_at TIMESTAMPTZ,closed_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS support_tickets_nursery_idx ON support_tickets(nursery_id,updated_at DESC);
CREATE INDEX IF NOT EXISTS support_tickets_status_idx ON support_tickets(status,updated_at DESC);
ALTER TABLE support_tickets ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS support_tickets_archive_idx ON support_tickets(nursery_id,archived_at,updated_at DESC);
CREATE TABLE IF NOT EXISTS support_messages (
    id BIGSERIAL PRIMARY KEY,ticket_id BIGINT NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    author_type TEXT NOT NULL CHECK(author_type IN ('customer','admin','system')),
    user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,admin_id BIGINT REFERENCES ops_admins(id) ON DELETE SET NULL,
    body TEXT NOT NULL CHECK(btrim(body)<>''),created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK((author_type='customer' AND user_id IS NOT NULL AND admin_id IS NULL) OR
          (author_type='admin' AND admin_id IS NOT NULL AND user_id IS NULL) OR author_type='system')
);
CREATE INDEX IF NOT EXISTS support_messages_ticket_idx ON support_messages(ticket_id,created_at);

-- Paid-plan product features. All customer-owned rows are explicitly tenant scoped.
CREATE TABLE IF NOT EXISTS commitments (
    id BIGSERIAL PRIMARY KEY,
    nursery_id BIGINT NOT NULL REFERENCES nurseries(id) ON DELETE RESTRICT,
    plant_id BIGINT NOT NULL,
    customer_name TEXT NOT NULL CHECK(btrim(customer_name)<>''),
    quantity INTEGER NOT NULL CHECK(quantity>0),
    required_at DATE NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','fulfilled','cancelled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY(plant_id,nursery_id) REFERENCES plants(id,nursery_id) ON DELETE RESTRICT
);
CREATE INDEX IF NOT EXISTS commitments_nursery_required_idx ON commitments(nursery_id,required_at) WHERE status='active';
CREATE INDEX IF NOT EXISTS commitments_plant_idx ON commitments(nursery_id,plant_id);

CREATE TABLE IF NOT EXISTS nursery_members (
    nursery_id BIGINT NOT NULL REFERENCES nurseries(id) ON DELETE RESTRICT,
    user_id BIGINT NOT NULL UNIQUE REFERENCES users(id) ON DELETE RESTRICT,
    role TEXT NOT NULL DEFAULT 'member' CHECK(role IN ('owner','member')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),PRIMARY KEY(nursery_id,user_id)
);
INSERT INTO nursery_members(nursery_id,user_id,role)
SELECT id,owner_user_id,'owner' FROM nurseries ON CONFLICT(user_id) DO NOTHING;
CREATE INDEX IF NOT EXISTS nursery_members_nursery_idx ON nursery_members(nursery_id);

CREATE TABLE IF NOT EXISTS public_availability (
    nursery_id BIGINT PRIMARY KEY REFERENCES nurseries(id) ON DELETE RESTRICT,
    slug TEXT NOT NULL UNIQUE,
    is_enabled BOOLEAN NOT NULL DEFAULT false,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS notification_deliveries (
    notification_key TEXT PRIMARY KEY,
    job_id BIGINT,
    attempts INTEGER NOT NULL DEFAULT 0,
    delivered_at TIMESTAMPTZ,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS worker_heartbeats (
    worker_name TEXT PRIMARY KEY,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS analytics_daily (
    day DATE NOT NULL,
    event_type TEXT NOT NULL,
    event_count BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(day,event_type)
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Baseline rollback is intentionally unsupported; restore a verified backup'; END $$;
-- +goose StatementEnd
