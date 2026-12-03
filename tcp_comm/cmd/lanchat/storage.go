package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"lanchat/internal/chat"
)

func mongoSource() (string, string, error) {
	db := env("MONGO_DATABASE", "comm_tcp")
	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		password := os.Getenv("MONGO_APP_PASSWORD")
		if password == "" {
			return "", "", errors.New("set MONGO_URI or MONGO_APP_PASSWORD")
		}
		uri = (&url.URL{Scheme: "mongodb", Host: net.JoinHostPort(env("MONGO_HOST", "127.0.0.1"), env("MONGO_PORT", "27017")), User: url.UserPassword("comm_tcp", password), Path: "/" + db}).String()
	}
	return uri, db, nil
}

func openStorage() (*chat.Store, *chat.MinIOObjects, error) {
	secure, err := strconv.ParseBool(env("MINIO_SECURE", "false"))
	if err != nil {
		return nil, nil, errors.New("MINIO_SECURE must be true or false")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	objects, err := chat.OpenMinIO(ctx, chat.MinIOConfig{
		Endpoint: env("MINIO_ENDPOINT", "127.0.0.1:9000"), Bucket: env("MINIO_BUCKET", "comm-tcp"),
		AccessKey: os.Getenv("MINIO_ACCESS_KEY"), SecretKey: os.Getenv("MINIO_SECRET_KEY"), Secure: secure,
	})
	if err != nil {
		return nil, nil, err
	}
	if uri := os.Getenv("DATABASE_URL"); uri != "" {
		store, err := chat.OpenPostgresStore(ctx, uri)
		return store, objects, err
	}
	uri, db, err := mongoSource()
	if err != nil {
		return nil, nil, err
	}
	store, err := chat.OpenMongoStore(ctx, uri, db)
	return store, objects, err
}

func runMongoMigration() error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	uri, db, err := mongoSource()
	if err != nil {
		return err
	}
	pg, err := chat.OpenPostgresStore(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pg.Close()
	report, err := pg.MigrateMongo(ctx, uri, db)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(report)
}
