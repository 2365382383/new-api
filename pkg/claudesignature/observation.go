// Package claudesignature observes native Claude responses and sends samples to Tools.
package claudesignature

import (
	"strings"
	"time"

	"github.com/QuantumNous/new-api/relaykit/dto"
)

const MaxSignatureBytes = 256 << 10

type Binding struct {
	ID        int64 `json:"binding_id"`
	ChannelID int   `json:"channel_id"`
	Version   int64 `json:"version"`
}

type Signature struct {
	Binding
	RequestID  string `json:"request_id"`
	Block      int    `json:"block"`
	Model      string `json:"model"`
	ObservedAt int64  `json:"observed_at"`
	Value      string `json:"value"`
}

type Counts struct {
	Binding
	Signed       int64 `json:"signed"`
	Unsigned     int64 `json:"unsigned"`
	Interrupted  int64 `json:"interrupted"`
	SignatureGap int64 `json:"signature_gap"`
	ResponseGap  int64 `json:"response_gap"`
}

type event struct {
	signature *Signature
	counts    Counts
}

type signatureBlock struct {
	value     strings.Builder
	oversized bool
}

// Observation belongs to one channel attempt. Completed blocks can be sent
// before a response finishes. Only the final attempt reports response counts.
type Observation struct {
	reporter     *Reporter
	binding      Binding
	requestID    string
	model        string
	blocks       map[int]*signatureBlock
	hasSignature bool
	delivered    bool
	stream       bool
}

func Observe(binding Binding, requestID, model string) *Observation {
	reporter := defaultReporter.Load()
	if reporter == nil || binding.ID <= 0 || requestID == "" {
		return nil
	}
	return &Observation{reporter: reporter, binding: binding, requestID: requestID, model: model}
}

// ObserveStreamEvent runs after the native event was successfully forwarded.
func (o *Observation) ObserveStreamEvent(response *dto.ClaudeResponse) {
	if o == nil {
		return
	}
	o.stream = true
	if response.Type == "message_stop" {
		o.delivered = true
		return
	}
	if response.Type == "message_start" && response.Message != nil && response.Message.Model != "" {
		o.model = response.Message.Model
	}
	if response.Index == nil || *response.Index < 0 {
		return
	}
	index := *response.Index
	switch response.Type {
	case "content_block_start":
		if response.ContentBlock != nil && response.ContentBlock.Type == "thinking" {
			o.appendSignature(index, response.ContentBlock.Signature)
		}
	case "content_block_delta":
		if response.Delta != nil && response.Delta.Type == "signature_delta" {
			o.appendSignature(index, response.Delta.Signature)
		}
	case "content_block_stop":
		if block := o.blocks[index]; block != nil {
			delete(o.blocks, index)
			if !block.oversized {
				o.submitSignature(index, block.value.String())
			}
		}
	}
}

func (o *Observation) appendSignature(index int, fragment string) {
	if fragment == "" {
		return
	}
	o.hasSignature = true
	if o.blocks == nil {
		o.blocks = make(map[int]*signatureBlock)
	}
	block := o.blocks[index]
	if block == nil {
		// The protocol normally has one open block. Bound retained partials.
		if len(o.blocks) >= 16 {
			o.reporter.recordGap(o.binding, 1, 0)
			return
		}
		block = &signatureBlock{}
		o.blocks[index] = block
	}
	if block.oversized {
		return
	}
	if len(fragment) > MaxSignatureBytes-block.value.Len() {
		block.oversized = true
		block.value.Reset()
		o.reporter.recordGap(o.binding, 1, 0)
		return
	}
	block.value.WriteString(fragment)
}

func (o *Observation) ObserveJSON(response *dto.ClaudeResponse) {
	if o == nil || response.Type != "message" {
		return
	}
	o.delivered = true
	if response.Model != "" {
		o.model = response.Model
	}
	for index, block := range response.Content {
		if block.Type == "thinking" && block.Signature != "" {
			o.hasSignature = true
			o.submitSignature(index, block.Signature)
		}
	}
}

func (o *Observation) submitSignature(index int, value string) {
	if value == "" {
		return
	}
	if len(value) > MaxSignatureBytes {
		o.reporter.recordGap(o.binding, 1, 0)
		return
	}
	o.reporter.enqueue(event{signature: &Signature{
		Binding: o.binding, RequestID: o.requestID, Block: index, Model: o.model[:min(len(o.model), 192)],
		ObservedAt: time.Now().UnixMilli(), Value: value,
	}})
}

func (o *Observation) Finish(success bool, streamCompleted bool) {
	if o == nil {
		return
	}
	counts := Counts{Binding: o.binding}
	switch {
	case !success || !o.delivered || (o.stream && !streamCompleted):
		counts.Interrupted = 1
	case o.hasSignature:
		counts.Signed = 1
	default:
		counts.Unsigned = 1
	}
	o.reporter.enqueue(event{counts: counts})
}
