-- Create bank table
CREATE TABLE IF NOT EXISTS bank (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name VARCHAR(255) NOT NULL,
  code VARCHAR(10) NOT NULL UNIQUE,
  swift_code VARCHAR(11),
  hotline VARCHAR(50),
  image_url TEXT,
  status SMALLINT NOT NULL DEFAULT 1 CHECK (status IN (0, 1, 2)),
  description TEXT,
  created_at TIMESTAMPTZ(6) NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ(6) NOT NULL DEFAULT NOW(),
  created_by UUID,
  updated_by UUID
);

COMMENT ON COLUMN bank.status IS '0: inactive, 1: active, 2: deleted';

-- Create indexes for bank table
CREATE INDEX IF NOT EXISTS idx_bank_status ON bank(status);
CREATE INDEX IF NOT EXISTS idx_bank_name ON bank(name);
CREATE INDEX IF NOT EXISTS idx_bank_swift_code ON bank(swift_code) WHERE swift_code IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_bank_created_at ON bank(created_at);
CREATE INDEX IF NOT EXISTS idx_bank_name_status ON bank(name, status);
