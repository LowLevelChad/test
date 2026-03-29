package b2b

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/fystack/multichain-indexer/b2b-platform/pkg/common/types"
	"github.com/nats-io/nats.go"
)

// DispatcherHandler manages the flow from NATS event to Webhook delivery
type DispatcherHandler struct {
	js            nats.JetStreamContext
	webhookURL    string
	webhookSecret []byte
	httpClient    *http.Client
}

func NewDispatcherHandler(js nats.JetStreamContext, url string, secret string) *DispatcherHandler {
	return &DispatcherHandler{
		js:            js,
		webhookURL:    url,
		webhookSecret: []byte(secret),
		httpClient:    &http.Client{Timeout: 10 * time.Second},
	}
}

// Start consuming events from NATS JetStream
func (h *DispatcherHandler) Start(ctx context.Context, subject string, durableName string) error {
	// Durable pull consumer
	sub, err := h.js.PullSubscribe(
		subject,
		durableName,
		nats.PullMaxWaiting(128),
	)
	if err != nil {
		return fmt.Errorf("pull subscribe: %w", err)
	}

	log.Printf("Listening for events on %s with durable %s", subject, durableName)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			msgs, err := sub.Fetch(1, nats.Context(ctx))
			if err != nil {
				if err == nats.ErrTimeout || err == context.Canceled {
					continue
				}
				log.Printf("Error fetching message: %v", err)
				time.Sleep(time.Second)
				continue
			}

			for _, m := range msgs {
				if err := h.processMessage(m); err != nil {
					log.Printf("Process error (redelivering later): %v", err)
					m.Nak()
				} else {
					m.Ack()
				}
			}
		}
	}
}

func (h *DispatcherHandler) processMessage(m *nats.Msg) error {
	var tx types.Transaction
	if err := json.Unmarshal(m.Data, &tx); err != nil {
		return fmt.Errorf("unmarshal transaction: %w", err)
	}

	log.Printf("Processing tx: %s on %s", tx.TxHash, tx.NetworkId)

	// 1. Checkpoint/Confirmation Gate (Sui specific example)
	// In Phase 1, we assume the indexer only emits confirmed events for Sui.
	// Future phases will add a Redis-backed confirmation gate here.

	// 2. Build Webhook Payload
	payload := WebhookPayload{
		EventID:        fmt.Sprintf("evt_%d", time.Now().UnixNano()),
		EventType:      "payment.confirmed",
		BusinessID:     "biz_extract_from_db", // TODO: Lookup businessId by recipient address
		WebhookVersion: "1.0",
		SentAt:         time.Now(),
		Transaction:    tx,
		Settlement: SettlementInfo{
			Status: "pending",
		},
	}

	// 3. Dispatch with Retry
	return h.dispatchWithRetry(payload)
}

func (h *DispatcherHandler) dispatchWithRetry(payload WebhookPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	backoff := []time.Duration{2 * time.Second, 8 * time.Second, 30 * time.Second, 2 * time.Minute}

	for i := 0; i <= len(backoff); i++ {
		req, err := http.NewRequest("POST", h.webhookURL, bytes.NewBuffer(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		AttachSignature(req, h.webhookSecret, body)

		resp, err := h.httpClient.Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			return nil
		}

		if i < len(backoff) {
			log.Printf("Webhook attempt %d failed, retrying in %s...", i+1, backoff[i])
			time.Sleep(backoff[i])
		} else {
			return fmt.Errorf("all webhook retries exhausted")
		}
	}

	return nil
}
