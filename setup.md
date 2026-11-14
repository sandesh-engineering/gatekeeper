PROD

# HTTP framework

go get github.com/gin-gonic/gin

# ORM and PostgreSQL driver

go get gorm.io/gorm
go get gorm.io/driver/postgres

# Environment configuration

go get github.com/joho/godotenv

# Validation

go get github.com/go-playground/validator/v10

# Swagger integration

go get github.com/swaggo/gin-swagger
go get github.com/swaggo/files

# PostgreSQL driver error inspection

go get github.com/jackc/pgx/v5

DEV

# Swagger generator

go install github.com/swaggo/swag/cmd/swag@latest

# Migration CLI

go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest

# Hot reload

go install github.com/air-verse/air@latest
