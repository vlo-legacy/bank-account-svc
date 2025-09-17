-- Create bank_account table
CREATE TABLE IF NOT EXISTS bank_account (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  account_number VARCHAR(50) UNIQUE NOT NULL,
  bank_id UUID NOT NULL,
  country_code VARCHAR(5) NOT NULL,
  account_name VARCHAR(255) NOT NULL,
  user_id UUID,
  spam_score REAL DEFAULT 0.0 CHECK (spam_score >= 0.0 AND spam_score <= 100.0),
  -- 0: personal, 1: business, 2: unknown
  type_enum SMALLINT DEFAULT 0 CHECK (type_enum IN (0, 1, 2)),
  -- 0: normal, 1: spam, 2: scam, 3: warning, 4: etc
  classification SMALLINT DEFAULT 0 CHECK (classification IN (0, 1, 2, 3, 4)),
  verified BOOLEAN DEFAULT FALSE,
  status SMALLINT NOT NULL DEFAULT 1 CHECK (status IN (0, 1)),
  created_at TIMESTAMPTZ(6) NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ(6) NOT NULL DEFAULT NOW(),
  created_by UUID,
  updated_by UUID,
  
  -- Foreign key constraint
  CONSTRAINT fk_bank_account_bank_id FOREIGN KEY (bank_id) REFERENCES bank(id) ON DELETE CASCADE
);

COMMENT ON COLUMN bank_account.classification IS '0: normal, 1: spam, 2: scam, 3: warning, 4: etc';
COMMENT ON COLUMN bank_account.type_enum IS '0: personal, 1: business, 2: unknown';

-- -- Create indexes for bank_account table
CREATE INDEX IF NOT EXISTS idx_bank_account_bank_id ON bank_account(bank_id);
CREATE INDEX IF NOT EXISTS idx_bank_account_user_id ON bank_account(user_id);
CREATE INDEX IF NOT EXISTS idx_bank_account_status ON bank_account(status);
CREATE INDEX IF NOT EXISTS idx_bank_account_country_code ON bank_account(country_code);
CREATE INDEX IF NOT EXISTS idx_bank_account_account_number ON bank_account(account_number);

-- -- Composite indexes for common queries
CREATE INDEX IF NOT EXISTS idx_bank_account_bank_country ON bank_account(bank_id, country_code);
CREATE INDEX IF NOT EXISTS idx_bank_account_spam_classification ON bank_account(spam_score, classification) WHERE status = 1;
CREATE INDEX IF NOT EXISTS idx_bank_account_search ON bank_account(bank_id, status);
CREATE INDEX IF NOT EXISTS idx_bank_account_verification ON bank_account(verified, status);
