ALTER TABLE notifications
    DROP CONSTRAINT IF EXISTS fk_notifications_template,
    DROP CONSTRAINT IF EXISTS fk_notifications_bulk;

DROP TABLE IF EXISTS notification_attachments;
DROP TABLE IF EXISTS attachments;
DROP TABLE IF EXISTS bulk_jobs;
DROP TABLE IF EXISTS user_optouts;
DROP TABLE IF EXISTS user_quiet_hours;
DROP TABLE IF EXISTS user_preferences;
DROP TABLE IF EXISTS templates;
DROP TABLE IF EXISTS notification_channels;
DROP TABLE IF EXISTS notifications;
