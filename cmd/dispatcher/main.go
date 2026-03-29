package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/fystack/multichain-indexer/b2b-platform/internal/b2b"
	"github.com/nats-io/nats.go"
)

func main() {
	// Load Configuration (Simplified for MVP, using ENV for now)
	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		natsURL = "nats://localhost:4222"
	}
	webhookURL := os.Getenv("WEBHOOK_URL")
	webhookSecret := os.Getenv("WEBHOOK_SECRET")

	log.Println("Starting Webhook Dispatcher...")

	// 1. Connect to NATS
	nc, err := nats.Connect(natsURL)
	if err != nil {
		log.Fatalf("NATS connect error: %v", err)
	}
	defer nc.Close()

	// 2. Initialize JetStream
	js, err := nc.JetStream()
	if err != nil {
		log.Fatalf("JetStream error: %v", err)
	}

	// 3. Setup Handler
	handler := b2b.NewDispatcherHandler(js, webhookURL, webhookSecret)

	// 4. Run with Context
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		log.Println("Shutting down...")
		cancel()
	}()

	// Start consuming (Subject and Durable name from Plan)
	subject := "transfer.event.dispatch"
	durable := "b2b-webhook-dispatcher"
	
	if err := handler.Start(ctx, subject, durable); err != nil && err != context.Canceled {
		log.Fatalf("Dispatcher error: %v", err)
	}
}
