-- Payment requests for manual billing flow
CREATE TABLE payment_requests (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    subscription_id UUID REFERENCES subscriptions(id),
    requested_tier VARCHAR(50) NOT NULL,
    request_type VARCHAR(50) NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    amount NUMERIC(12,2) NOT NULL,
    currency VARCHAR(10) NOT NULL DEFAULT 'NGN',
    payment_method VARCHAR(50) NOT NULL,
    payment_reference VARCHAR(255) NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    requested_by_user_id UUID NOT NULL REFERENCES users(id),
    reviewed_by_user_id UUID REFERENCES users(id),
    review_notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    reviewed_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT payment_requests_tier_check CHECK (requested_tier IN ('single', 'multi_branch')),
    CONSTRAINT payment_requests_type_check CHECK (request_type IN ('new_subscription', 'renewal', 'upgrade')),
    CONSTRAINT payment_requests_status_check CHECK (status IN ('pending', 'paid', 'rejected', 'cancelled'))
);

CREATE INDEX idx_payment_requests_tenant_id ON payment_requests(tenant_id);
CREATE INDEX idx_payment_requests_status ON payment_requests(status);
CREATE INDEX idx_payment_requests_requested_by ON payment_requests(requested_by_user_id);
CREATE INDEX idx_payment_requests_created_at ON payment_requests(created_at);

-- Extend subscriptions with activation tracking
ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS activated_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS deactivated_at TIMESTAMPTZ;
