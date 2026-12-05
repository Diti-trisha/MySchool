package main

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type User struct {
	RegNo     int    `json:"reg_no"`
	FullName  string `json:"full_name"`
	Email     string `json:"email"`
	ClassName string `json:"class_name"`
	Subjects  string `json:"subjects"`
	PhoneNo   string `json:"phone_no"`
	Password  string `json:"password,omitempty"`
	Role      string `json:"role"`
}

type UserRepository struct {
	db *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) CreateUser(ctx context.Context, user *User) error {
	if user.Role == "" {
		user.Role = "student"
	}
	if user.Role != "student" {
		user.ClassName = ""
	}
	if user.Role != "teacher" {
		user.Subjects = ""
	}

	const q = `
		INSERT INTO users (reg_no, full_name, email, class_name, subjects, phone_no, password, role)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := r.db.Exec(ctx, q,
		user.RegNo, user.FullName, user.Email,
		user.ClassName, user.Subjects, user.PhoneNo, user.Password, user.Role,
	)
	return err
}

func (r *UserRepository) GetUserByRegNo(ctx context.Context, regNo int) (*User, error) {
	const q = `
		SELECT
			reg_no,
			full_name,
			email,
			COALESCE(class_name, ''),
			COALESCE(subjects, ''),
			COALESCE(phone_no, ''),
			password,
			role
		FROM users
		WHERE reg_no = $1
	`
	var u User
	err := r.db.QueryRow(ctx, q, regNo).Scan(
		&u.RegNo, &u.FullName, &u.Email,
		&u.ClassName, &u.Subjects, &u.PhoneNo, &u.Password, &u.Role,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *UserRepository) UpdateProfile(ctx context.Context, regNo int, email, phoneNo, hashedPassword string) error {
	if hashedPassword != "" {
		const q = `
			UPDATE users
			SET email = $1, phone_no = $2, password = $3
			WHERE reg_no = $4
		`
		_, err := r.db.Exec(ctx, q, email, phoneNo, hashedPassword, regNo)
		return err
	}

	const q = `
		UPDATE users
		SET email = $1, phone_no = $2
		WHERE reg_no = $3
	`
	_, err := r.db.Exec(ctx, q, email, phoneNo, regNo)
	return err
}