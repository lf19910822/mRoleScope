ALTER TABLE ai_trend_request_audits
    DROP CONSTRAINT IF EXISTS ai_trend_request_audits_query_shape_correction_status_valid,
    DROP CONSTRAINT IF EXISTS ai_trend_request_audits_query_shape_route_valid,
    DROP COLUMN IF EXISTS query_shape_correction_status,
    DROP COLUMN IF EXISTS query_shape_route;
