CREATE TABLE users(
	id BIGSERIAL PRIMARY KEY,
	username VARCHAR(50) NOT NULL,
	password_hash TEXT NOT NULL,
	display_name VARCHAR(100),
	created_at TIMESTAMP WITH TIME ZONE DEFAULT now()
);


CREATE TABLE rooms(
	id BIGSERIAL PRIMARY KEY,
	name VARCHAR(150) NOT NULL,
	is_private BOOLEAN DEFAULT FALSE,
	created_by BIGINT REFERENCES users(id),
	created_at TIMESTAMP WITH TIME ZONE DEFAULT now()
);

CREATE TABLE messages (
	id BIGSERIAL PRIMARY KEY,
	room_id BIGINT REFERENCES rooms(id) ON DELETE CASCADE,
	user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
	content TEXT NOT NULL,
	created_at TIMESTAMP WITH TIME ZONE DEFAULT now()
);

CREATE INDEX idx_messages_room_created_at ON messages(room_id, created_at DESC);

CREATE TABLE room_members(
	id BIGSERIAL PRIMARY KEY,
	room_id BIGINT NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
	user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	joined_at TIMESTAMP WITH TIME ZONE DEFAULT now(),
	UNIQUE (room_id, user_id)
);

