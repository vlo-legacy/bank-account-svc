-- Create bank_blacklist table
CREATE TABLE IF NOT EXISTS bank_blacklist (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  bank_id UUID NOT NULL,
  country_code VARCHAR(5) NOT NULL,
  account_type SMALLINT NOT NULL DEFAULT 0 CHECK (account_type IN (0, 1, 2)),
  account_name VARCHAR(255),
  account_number VARCHAR(50) NOT NULL,
  user_id UUID NOT NULL,
  reason TEXT,
  description TEXT,
  evidence TEXT,

  spam_type SMALLINT NOT NULL DEFAULT 0 CHECK (spam_type IN (0, 1, 2, 3)),

  status SMALLINT NOT NULL DEFAULT 0 CHECK (status IN (-1, 0, 1, 2)),
  created_at TIMESTAMPTZ(6) NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ(6) NOT NULL DEFAULT NOW(),
  created_by UUID,
  
  approved_by UUID,
  approved_at TIMESTAMPTZ(6),

  -- Foreign key constraint
  CONSTRAINT fk_bank_blacklist_bank_id FOREIGN KEY (bank_id) REFERENCES bank(id) ON DELETE CASCADE
);

COMMENT ON COLUMN bank_blacklist.status IS '-1: deleted, 0: pending, 1: accepted, 2: rejected';
COMMENT ON COLUMN bank_blacklist.account_type IS '0: personal, 1: business, 2: unknown';
COMMENT ON COLUMN bank_blacklist.spam_type IS '0: normal, 1: spam, 2: scam, 3: warning';

-- Create indexes for bank_blacklist table
CREATE INDEX IF NOT EXISTS idx_bank_blacklist_bank_id ON bank_blacklist(bank_id);
CREATE INDEX IF NOT EXISTS idx_bank_blacklist_user_id ON bank_blacklist(user_id);
CREATE INDEX IF NOT EXISTS idx_bank_blacklist_status ON bank_blacklist(status);
CREATE INDEX IF NOT EXISTS idx_bank_blacklist_country_code ON bank_blacklist(country_code);
CREATE INDEX IF NOT EXISTS idx_bank_blacklist_account_type ON bank_blacklist(account_type);

-- Composite indexes for common queries
CREATE INDEX IF NOT EXISTS idx_bank_blacklist_bank_country ON bank_blacklist(bank_id, country_code);
CREATE INDEX IF NOT EXISTS idx_bank_blacklist_account_lookup ON bank_blacklist(bank_id, account_number, status);
CREATE UNIQUE INDEX IF NOT EXISTS idx_bank_blacklist_unique_account ON bank_blacklist(bank_id, country_code, account_type, account_number) WHERE status = 1;
