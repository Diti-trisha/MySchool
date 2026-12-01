CREATE TABLE IF NOT EXISTS users (
    reg_no INT PRIMARY KEY,
    full_name VARCHAR(100) NOT NULL,
    email VARCHAR(150) UNIQUE NOT NULL,
    password VARCHAR(255) NOT NULL,
    dept VARCHAR(50) NOT NULL,
    phone_no VARCHAR(20),
    role VARCHAR(20) NOT NULL DEFAULT 'student'
);

CREATE TABLE IF NOT EXISTS calendar_days (
    calendar_date DATE PRIMARY KEY,
    day_type VARCHAR(20) NOT NULL CHECK (day_type IN ('regular', 'holiday', 'event')),
    day_description TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS attendance (
    reg_no INT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    attendance_date DATE NOT NULL,
    present BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (reg_no, attendance_date)
);

CREATE TABLE IF NOT EXISTS qna_questions (
    id SERIAL PRIMARY KEY,
    student_reg_no INT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    subject VARCHAR(100) NOT NULL,
    question TEXT NOT NULL,
    answer TEXT NOT NULL DEFAULT '',
    answered_by INT REFERENCES users(reg_no) ON DELETE SET NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    answered_at TIMESTAMP
);

CREATE TABLE IF NOT EXISTS teacher_notices (
    id SERIAL PRIMARY KEY,
    dept VARCHAR(50) NOT NULL,
    title VARCHAR(150) NOT NULL,
    message TEXT NOT NULL,
    posted_by INT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS routine_slots (
    id SERIAL PRIMARY KEY,
    slot_order INT NOT NULL DEFAULT 1,
    slot_type VARCHAR(20) NOT NULL CHECK (slot_type IN ('class', 'break')),
    start_time VARCHAR(10) NOT NULL,
    end_time VARCHAR(10) NOT NULL,
    title VARCHAR(120) NOT NULL,
    teacher VARCHAR(100) NOT NULL DEFAULT '',
    classroom VARCHAR(60) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS teacher_notes (
    id BIGSERIAL PRIMARY KEY,
    teacher_reg_no BIGINT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    title TEXT NOT NULL,
    material_link TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_teacher_notes_teacher ON teacher_notes(teacher_reg_no, updated_at DESC);

CREATE TABLE IF NOT EXISTS teacher_reminders (
    id BIGSERIAL PRIMARY KEY,
    teacher_reg_no BIGINT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    title TEXT NOT NULL,
    remind_at TIMESTAMPTZ NOT NULL,
    is_done BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_teacher_reminders_teacher ON teacher_reminders(teacher_reg_no, is_done, remind_at ASC);

CREATE TABLE IF NOT EXISTS notifications (
    id BIGSERIAL PRIMARY KEY,
    recipient_reg_no BIGINT NOT NULL REFERENCES users(reg_no) ON DELETE CASCADE,
    kind TEXT NOT NULL, -- 'notice' | 'qna_question' | 'qna_reply' | 'reminder'
    title TEXT NOT NULL,
    message TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_notifications_recipient_created
    ON notifications(recipient_reg_no, created_at DESC, id DESC);