DROP TRIGGER invalidate_sessions ON users;
DROP FUNCTION invalidate_user_sessions();
DROP INDEX users_oauth_subject;
ALTER TABLE users DROP COLUMN session_version;
