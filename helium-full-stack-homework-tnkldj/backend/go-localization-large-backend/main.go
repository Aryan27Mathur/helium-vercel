package main

import (
	"encoding/json"
	"hash/fnv"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go-localization-large-backend/pkg/model"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
)

type PayloadEntry struct {
	Name string
	Data []byte
}

var payloads []PayloadEntry

// Pre-serialized JSON responses keyed by cohort index, avoids per-request marshaling.
var preSerializedResponses [][]byte

func init() {
	entries, err := os.ReadDir("payloads")
	if err != nil {
		log.Fatalf("Failed to read payloads directory: %v", err)
	}

	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		data, err := os.ReadFile(filepath.Join("payloads", name))
		if err != nil {
			log.Fatalf("Failed to read payload %s: %v", name, err)
		}
		payloads = append(payloads, PayloadEntry{Name: name, Data: data})
		log.Printf("Loaded payload: %s (%d bytes)", name, len(data))
	}

	if len(payloads) == 0 {
		log.Fatal("No payload files found in payloads/ directory")
	}
	log.Printf("Loaded %d payloads total", len(payloads))

	preSerializedResponses = make([][]byte, len(payloads))
	for i, entry := range payloads {
		resp := model.Response{
			ExperimentID:        "exp-001",
			SelectedPayloadName: entry.Name,
			Payload:             string(entry.Data),
		}
		data, err := json.Marshal(resp)
		if err != nil {
			log.Fatalf("Failed to pre-serialize response for %s: %v", entry.Name, err)
		}
		preSerializedResponses[i] = data
	}
	log.Printf("Pre-serialized %d experiment responses", len(preSerializedResponses))
}

func assignCohort(userID string, numPayloads int) int {
	h := fnv.New32a()
	h.Write([]byte(userID))
	return int(h.Sum32()) % numPayloads
}

func main() {
	app := fiber.New(fiber.Config{
		AppName:      "Go Localization Backend",
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  30 * time.Second,
		Concurrency:  256 * 1024,
		BodyLimit:    1 * 1024 * 1024,
	})

	app.Use(logger.New())
	app.Use(recover.New())
	app.Use(compress.New(compress.Config{Level: compress.LevelBestSpeed}))

	app.Get("/health", healthCheck)
	app.Post("/experiment", experiment)

	log.Fatal(app.Listen(":3000"))
}

func healthCheck(c *fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"status":  "ok",
		"message": "Server is running",
	})
}

func experiment(c *fiber.Ctx) error {
	var req model.Request
	if err := c.BodyParser(&req); err != nil || req.UserID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "userId is required",
		})
	}

	idx := assignCohort(req.UserID, len(payloads))

	c.Set("Content-Type", "application/json")
	return c.Send(preSerializedResponses[idx])
}
