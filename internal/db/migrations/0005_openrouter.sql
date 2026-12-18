-- Pages are read through OpenRouter instead of OpenAI (Chol, Stage 3d). decoder: 'device'
-- (Tesseract, on the phone) or 'openrouter'. api_key is the reader's OpenRouter key, sealed as
-- before; api_key_hint is its last 4 characters; model is an OpenRouter model ID.
-- An OpenAI key can't call OpenRouter, so saved keys and models are cleared and readers who
-- used OpenAI read on the phone until they add an OpenRouter key.

ALTER TABLE user_settings RENAME COLUMN openai_model TO model;
ALTER TABLE user_settings RENAME COLUMN openai_key TO api_key;
ALTER TABLE user_settings RENAME COLUMN openai_key_hint TO api_key_hint;
UPDATE user_settings SET model = '', api_key = NULL, api_key_hint = '',
    decoder = CASE WHEN decoder = 'openai' THEN 'device' ELSE decoder END;
