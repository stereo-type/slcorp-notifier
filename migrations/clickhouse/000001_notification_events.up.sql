CREATE TABLE IF NOT EXISTS notification_events
(
    event_time      DateTime,
    notification_id UUID,
    user_id         String,
    type            String,
    channel         String,
    provider        String,
    status          String,
    latency_ms      UInt32,
    date            Date DEFAULT toDate(event_time)
) ENGINE = MergeTree()
PARTITION BY date
ORDER BY (type, channel, event_time);
