-- Create bank_account table
CREATE TABLE IF NOT EXISTS bank_account (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  account_number VARCHAR(50) UNIQUE NOT NULL,
  bank_id UUID NOT NULL,
  country_code VARCHAR(5) NOT NULL,
  account_name VARCHAR(255) NOT NULL,
  spam_score NUMERIC(5,1) DEFAULT 0.0 CHECK (spam_score >= 0.0 AND spam_score <= 100.0),
  type_enum VARCHAR(50) DEFAULT 'personal' CHECK (type_enum IN ('personal', 'business', 'unknown')),
  classification VARCHAR(50) DEFAULT 'normal' CHECK (classification IN ('normal', 'spam', 'scam', 'warning', 'etc')),
  verified BOOLEAN DEFAULT FALSE,
  status SMALLINT NOT NULL DEFAULT 1 CHECK (status IN (0, 1)),
  created_at TIMESTAMPTZ(6) NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ(6) NOT NULL DEFAULT NOW(),
  created_by UUID,
  updated_by UUID,
  
  -- Foreign key constraint
  CONSTRAINT fk_bank_account_bank_id FOREIGN KEY (bank_id) REFERENCES bank(id) ON DELETE CASCADE
);

-- -- Create indexes for bank_account table
CREATE INDEX IF NOT EXISTS idx_bank_account_bank_id ON bank_account(bank_id);
CREATE INDEX IF NOT EXISTS idx_bank_account_status ON bank_account(status);
CREATE INDEX IF NOT EXISTS idx_bank_account_country_code ON bank_account(country_code);
CREATE INDEX IF NOT EXISTS idx_bank_account_account_type ON bank_account(account_type);
CREATE INDEX IF NOT EXISTS idx_bank_account_account_name ON bank_account(account_name);
CREATE INDEX IF NOT EXISTS idx_bank_account_spam_score ON bank_account(spam_score);
CREATE INDEX IF NOT EXISTS idx_bank_account_classification ON bank_account(classification);
CREATE INDEX IF NOT EXISTS idx_bank_account_verified ON bank_account(verified);
CREATE INDEX IF NOT EXISTS idx_bank_account_created_at ON bank_account(created_at);

-- -- Composite indexes for common queries
CREATE INDEX IF NOT EXISTS idx_bank_account_bank_country ON bank_account(bank_id, country_code);
CREATE INDEX IF NOT EXISTS idx_bank_account_spam_classification ON bank_account(spam_score, classification) WHERE status = 1;
CREATE INDEX IF NOT EXISTS idx_bank_account_search ON bank_account(bank_id, account_type, status);
CREATE INDEX IF NOT EXISTS idx_bank_account_verification ON bank_account(verified, status);
