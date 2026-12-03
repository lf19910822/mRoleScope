-- New AI configurations snapshot the approved root-controlled model profile.
-- Historical rows intentionally remain NULL and are read as legacy identity.
-- Application creation paths require a complete identity; the database keeps
-- NULL legal here so pre-migration rows remain readable without a rewrite.
ALTER TABLE ai_analysis_configurations
    ADD COLUMN model_profile_id TEXT,
    ADD COLUMN model_profile_version TEXT,
    ADD COLUMN model_profile_sha256 CHAR(64),
    ADD CONSTRAINT ai_analysis_configurations_model_profile_identity_check CHECK (
        (model_profile_id IS NULL AND model_profile_version IS NULL AND model_profile_sha256 IS NULL)
        OR (
            char_length(model_profile_id) BETWEEN 1 AND 64
            AND char_length(model_profile_version) BETWEEN 1 AND 128
            AND model_profile_sha256 ~ '^[0-9a-f]{64}$'
        )
    );

CREATE OR REPLACE FUNCTION reject_ai_analysis_configuration_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'AI analysis configurations are immutable';
    END IF;

    IF OLD.technology_analysis_configuration_id IS DISTINCT FROM NEW.technology_analysis_configuration_id
       OR OLD.provider IS DISTINCT FROM NEW.provider
       OR OLD.model IS DISTINCT FROM NEW.model
       OR OLD.model_profile_id IS DISTINCT FROM NEW.model_profile_id
       OR OLD.model_profile_version IS DISTINCT FROM NEW.model_profile_version
       OR OLD.model_profile_sha256 IS DISTINCT FROM NEW.model_profile_sha256
       OR OLD.configuration_sha256 IS DISTINCT FROM NEW.configuration_sha256
       OR OLD.request_profile_sha256 IS DISTINCT FROM NEW.request_profile_sha256
       OR OLD.prompt_sha256 IS DISTINCT FROM NEW.prompt_sha256
       OR OLD.response_schema_version IS DISTINCT FROM NEW.response_schema_version
       OR OLD.response_schema_sha256 IS DISTINCT FROM NEW.response_schema_sha256
       OR OLD.input_contract_version IS DISTINCT FROM NEW.input_contract_version
       OR OLD.input_contract_sha256 IS DISTINCT FROM NEW.input_contract_sha256
       OR OLD.validator_version IS DISTINCT FROM NEW.validator_version
       OR OLD.validator_sha256 IS DISTINCT FROM NEW.validator_sha256
       OR OLD.pricing_profile_version IS DISTINCT FROM NEW.pricing_profile_version
       OR OLD.pricing_profile_sha256 IS DISTINCT FROM NEW.pricing_profile_sha256
       OR OLD.created_by IS DISTINCT FROM NEW.created_by
       OR OLD.created_at IS DISTINCT FROM NEW.created_at THEN
        RAISE EXCEPTION 'AI analysis configuration inputs are immutable';
    END IF;

    IF OLD.status = NEW.status THEN
        RAISE EXCEPTION 'AI analysis configuration lifecycle update has no state transition';
    END IF;
    IF NOT (
        (OLD.status = 'candidate' AND NEW.status IN ('published', 'failed', 'retired'))
        OR (OLD.status = 'comparison' AND NEW.status IN ('failed', 'retired'))
        OR (OLD.status = 'published' AND NEW.status = 'retired')
    ) THEN
        RAISE EXCEPTION 'AI analysis configuration lifecycle transition is invalid';
    END IF;
    IF OLD.status = 'candidate' AND NEW.status = 'published'
       AND NEW.model_profile_id IS NULL THEN
        RAISE EXCEPTION 'published candidates require a frozen model profile';
    END IF;
    RETURN NEW;
END;
$$;
