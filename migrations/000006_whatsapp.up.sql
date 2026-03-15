CREATE TABLE whatsapp_configs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL UNIQUE REFERENCES tenants(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT false,
    provider VARCHAR(50) NOT NULL DEFAULT 'meta',
    business_phone_number_id VARCHAR(100) NOT NULL DEFAULT '',
    waba_id VARCHAR(100) NOT NULL DEFAULT '',
    access_token_encrypted TEXT NOT NULL DEFAULT '',
    default_country_code VARCHAR(10) NOT NULL DEFAULT '+234',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE whatsapp_recipients (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    label VARCHAR(100) NOT NULL DEFAULT '',
    phone_number VARCHAR(50) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    receives_daily_summary BOOLEAN NOT NULL DEFAULT true,
    receives_low_stock_alerts BOOLEAN NOT NULL DEFAULT true,
    receives_device_alerts BOOLEAN NOT NULL DEFAULT true,
    receives_subscription_alerts BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_whatsapp_recipients_tenant ON whatsapp_recipients(tenant_id);

CREATE TABLE whatsapp_report_settings (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL UNIQUE REFERENCES tenants(id) ON DELETE CASCADE,
    daily_summary_enabled BOOLEAN NOT NULL DEFAULT false,
    daily_summary_time TIME,
    low_stock_alerts_enabled BOOLEAN NOT NULL DEFAULT false,
    device_alerts_enabled BOOLEAN NOT NULL DEFAULT false,
    subscription_alerts_enabled BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE outbound_messages (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    channel VARCHAR(50) NOT NULL DEFAULT 'whatsapp',
    message_type VARCHAR(50) NOT NULL,
    recipient_phone VARCHAR(50) NOT NULL,
    payload_json JSONB NOT NULL DEFAULT '{}',
    provider VARCHAR(50) NOT NULL DEFAULT '',
    provider_message_id VARCHAR(255) NOT NULL DEFAULT '',
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    error_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at TIMESTAMPTZ,
    CONSTRAINT outbound_status_check CHECK (status IN ('pending', 'sent', 'failed'))
);

CREATE INDEX idx_outbound_messages_tenant ON outbound_messages(tenant_id);
CREATE INDEX idx_outbound_messages_status ON outbound_messages(status);
