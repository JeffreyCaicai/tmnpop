-- TMN POP Enterprise Migration: PostgreSQL Schema Init

-- 1. Advertisers
CREATE TABLE IF NOT EXISTS advertisers (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL
);

-- 2. Buildings
CREATE TABLE IF NOT EXISTS buildings (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    lat DOUBLE PRECISION,
    lng DOUBLE PRECISION
);

-- 3. Screens
CREATE TABLE IF NOT EXISTS screens (
    id TEXT PRIMARY KEY,
    building_id TEXT REFERENCES buildings(id) ON DELETE CASCADE,
    qr_code TEXT UNIQUE NOT NULL
);

-- 4. Operators (Field Staff)
CREATE TABLE IF NOT EXISTS operators (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    grid_zone TEXT
);

-- 5. Campaigns
CREATE TABLE IF NOT EXISTS campaigns (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    advertiser_id INTEGER REFERENCES advertisers(id) ON DELETE SET NULL,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    status TEXT DEFAULT 'active', -- active, archived
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

-- 6. Campaign Task List (Specific screens for a campaign)
CREATE TABLE IF NOT EXISTS campaign_screens (
    id SERIAL PRIMARY KEY,
    campaign_id INTEGER REFERENCES campaigns(id) ON DELETE CASCADE,
    screen_id TEXT REFERENCES screens(id) ON DELETE CASCADE,
    status TEXT DEFAULT 'not_started', -- not_started, captured, under_review, approved, rejected, exported
    expected_count INTEGER DEFAULT 1,
    updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(campaign_id, screen_id)
);

-- 7. Operator Assignments & Route Order
CREATE TABLE IF NOT EXISTS assignments (
    id SERIAL PRIMARY KEY,
    campaign_id INTEGER REFERENCES campaigns(id) ON DELETE CASCADE,
    screen_id TEXT REFERENCES screens(id) ON DELETE CASCADE,
    operator_id TEXT REFERENCES operators(id) ON DELETE CASCADE,
    due_at DATE,
    route_order INTEGER DEFAULT 0,
    status TEXT DEFAULT 'assigned',
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(campaign_id, screen_id, operator_id)
);

-- 8. Proof Photos
CREATE TABLE IF NOT EXISTS photos (
    id SERIAL PRIMARY KEY,
    screen_id TEXT REFERENCES screens(id) ON DELETE SET NULL,
    operator_id TEXT REFERENCES operators(id) ON DELETE SET NULL,
    advertiser_id INTEGER REFERENCES advertisers(id) ON DELETE SET NULL,
    campaign_id INTEGER REFERENCES campaigns(id) ON DELETE SET NULL,
    url TEXT NOT NULL,
    timestamp TIMESTAMPTZ NOT NULL,
    lat DOUBLE PRECISION,
    lng DOUBLE PRECISION,
    status TEXT DEFAULT 'pending', -- pending, approved, rejected, flagged, exported
    review_note TEXT,
    reviewed_at TIMESTAMPTZ,
    exported_at TIMESTAMPTZ
);

-- 9. Export Batches (Delivery Log)
CREATE TABLE IF NOT EXISTS export_batches (
    id SERIAL PRIMARY KEY,
    photo_count INTEGER DEFAULT 0,
    success_count INTEGER DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    note TEXT,
    manifest_path TEXT
);

-- 10. App Settings (Global Config like Cycle)
CREATE TABLE IF NOT EXISTS app_settings (
    key TEXT PRIMARY KEY,
    value TEXT
);

-- SEED DATA (Parity with Prototype)
INSERT INTO advertisers (name) VALUES ('Samsung'), ('Coca Cola'), ('Gojek'), ('Indofood');

INSERT INTO buildings (id, name, lat, lng) VALUES 
('B_SCBD_01', 'Pacific Place', -6.224, 106.809),
('B_KUN_05', 'Kuningan City', -6.226, 106.829),
('B_THAM_02', 'Wisma Thamrin', -6.182, 106.823);

INSERT INTO screens (id, building_id, qr_code) VALUES 
('PP_001', 'B_SCBD_01', 'ERP_PP_001'),
('PP_002', 'B_SCBD_01', 'ERP_PP_002'),
('KC_001', 'B_KUN_05', 'ERP_KC_001'),
('WT_001', 'B_THAM_02', 'QR_S001');

INSERT INTO operators (id, name, grid_zone) VALUES 
('OP01', 'Budi', 'SCBD'),
('OP02', 'Andi', 'Kuningan'),
('OP03', 'Siti', 'Thamrin');

INSERT INTO app_settings (key, value) VALUES 
('cycle_name', 'Weekly PoP Cycle'),
('cycle_start', '2026-04-13'),
('cycle_end', '2026-04-19');
