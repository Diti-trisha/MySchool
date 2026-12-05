CREATE TABLE IF NOT EXISTS users (
    reg_no INT PRIMARY KEY,
    full_name TEXT NOT NULL,
    email TEXT UNIQUE NOT NULL,
    class_name TEXT NOT NULL DEFAULT '',
    subjects TEXT NOT NULL DEFAULT '',
    phone_no TEXT,
    password TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'student'
);

CREATE TABLE IF NOT EXISTS subjects_catalog (
    id SERIAL PRIMARY KEY,
    name TEXT UNIQUE NOT NULL
);

CREATE TABLE IF NOT EXISTS qna_questions (
    id SERIAL PRIMARY KEY,
    student_reg_no INT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    class_name TEXT NOT NULL DEFAULT '',
    subject TEXT NOT NULL,
    question TEXT NOT NULL,
    answer TEXT NOT NULL DEFAULT '',
    answered_by INT REFERENCES users(reg_no),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    answered_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS teacher_notices (
    id SERIAL PRIMARY KEY,
    class_name TEXT NOT NULL DEFAULT '',
    subject TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    message TEXT NOT NULL,
    posted_by INT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS teacher_notes (
    id BIGSERIAL PRIMARY KEY,
    teacher_reg_no INT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    title TEXT NOT NULL,
    material_link TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS teacher_reminders (
    id BIGSERIAL PRIMARY KEY,
    teacher_reg_no INT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    title TEXT NOT NULL,
    remind_at TIMESTAMPTZ NOT NULL,
    is_done BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS notifications (
    id BIGSERIAL PRIMARY KEY,
    recipient_reg_no INT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    message TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);