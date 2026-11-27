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