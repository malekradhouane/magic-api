ALTER TABLE users ADD COLUMN session_version UUID NOT NULL DEFAULT gen_random_uuid();
CREATE UNIQUE INDEX users_oauth_subject ON users (provider, provider_id) WHERE provider_id IS NOT NULL AND provider_id <> '';
CREATE FUNCTION invalidate_user_sessions() RETURNS TRIGGER AS $$
BEGIN
 IF (NEW.is_active, NEW.role, NEW.password_hash, NEW.email, NEW.deleted_at, NEW.provider, NEW.provider_id)
 IS DISTINCT FROM (OLD.is_active, OLD.role, OLD.password_hash, OLD.email, OLD.deleted_at, OLD.provider, OLD.provider_id) THEN
  NEW.session_version := gen_random_uuid();
 END IF;
 RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER invalidate_sessions BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION invalidate_user_sessions();
