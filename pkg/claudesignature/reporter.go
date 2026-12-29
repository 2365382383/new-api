package claudesignature

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/google/uuid"
)

const (
	queueEvents = 4096
	queueBytes  = 16 << 20
	batchBytes  = 512 << 10
	batchEvents = 128
	spoolBytes  = 64 << 20
	spoolFiles  = 1024
)

type Batch struct {
	ID          string        `json:"id"`
	Signatures  []Signature   `json:"signatures"`
	Counts      []Counts      `json:"counts"`
	V2Freshness []V2Freshness `json:"v2_freshness,omitempty"`
}

type Reporter struct {
	url, key, dir  string
	client         *http.Client
	queue          chan event
	queuedBytes    atomic.Int64
	gapMu          sync.Mutex
	gaps           map[Binding]Counts
	stop           chan struct{}
	done           chan struct{}
	lastSpoolError time.Time
}

var defaultReporter atomic.Pointer[Reporter]

// Start reads the monitoring delivery settings once, before the HTTP server starts.
func Start() error {
	endpoint := strings.TrimSpace(os.Getenv("CLAUDE_SIGNATURE_INGEST_URL"))
	if endpoint == "" {
		return nil
	}
	target, err := url.Parse(endpoint)
	key := os.Getenv("CLAUDE_SIGNATURE_INGEST_KEY")
	dir := strings.TrimSpace(os.Getenv("CLAUDE_SIGNATURE_SPOOL_DIR"))
	if err != nil || target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") || target.User != nil || key == "" || dir == "" {
		return errors.New("invalid Claude signature reporter configuration")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("open Claude signature spool: %w", err)
	}
	reporter := &Reporter{
		url: endpoint, key: key, dir: dir, queue: make(chan event, queueEvents),
		gaps: make(map[Binding]Counts), stop: make(chan struct{}), done: make(chan struct{}),
		client: &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
	defaultReporter.Store(reporter)
	go reporter.run()
	return nil
}

func Available() bool { return defaultReporter.Load() != nil }

func Shutdown(ctx context.Context) {
	reporter := defaultReporter.Swap(nil)
	if reporter == nil {
		return
	}
	close(reporter.stop)
	select {
	case <-reporter.done:
	case <-ctx.Done():
	}
}

func (e event) size() int64 {
	if e.signature == nil {
		if e.freshness != nil {
			return int64(len(e.freshness.RequestID) + len(e.freshness.RequestedModel) + len(e.freshness.SignatureModel) + 32)
		}
		return 0
	}
	return int64(len(e.signature.Value) + len(e.signature.Model) + len(e.signature.RequestID))
}

func (r *Reporter) enqueue(e event) {
	size := e.size()
	if r.queuedBytes.Add(size) <= queueBytes {
		select {
		case r.queue <- e:
			return
		default:
		}
	}
	r.queuedBytes.Add(-size)
	if e.signature != nil {
		r.recordGap(e.signature.Binding, 1, 0)
	} else {
		r.recordGap(e.counts.Binding, 0, 1)
	}
}

func (r *Reporter) recordGap(binding Binding, signatures, responses int64) {
	r.gapMu.Lock()
	value := r.gaps[binding]
	value.Binding = binding
	value.SignatureGap += signatures
	value.ResponseGap += responses
	r.gaps[binding] = value
	r.gapMu.Unlock()
}

func (r *Reporter) takeBatch() Batch {
	r.gapMu.Lock()
	if len(r.queue) == 0 && len(r.gaps) == 0 {
		r.gapMu.Unlock()
		return Batch{}
	}
	counts := r.gaps
	r.gaps = make(map[Binding]Counts)
	r.gapMu.Unlock()
	batch := Batch{ID: uuid.NewString()}
	var size int64
	for range batchEvents {
		select {
		case next := <-r.queue:
			eventSize := next.size()
			r.queuedBytes.Add(-eventSize)
			size += eventSize
			if next.signature != nil {
				batch.Signatures = append(batch.Signatures, *next.signature)
			} else {
				key := next.counts.Binding
				result := counts[key]
				result.Binding = key
				result.Signed += next.counts.Signed
				result.Unsigned += next.counts.Unsigned
				result.Interrupted += next.counts.Interrupted
				counts[key] = result
				if next.freshness != nil {
					batch.V2Freshness = append(batch.V2Freshness, *next.freshness)
				}
			}
		default:
			size = batchBytes
		}
		if size >= batchBytes {
			break
		}
	}
	for _, result := range counts {
		batch.Counts = append(batch.Counts, result)
	}
	return batch
}

func (r *Reporter) run() {
	defer close(r.done)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var retryAt time.Time
	var failures int
	for {
		select {
		case <-r.stop:
			for len(r.queue) != 0 {
				r.stage(r.takeBatch())
			}
			r.stage(r.takeBatch())
			return
		case <-ticker.C:
			for range 4 {
				if !r.stage(r.takeBatch()) || len(r.queue) == 0 {
					break
				}
			}
			if time.Now().Before(retryAt) {
				continue
			}
			if err := r.deliver(); err != nil {
				failures++
				if failures == 1 || failures%12 == 0 {
					common.SysError(fmt.Sprintf("Claude signature delivery: %v", err))
				}
				retryAt = time.Now().Add(time.Second << min(failures-1, 4))
			} else {
				failures = 0
			}
		}
	}
}

func (r *Reporter) stage(batch Batch) bool {
	if len(batch.Signatures)+len(batch.Counts) == 0 {
		return true
	}
	if err := r.persist(batch); err != nil {
		if time.Since(r.lastSpoolError) >= time.Minute {
			common.SysError(fmt.Sprintf("Claude signature spool: %v", err))
			r.lastSpoolError = time.Now()
		}
		for _, value := range batch.Signatures {
			r.recordGap(value.Binding, 1, 0)
		}
		for _, value := range batch.Counts {
			r.recordGap(value.Binding, value.SignatureGap, value.ResponseGap+value.Signed+value.Unsigned+value.Interrupted)
		}
		return false
	}
	return true
}

func (r *Reporter) persist(batch Batch) error {
	data, err := common.Marshal(batch)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return err
	}
	var size int64
	var files int
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		info, err := entry.Info()
		if err == nil {
			size += info.Size()
			files++
		}
	}
	if files >= spoolFiles || size+int64(len(data)) > spoolBytes {
		return errors.New("Claude signature spool is full")
	}
	file := filepath.Join(r.dir, fmt.Sprintf("%020d-%s.json", time.Now().UnixNano(), batch.ID))
	if err := os.WriteFile(file+".tmp", data, 0600); err != nil {
		_ = os.Remove(file + ".tmp")
		return err
	}
	if err := os.Rename(file+".tmp", file); err != nil {
		_ = os.Remove(file + ".tmp")
		return err
	}
	return nil
}

func (r *Reporter) deliver() error {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return err
	}
	var sent int
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		file := filepath.Join(r.dir, entry.Name())
		data, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		request, err := http.NewRequest(http.MethodPost, r.url, bytes.NewReader(data))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+r.key)
		response, err := r.client.Do(request)
		if err != nil {
			return err
		}
		response.Body.Close()
		if response.StatusCode != http.StatusNoContent {
			return fmt.Errorf("Tools ingest returned HTTP %d", response.StatusCode)
		}
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
		sent++
		if sent >= 8 {
			break
		}
	}
	return nil
}
