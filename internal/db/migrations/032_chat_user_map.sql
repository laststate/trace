-- Map chat identities (Slack/Discord/Telegram user ids) to Trace users.
CREATE TABLE IF NOT EXISTS chat_user_map (
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    chat TEXT NOT NULL,                 -- 'slack' | 'discord' | 'telegram'
    chat_user_id TEXT NOT NULL,         -- user id in that chat
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (project_id, chat, chat_user_id)
);
