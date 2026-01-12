#!/bin/bash

# Script to run all database migrations in order

DB_HOST=localhost
DB_PORT=5433
DB_USER=lunestay
DB_NAME=lunestay
DB_PASSWORD=lunestay   # ← add this line

export PGPASSWORD=$DB_PASSWORD   # ← this makes psql use it without asking

echo "Running all migrations against PostgreSQL at $DB_HOST:$DB_PORT..."

for migration in apps/backend/db/migrations/*.sql; do
    echo "Applying $migration..."
    psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d $DB_NAME -f "$migration"
    if [ $? -ne 0 ]; then
        echo "ERROR: Migration $migration failed!"
        exit 1
    fi
    echo "Success: $migration applied"
done

echo "All migrations completed successfully!"
echo "You can now connect with:"
echo "psql -h localhost -p 5433 -U lunestay -d lunestay"