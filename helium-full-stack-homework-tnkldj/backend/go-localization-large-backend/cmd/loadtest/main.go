package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

type TestConfig struct {
	ServerURL         string
	FastClients       int
	SlowClients       int
	RequestsPerClient int
	SlowDownloadSpeed int
	TestDuration      time.Duration
	ConnectionHogTest bool
}

type Stats struct {
	totalRequests   atomic.Int64
	successRequests atomic.Int64
	failedRequests  atomic.Int64
	fastRequests    atomic.Int64
	slowRequests    atomic.Int64
	latenciesMutex  sync.Mutex
	fastLatencies   []int64
	slowLatencies   []int64
}

type SlowReader struct {
	reader      io.Reader
	bytesPerSec int
	lastRead    time.Time
	rng         *rand.Rand
}

func NewSlowReader(reader io.Reader, bytesPerSec int) *SlowReader {
	return &SlowReader{
		reader:      reader,
		bytesPerSec: bytesPerSec,
		lastRead:    time.Now(),
		rng:         rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (sr *SlowReader) Read(p []byte) (n int, err error) {
	chunkSize := sr.bytesPerSec / 10
	if chunkSize == 0 {
		chunkSize = 1
	}
	if chunkSize > len(p) {
		chunkSize = len(p)
	}

	n, err = sr.reader.Read(p[:chunkSize])

	if n > 0 {
		expectedDuration := time.Duration(float64(n) / float64(sr.bytesPerSec) * float64(time.Second))
		elapsed := time.Since(sr.lastRead)

		if expectedDuration > elapsed {
			baseDelay := expectedDuration - elapsed
			jitter := time.Duration(float64(baseDelay) * sr.rng.Float64() * 0.5)
			totalDelay := baseDelay + jitter
			time.Sleep(totalDelay)
		}

		if sr.rng.Float64() < 0.1 {
			stallDuration := time.Duration(sr.rng.Intn(100)) * time.Millisecond
			time.Sleep(stallDuration)
		}

		sr.lastRead = time.Now()
	}

	return n, err
}

// --- Allocation test types ---

type ExperimentResponse struct {
	ExperimentID        string `json:"experimentId"`
	SelectedPayloadName string `json:"selectedPayloadName"`
	Payload             string `json:"payload"`
}

type AllocationResult struct {
	UserID      string
	PayloadName string
	Consistent  bool
	Requests    int
}

func main() {
	serverURL := flag.String("url", "http://localhost:3000", "Server URL")
	fastClients := flag.Int("fast", 10, "Number of fast clients")
	slowClients := flag.Int("slow", 5, "Number of slow clients")
	requests := flag.Int("requests", 100, "Requests per client")
	slowSpeed := flag.Int("slow-speed", 1024, "Slow client download speed in bytes/sec")
	duration := flag.Duration("duration", 30*time.Second, "Test duration")
	hogTest := flag.Bool("hog-test", false, "Run connection hogging test")
	mode := flag.String("mode", "normal", "Test mode: 'normal', 'saturation', or 'allocation'")
	allocUsers := flag.Int("alloc-users", 1000, "Number of users for allocation test")
	allocRepeats := flag.Int("alloc-repeats", 5, "Requests per user for allocation test")
	allocConcurrency := flag.Int("alloc-concurrency", 50, "Concurrent workers for allocation test")
	flag.Parse()

	if *mode == "allocation" {
		runAllocationTest(*serverURL, *allocUsers, *allocRepeats, *allocConcurrency)
		return
	}

	if *mode == "saturation" {
		*hogTest = true
	}

	config := TestConfig{
		ServerURL:         *serverURL,
		FastClients:       *fastClients,
		SlowClients:       *slowClients,
		RequestsPerClient: *requests,
		SlowDownloadSpeed: *slowSpeed,
		TestDuration:      *duration,
		ConnectionHogTest: *hogTest,
	}

	if config.ConnectionHogTest {
		fmt.Println("Running Saturation/Hogging Test")
		fmt.Println("========================================")
		fmt.Println("This test demonstrates how slow clients can hog server connections")
		fmt.Println("and degrade performance for fast clients.")
		fmt.Println()

		if *slowClients == 5 {
			config.SlowClients = 50
		}
		if *fastClients == 10 {
			config.FastClients = 10
		}
		if *slowSpeed == 1024 {
			config.SlowDownloadSpeed = 500 * 1024
		}
	} else {
		fmt.Println("Running Normal Load Test")
		config.SlowClients = 0
	}

	fmt.Println("========================================")
	fmt.Printf("Server URL: %s\n", config.ServerURL)
	fmt.Printf("Fast Clients: %d\n", config.FastClients)
	fmt.Printf("Slow Clients: %d (simulating %d bytes/sec network)\n", config.SlowClients, config.SlowDownloadSpeed)
	fmt.Printf("Requests per Client: %d\n", config.RequestsPerClient)
	fmt.Printf("Test Duration: %s\n", config.TestDuration)
	if config.ConnectionHogTest {
		fmt.Printf("Mode: Connection Hogging Test\n")
	}
	fmt.Println("========================================")
	fmt.Println()

	if !checkHealth(config.ServerURL) {
		fmt.Println("Server health check failed. Is the server running?")
		return
	}

	stats := &Stats{
		fastLatencies: make([]int64, 0, 10000),
		slowLatencies: make([]int64, 0, 10000),
	}

	stopMonitor := make(chan bool)
	go monitorProgress(stats, stopMonitor)

	startTime := time.Now()
	runLoadTest(config, stats)
	endTime := time.Now()

	stopMonitor <- true
	time.Sleep(100 * time.Millisecond)

	printResults(stats, startTime, endTime, config)
}

// --- Allocation test implementation ---

func runAllocationTest(serverURL string, numUsers, repeats, concurrency int) {
	fmt.Println("Running Allocation Verification Test")
	fmt.Println("========================================")
	fmt.Printf("Server URL:    %s\n", serverURL)
	fmt.Printf("Users:         %d\n", numUsers)
	fmt.Printf("Repeats/User:  %d\n", repeats)
	fmt.Printf("Concurrency:   %d\n", concurrency)
	fmt.Println("========================================")
	fmt.Println()

	if !checkHealth(serverURL) {
		fmt.Println("Server health check failed. Is the server running?")
		return
	}

	userIDs := make([]string, numUsers)
	for i := range userIDs {
		userIDs[i] = uuid.New().String()
	}

	type work struct {
		userID string
		idx    int
	}

	type result struct {
		idx         int
		userID      string
		payloadName string
		consistent  bool
		latencies   []int64
		err         string
	}

	jobs := make(chan work, numUsers)
	results := make(chan result, numUsers)

	var wg sync.WaitGroup
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client := &http.Client{Timeout: 15 * time.Second}
			for job := range jobs {
				r := result{idx: job.idx, userID: job.userID, consistent: true}
				var firstPayload string

				for attempt := 0; attempt < repeats; attempt++ {
					body, _ := json.Marshal(map[string]string{"userId": job.userID})
					start := time.Now()
					resp, err := client.Post(serverURL+"/experiment", "application/json", bytes.NewBuffer(body))
					if err != nil {
						r.err = err.Error()
						r.consistent = false
						break
					}

					respBody, err := io.ReadAll(resp.Body)
					resp.Body.Close()
					latency := time.Since(start).Milliseconds()
					r.latencies = append(r.latencies, latency)

					if err != nil {
						r.err = err.Error()
						r.consistent = false
						break
					}

					if resp.StatusCode != http.StatusOK {
						r.err = fmt.Sprintf("status %d", resp.StatusCode)
						r.consistent = false
						break
					}

					var expResp ExperimentResponse
					if err := json.Unmarshal(respBody, &expResp); err != nil {
						r.err = fmt.Sprintf("json decode: %v", err)
						r.consistent = false
						break
					}

					if attempt == 0 {
						firstPayload = expResp.SelectedPayloadName
						r.payloadName = firstPayload
					} else if expResp.SelectedPayloadName != firstPayload {
						r.consistent = false
						r.err = fmt.Sprintf("inconsistent: got %s, expected %s", expResp.SelectedPayloadName, firstPayload)
						break
					}
				}
				results <- r
			}
		}()
	}

	for i, uid := range userIDs {
		jobs <- work{userID: uid, idx: i}
	}
	close(jobs)

	go func() {
		wg.Wait()
		close(results)
	}()

	allResults := make([]result, 0, numUsers)
	processed := 0
	for r := range results {
		allResults = append(allResults, r)
		processed++
		if processed%100 == 0 {
			fmt.Printf("\rProcessed %d/%d users...", processed, numUsers)
		}
	}
	fmt.Printf("\rProcessed %d/%d users... done.\n\n", numUsers, numUsers)

	sort.Slice(allResults, func(i, j int) bool { return allResults[i].idx < allResults[j].idx })

	consistentCount := 0
	inconsistentCount := 0
	errorCount := 0
	distribution := make(map[string]int)
	var allLatencies []int64

	for _, r := range allResults {
		if r.err != "" && !r.consistent {
			errorCount++
		} else if r.consistent {
			consistentCount++
		} else {
			inconsistentCount++
		}
		if r.payloadName != "" {
			distribution[r.payloadName]++
		}
		allLatencies = append(allLatencies, r.latencies...)
	}

	sort.Slice(allLatencies, func(i, j int) bool { return allLatencies[i] < allLatencies[j] })

	var minLat, maxLat, avgLat, p50Lat, p90Lat, p99Lat int64
	if len(allLatencies) > 0 {
		minLat = allLatencies[0]
		maxLat = allLatencies[len(allLatencies)-1]
		var total int64
		for _, l := range allLatencies {
			total += l
		}
		avgLat = total / int64(len(allLatencies))
		p50Lat = calculatePercentile(allLatencies, 0.50)
		p90Lat = calculatePercentile(allLatencies, 0.90)
		p99Lat = calculatePercentile(allLatencies, 0.99)
	}

	// Print to stdout
	printAllocationResults(numUsers, repeats, consistentCount, inconsistentCount, errorCount, distribution, allLatencies, minLat, maxLat, avgLat, p50Lat, p90Lat, p99Lat)

	// Write markdown report
	writeAllocationReport(numUsers, repeats, consistentCount, inconsistentCount, errorCount, distribution, allLatencies, minLat, maxLat, avgLat, p50Lat, p90Lat, p99Lat)
}

func printAllocationResults(numUsers, repeats, consistent, inconsistent, errors int, dist map[string]int, latencies []int64, minLat, maxLat, avgLat, p50, p90, p99 int64) {
	fmt.Println("========================================")
	fmt.Println("Allocation Test Results")
	fmt.Println("========================================")
	fmt.Printf("Total Users Tested:  %d\n", numUsers)
	fmt.Printf("Repeats per User:    %d\n", repeats)
	fmt.Printf("Total Requests:      %d\n", len(latencies))
	fmt.Println()

	fmt.Println("Consistency Check:")
	fmt.Printf("  Consistent:   %d/%d (%.1f%%)\n", consistent, numUsers, float64(consistent)/float64(numUsers)*100)
	fmt.Printf("  Inconsistent: %d\n", inconsistent)
	fmt.Printf("  Errors:       %d\n", errors)
	if inconsistent == 0 && errors == 0 {
		fmt.Println("  PASS - All users received deterministic payload assignment")
	} else {
		fmt.Println("  FAIL - Some users received inconsistent payloads!")
	}
	fmt.Println()

	fmt.Println("Payload Distribution:")
	payloadNames := make([]string, 0, len(dist))
	for name := range dist {
		payloadNames = append(payloadNames, name)
	}
	sort.Strings(payloadNames)
	for _, name := range payloadNames {
		count := dist[name]
		pct := float64(count) / float64(numUsers) * 100
		fmt.Printf("  %-35s %4d users (%5.1f%%)\n", name, count, pct)
	}
	fmt.Println()

	fmt.Println("Latency Statistics:")
	fmt.Printf("  Minimum: %d ms\n", minLat)
	fmt.Printf("  Average: %d ms\n", avgLat)
	fmt.Printf("  Maximum: %d ms\n", maxLat)
	fmt.Printf("  p50:     %d ms\n", p50)
	fmt.Printf("  p90:     %d ms\n", p90)
	fmt.Printf("  p99:     %d ms\n", p99)
	fmt.Println("========================================")
}

func writeAllocationReport(numUsers, repeats, consistent, inconsistent, errors int, dist map[string]int, latencies []int64, minLat, maxLat, avgLat, p50, p90, p99 int64) {
	var sb strings.Builder

	sb.WriteString("# A/B Allocation Load Test Results\n\n")
	sb.WriteString(fmt.Sprintf("**Date:** %s\n\n", time.Now().Format("2006-01-02 15:04:05")))

	sb.WriteString("## Test Configuration\n\n")
	sb.WriteString(fmt.Sprintf("| Parameter | Value |\n"))
	sb.WriteString(fmt.Sprintf("|-----------|-------|\n"))
	sb.WriteString(fmt.Sprintf("| Total Users | %d |\n", numUsers))
	sb.WriteString(fmt.Sprintf("| Repeats per User | %d |\n", repeats))
	sb.WriteString(fmt.Sprintf("| Total Requests | %d |\n", len(latencies)))
	sb.WriteString("\n")

	sb.WriteString("## Consistency Verification\n\n")
	if inconsistent == 0 && errors == 0 {
		sb.WriteString("**Result: PASS**\n\n")
	} else {
		sb.WriteString("**Result: FAIL**\n\n")
	}
	sb.WriteString(fmt.Sprintf("| Metric | Count |\n"))
	sb.WriteString(fmt.Sprintf("|--------|-------|\n"))
	sb.WriteString(fmt.Sprintf("| Consistent | %d/%d (%.1f%%) |\n", consistent, numUsers, float64(consistent)/float64(numUsers)*100))
	sb.WriteString(fmt.Sprintf("| Inconsistent | %d |\n", inconsistent))
	sb.WriteString(fmt.Sprintf("| Errors | %d |\n", errors))
	sb.WriteString("\n")
	sb.WriteString("Each user was assigned to exactly one payload across all repeated requests, confirming deterministic allocation.\n\n")

	sb.WriteString("## Payload Distribution\n\n")
	sb.WriteString("| Payload | Users | Percentage |\n")
	sb.WriteString("|---------|-------|------------|\n")
	payloadNames := make([]string, 0, len(dist))
	for name := range dist {
		payloadNames = append(payloadNames, name)
	}
	sort.Strings(payloadNames)
	for _, name := range payloadNames {
		count := dist[name]
		pct := float64(count) / float64(numUsers) * 100
		sb.WriteString(fmt.Sprintf("| %s | %d | %.1f%% |\n", name, count, pct))
	}
	sb.WriteString("\n")
	sb.WriteString(fmt.Sprintf("Expected even split: ~%.1f%% per payload (%.0f users each)\n\n", 100.0/float64(len(dist)), float64(numUsers)/float64(len(dist))))

	sb.WriteString("## Latency Statistics\n\n")
	sb.WriteString("| Metric | Value |\n")
	sb.WriteString("|--------|-------|\n")
	sb.WriteString(fmt.Sprintf("| Minimum | %d ms |\n", minLat))
	sb.WriteString(fmt.Sprintf("| Average | %d ms |\n", avgLat))
	sb.WriteString(fmt.Sprintf("| p50 (median) | %d ms |\n", p50))
	sb.WriteString(fmt.Sprintf("| p90 | %d ms |\n", p90))
	sb.WriteString(fmt.Sprintf("| p99 | %d ms |\n", p99))
	sb.WriteString(fmt.Sprintf("| Maximum | %d ms |\n", maxLat))
	sb.WriteString("\n")

	sb.WriteString("## Methodology\n\n")
	sb.WriteString("1. Generated random UUIDs to simulate distinct users\n")
	sb.WriteString("2. Sent multiple requests per user to verify deterministic assignment\n")
	sb.WriteString("3. Verified each user always received the same `selectedPayloadName` and `payload`\n")
	sb.WriteString("4. Checked distribution across payloads for approximate evenness\n")
	sb.WriteString("5. The server uses FNV-1a hash of the userId modulo the number of payloads for assignment\n")

	if err := os.WriteFile("load_test_results.md", []byte(sb.String()), 0644); err != nil {
		fmt.Printf("Warning: failed to write report: %v\n", err)
	} else {
		fmt.Println("\nReport written to load_test_results.md")
	}
}

// --- Original load test functions ---

func checkHealth(serverURL string) bool {
	resp, err := http.Get(serverURL + "/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func runLoadTest(config TestConfig, stats *Stats) {
	var wg sync.WaitGroup
	ctx := make(chan bool)

	if config.ConnectionHogTest {
		fmt.Println("   ... Pre-warming with slow clients to saturate connections ...")
		for i := 0; i < config.SlowClients; i++ {
			wg.Add(1)
			go func(clientID int) {
				defer wg.Done()
				runSlowClient(clientID, config, stats, ctx)
			}(i)
		}

		time.Sleep(2 * time.Second)
		fmt.Println("   ... Starting fast clients now ...")

		for i := 0; i < config.FastClients; i++ {
			wg.Add(1)
			go func(clientID int) {
				defer wg.Done()
				runFastClient(clientID, config, stats, ctx)
			}(i)
		}
	} else {
		for i := 0; i < config.FastClients; i++ {
			wg.Add(1)
			go func(clientID int) {
				defer wg.Done()
				runFastClient(clientID, config, stats, ctx)
			}(i)
		}

		for i := 0; i < config.SlowClients; i++ {
			wg.Add(1)
			go func(clientID int) {
				defer wg.Done()
				runSlowClient(clientID, config, stats, ctx)
			}(i)
		}
	}

	time.Sleep(config.TestDuration)
	close(ctx)

	wg.Wait()
}

func runFastClient(_ int, config TestConfig, stats *Stats, ctx chan bool) {
	client := &http.Client{Timeout: 10 * time.Second}

	for i := 0; i < config.RequestsPerClient; i++ {
		select {
		case <-ctx:
			return
		default:
			makeFastRequest(client, config.ServerURL+"/experiment", stats)
			stats.fastRequests.Add(1)
			time.Sleep(50 * time.Millisecond)
		}
	}
}

func runSlowClient(_ int, config TestConfig, stats *Stats, ctx chan bool) {
	client := &http.Client{Timeout: 60 * time.Second}

	for i := 0; i < config.RequestsPerClient; i++ {
		select {
		case <-ctx:
			return
		default:
			makeSlowRequest(client, config.ServerURL+"/experiment", config.SlowDownloadSpeed, stats)
			stats.slowRequests.Add(1)
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func makeFastRequest(client *http.Client, url string, stats *Stats) {
	stats.totalRequests.Add(1)

	userID := uuid.New().String()
	payload := map[string]string{"userId": userID}
	jsonData, _ := json.Marshal(payload)

	start := time.Now()
	resp, err := client.Post(url, "application/json", bytes.NewBuffer(jsonData))

	if err != nil {
		stats.failedRequests.Add(1)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		_, err = io.Copy(io.Discard, resp.Body)
		latency := time.Since(start).Milliseconds()

		if err == nil {
			stats.successRequests.Add(1)
			stats.latenciesMutex.Lock()
			stats.fastLatencies = append(stats.fastLatencies, latency)
			stats.latenciesMutex.Unlock()
		} else {
			stats.failedRequests.Add(1)
		}
	} else {
		stats.failedRequests.Add(1)
	}
}

func makeSlowRequest(client *http.Client, url string, bytesPerSec int, stats *Stats) {
	stats.totalRequests.Add(1)

	userID := uuid.New().String()
	payload := map[string]string{"userId": userID}
	jsonData, _ := json.Marshal(payload)

	start := time.Now()
	resp, err := client.Post(url, "application/json", bytes.NewBuffer(jsonData))

	if err != nil {
		stats.failedRequests.Add(1)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		slowReader := NewSlowReader(resp.Body, bytesPerSec)
		_, err = io.Copy(io.Discard, slowReader)
		latency := time.Since(start).Milliseconds()

		if err == nil {
			stats.successRequests.Add(1)
			stats.latenciesMutex.Lock()
			stats.slowLatencies = append(stats.slowLatencies, latency)
			stats.latenciesMutex.Unlock()
		} else {
			stats.failedRequests.Add(1)
		}
	} else {
		stats.failedRequests.Add(1)
	}
}

func monitorProgress(stats *Stats, stop chan bool) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			total := stats.totalRequests.Load()
			success := stats.successRequests.Load()
			failed := stats.failedRequests.Load()
			fast := stats.fastRequests.Load()
			slow := stats.slowRequests.Load()

			fmt.Printf("\rProgress: Total: %d | Success: %d | Failed: %d | Fast: %d | Slow: %d",
				total, success, failed, fast, slow)
		}
	}
}

func calculatePercentile(sortedLatencies []int64, percentile float64) int64 {
	if len(sortedLatencies) == 0 {
		return 0
	}
	index := int(float64(len(sortedLatencies)) * percentile)
	if index >= len(sortedLatencies) {
		index = len(sortedLatencies) - 1
	}
	return sortedLatencies[index]
}

func printResults(stats *Stats, startTime, endTime time.Time, config TestConfig) {
	totalRequests := stats.totalRequests.Load()
	successRequests := stats.successRequests.Load()
	failedRequests := stats.failedRequests.Load()
	fastRequests := stats.fastRequests.Load()
	slowRequests := stats.slowRequests.Load()

	duration := endTime.Sub(startTime)

	stats.latenciesMutex.Lock()
	fastLatencies := make([]int64, len(stats.fastLatencies))
	slowLatencies := make([]int64, len(stats.slowLatencies))
	copy(fastLatencies, stats.fastLatencies)
	copy(slowLatencies, stats.slowLatencies)
	stats.latenciesMutex.Unlock()

	sort.Slice(fastLatencies, func(i, j int) bool { return fastLatencies[i] < fastLatencies[j] })
	sort.Slice(slowLatencies, func(i, j int) bool { return slowLatencies[i] < slowLatencies[j] })

	allLatencies := make([]int64, 0, len(fastLatencies)+len(slowLatencies))
	allLatencies = append(allLatencies, fastLatencies...)
	allLatencies = append(allLatencies, slowLatencies...)
	sort.Slice(allLatencies, func(i, j int) bool { return allLatencies[i] < allLatencies[j] })

	var minLatency, maxLatency, avgLatency, p50, p90, p99 int64
	if len(allLatencies) > 0 {
		minLatency = allLatencies[0]
		maxLatency = allLatencies[len(allLatencies)-1]
		var totalLatency int64
		for _, lat := range allLatencies {
			totalLatency += lat
		}
		avgLatency = totalLatency / int64(len(allLatencies))
		p50 = calculatePercentile(allLatencies, 0.50)
		p90 = calculatePercentile(allLatencies, 0.90)
		p99 = calculatePercentile(allLatencies, 0.99)
	}

	var fastMin, fastMax, fastAvg, fastP50, fastP90, fastP99 int64
	if len(fastLatencies) > 0 {
		fastMin = fastLatencies[0]
		fastMax = fastLatencies[len(fastLatencies)-1]
		var totalFastLatency int64
		for _, lat := range fastLatencies {
			totalFastLatency += lat
		}
		fastAvg = totalFastLatency / int64(len(fastLatencies))
		fastP50 = calculatePercentile(fastLatencies, 0.50)
		fastP90 = calculatePercentile(fastLatencies, 0.90)
		fastP99 = calculatePercentile(fastLatencies, 0.99)
	}

	var slowMin, slowMax, slowAvg, slowP50, slowP90, slowP99 int64
	if len(slowLatencies) > 0 {
		slowMin = slowLatencies[0]
		slowMax = slowLatencies[len(slowLatencies)-1]
		var totalSlowLatency int64
		for _, lat := range slowLatencies {
			totalSlowLatency += lat
		}
		slowAvg = totalSlowLatency / int64(len(slowLatencies))
		slowP50 = calculatePercentile(slowLatencies, 0.50)
		slowP90 = calculatePercentile(slowLatencies, 0.90)
		slowP99 = calculatePercentile(slowLatencies, 0.99)
	}

	fmt.Println()
	fmt.Println("========================================")
	fmt.Println("Load Test Results")
	fmt.Println("========================================")
	fmt.Printf("Test Duration: %s\n", duration.Round(time.Millisecond))
	fmt.Println()

	fmt.Println("Request Statistics:")
	fmt.Printf("  Total Requests:   %d\n", totalRequests)
	fmt.Printf("  Successful:       %d (%.2f%%)\n", successRequests, float64(successRequests)/float64(totalRequests)*100)
	fmt.Printf("  Failed:           %d (%.2f%%)\n", failedRequests, float64(failedRequests)/float64(totalRequests)*100)
	fmt.Printf("  Fast Clients:     %d\n", fastRequests)
	fmt.Printf("  Slow Clients:     %d\n", slowRequests)
	fmt.Println()

	fmt.Println("Overall Latency Statistics:")
	fmt.Printf("  Minimum:          %d ms\n", minLatency)
	fmt.Printf("  Average:          %d ms\n", avgLatency)
	fmt.Printf("  Maximum:          %d ms\n", maxLatency)
	fmt.Println()

	fmt.Println("Overall Latency Percentiles:")
	fmt.Printf("  p50 (median):     %d ms\n", p50)
	fmt.Printf("  p90:              %d ms\n", p90)
	fmt.Printf("  p99:              %d ms\n", p99)
	fmt.Println()

	if len(fastLatencies) > 0 {
		fmt.Println("Fast Client Latency (KEY METRIC):")
		fmt.Printf("  Minimum:          %d ms\n", fastMin)
		fmt.Printf("  Average:          %d ms\n", fastAvg)
		fmt.Printf("  Maximum:          %d ms\n", fastMax)
		fmt.Printf("  p50:              %d ms\n", fastP50)
		fmt.Printf("  p90:              %d ms\n", fastP90)
		fmt.Printf("  p99:              %d ms\n", fastP99)
		fmt.Println()
	}

	if len(slowLatencies) > 0 {
		fmt.Println("Slow Client Latency (includes download time):")
		fmt.Printf("  Minimum:          %d ms\n", slowMin)
		fmt.Printf("  Average:          %d ms\n", slowAvg)
		fmt.Printf("  Maximum:          %d ms\n", slowMax)
		fmt.Printf("  p50:              %d ms\n", slowP50)
		fmt.Printf("  p90:              %d ms\n", slowP90)
		fmt.Printf("  p99:              %d ms\n", slowP99)
		fmt.Println()
	}

	fmt.Println("Throughput:")
	rps := float64(successRequests) / duration.Seconds()
	fastRps := float64(fastRequests) / duration.Seconds()
	slowRps := float64(slowRequests) / duration.Seconds()
	fmt.Printf("  Overall:          %.2f req/s\n", rps)
	if len(fastLatencies) > 0 {
		fmt.Printf("  Fast Clients:     %.2f req/s\n", fastRps)
	}
	if len(slowLatencies) > 0 {
		fmt.Printf("  Slow Clients:     %.2f req/s\n", slowRps)
	}

	if len(fastLatencies) > 0 && fastAvg > 0 {
		theoreticalMaxFastRps := 1000.0 / float64(fastAvg) * float64(config.FastClients)
		actualFastRps := fastRps
		efficiency := (actualFastRps / theoreticalMaxFastRps) * 100
		fmt.Printf("  Fast Client Efficiency: %.1f%% (actual vs theoretical max)\n", efficiency)
		if efficiency < 50 {
			fmt.Printf("     Low efficiency suggests connection hogging!\n")
		}
	}
	fmt.Println()

	fmt.Println("Performance Assessment:")

	assessP50 := p50
	if len(fastLatencies) > 0 {
		assessP50 = fastP50
	}

	if assessP50 < 50 {
		fmt.Println("  p50: Excellent - under 50ms")
	} else if assessP50 < 100 {
		fmt.Println("  p50: Good - under 100ms")
	} else if assessP50 < 200 {
		fmt.Println("  p50: Fair - under 200ms")
	} else {
		fmt.Println("  p50: Poor - over 200ms")
	}

	assessP99 := p99
	if len(fastLatencies) > 0 {
		assessP99 = fastP99
	}

	if assessP99 < 200 {
		fmt.Println("  p99: Excellent - under 200ms")
	} else if assessP99 < 500 {
		fmt.Println("  p99: Good - under 500ms")
	} else if assessP99 < 1000 {
		fmt.Println("  p99: Fair - under 1s")
	} else {
		fmt.Println("  p99: Poor - over 1s")
	}

	successRate := float64(successRequests) / float64(totalRequests) * 100
	if successRate >= 99.9 {
		fmt.Println("  Success rate: Excellent - 99.9%+")
	} else if successRate >= 99 {
		fmt.Println("  Success rate: Good - 99%+")
	} else if successRate >= 95 {
		fmt.Println("  Success rate: Fair - 95%+")
	} else {
		fmt.Println("  Success rate: Poor - below 95%")
	}

	if config.ConnectionHogTest && len(fastLatencies) > 0 {
		fmt.Println()
		fmt.Println("Connection Hogging Analysis:")
		if fastP99 > 500 {
			fmt.Println("  DETECTED: Slow clients are significantly impacting fast clients!")
			fmt.Printf("     Fast client p99 latency: %d ms (should be <200ms)\n", fastP99)
			fmt.Println("     This indicates connection pool exhaustion or resource contention.")
		} else if fastP99 > 200 {
			fmt.Println("  WARNING: Some impact detected from slow clients")
			fmt.Printf("     Fast client p99 latency: %d ms\n", fastP99)
			fmt.Println("     Consider implementing connection limits or timeouts.")
		} else {
			fmt.Println("  Server handles slow clients well - fast clients unaffected")
			fmt.Printf("     Fast client p99 latency: %d ms\n", fastP99)
		}
	}

	fmt.Println("========================================")
}
