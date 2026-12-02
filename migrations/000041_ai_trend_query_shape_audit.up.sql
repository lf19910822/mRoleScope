ALTER TABLE ai_trend_request_audits
    ADD COLUMN query_shape_route TEXT NOT NULL DEFAULT 'not_attempted',
    ADD COLUMN query_shape_correction_status TEXT NOT NULL DEFAULT 'not_needed',
    ADD CONSTRAINT ai_trend_request_audits_query_shape_route_valid
        CHECK (query_shape_route IN ('not_attempted', 'ordinary', 'ai_cross', 'rechecked_ai_cross', 'application_fallback', 'unavailable')),
    ADD CONSTRAINT ai_trend_request_audits_query_shape_correction_status_valid
        CHECK (query_shape_correction_status IN ('not_needed', 'accepted', 'rejected', 'invalid', 'failed', 'timed_out'));
