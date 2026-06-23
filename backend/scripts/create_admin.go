package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	// Database connection
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://dgt:dgt123@localhost:5432/dgt_saas?sslmode=disable"
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer pool.Close()

	// Admin credentials
	username := "admin"
	password := "Admin@2024"
	name := "超级管理员"

	// Hash password
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		log.Fatalf("Failed to hash password: %v", err)
	}

	// Check if admin exists
	var exists bool
	err = pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE username = $1)", username).Scan(&exists)
	if err != nil {
		log.Fatalf("Failed to check admin existence: %v", err)
	}

	if exists {
		fmt.Println("Admin user already exists")
		return
	}

	// Create admin user
	userID := "local_" + username
	_, err = pool.Exec(ctx, `
		INSERT INTO users (id, username, name, password_hash, auth_type, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'local', 'active', NOW(), NOW())
	`, userID, username, name, string(hash))
	if err != nil {
		log.Fatalf("Failed to create admin user: %v", err)
	}

	// Assign admin role
	_, err = pool.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id, assigned_at)
		SELECT $1, id, NOW() FROM roles WHERE code = 'admin'
	`, userID)
	if err != nil {
		log.Fatalf("Failed to assign admin role: %v", err)
	}

	fmt.Println("========================================")
	fmt.Println("Super admin account created successfully!")
	fmt.Println("========================================")
	fmt.Printf("Username: %s\n", username)
	fmt.Printf("Password: %s\n", password)
	fmt.Println("========================================")
	fmt.Println("Please change the password after first login!")
	fmt.Println("========================================")
}
