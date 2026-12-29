package claudesignature

import (
	"encoding/base64"
	"encoding/binary"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"google.golang.org/protobuf/encoding/protowire"
)

// V2Freshness carries one comparison for a completed response. When a response
// has multiple V2 signatures, it represents the least favorable comparison.
type V2Freshness struct {
	Binding
	RequestID      string `json:"request_id"`
	RequestedModel string `json:"requested_model"`
	SignatureModel string `json:"signature_model"`
	SignedAtMS     int64  `json:"signed_at_ms"`
	ReceivedAtMS   int64  `json:"received_at_ms"`
}

type v2FreshnessObservation struct {
	requestedModel string
	jsonReceipt    int64
	blockReceipts  map[int]int64
	evidence       *V2Freshness
}

func newV2FreshnessObservation(requestedModel string) *v2FreshnessObservation {
	if len(requestedModel) > 255 || !utf8.ValidString(requestedModel) {
		requestedModel = ""
	}
	return &v2FreshnessObservation{requestedModel: requestedModel}
}

// NoteStreamReceipt stamps a block before any downstream writes or reply plugin buffering.
func (o *Observation) NoteStreamReceipt(response *dto.ClaudeResponse) {
	if o == nil || o.freshness == nil || response.Type != "content_block_stop" || response.Index == nil || *response.Index < 0 {
		return
	}
	if o.freshness.blockReceipts == nil {
		o.freshness.blockReceipts = make(map[int]int64)
	}
	o.freshness.blockReceipts[*response.Index] = time.Now().UnixMilli()
}

// NoteJSONReceipt stamps the complete upstream body before decoding or forwarding it.
func (o *Observation) NoteJSONReceipt() {
	if o != nil && o.freshness != nil {
		o.freshness.jsonReceipt = time.Now().UnixMilli()
	}
}

func (o *Observation) takeBlockReceipt(index int) int64 {
	if o.freshness == nil {
		return 0
	}
	receivedAt := o.freshness.blockReceipts[index]
	delete(o.freshness.blockReceipts, index)
	return receivedAt
}

func (o *Observation) observeV2Freshness(value string, receivedAt int64) {
	if o.freshness == nil || receivedAt <= 0 || value == "" {
		return
	}
	if previous := o.freshness.evidence; previous != nil && previous.deviation() == math.MaxInt64 {
		return
	}
	model, signedAt, isV2 := v2Metadata(value[:min(len(value), MaxSignatureBytes)])
	if !isV2 {
		return
	}
	evidence := V2Freshness{
		Binding: o.binding, RequestID: o.requestID, RequestedModel: o.freshness.requestedModel,
		SignatureModel: model, SignedAtMS: signedAt, ReceivedAtMS: receivedAt,
	}
	if previous := o.freshness.evidence; previous == nil || evidence.deviation() > previous.deviation() {
		o.freshness.evidence = &evidence
	}
}

func (e V2Freshness) deviation() int64 {
	if e.SignedAtMS == 0 || e.SignatureModel == "" || e.SignatureModel != e.RequestedModel {
		return math.MaxInt64
	}
	return max(e.ReceivedAtMS-e.SignedAtMS, e.SignedAtMS-e.ReceivedAtMS)
}

// v2Metadata reads the visible serialization metadata in the V2 envelope.
// The remaining serialized fields are skipped by their wire lengths.
func v2Metadata(value string) (model string, signedAtMS int64, isV2 bool) {
	encoding := base64.StdEncoding
	if strings.ContainsAny(value, "-_") {
		encoding = base64.URLEncoding
	}
	if !strings.HasSuffix(value, "=") {
		encoding = encoding.WithPadding(base64.NoPadding)
	}
	data, decodeErr := encoding.DecodeString(value)
	versionType, versionBytes := wireField(data, 1)
	version, n := protowire.ConsumeVarint(versionBytes)
	if versionType != protowire.VarintType || n < 0 || version != 2 {
		return "", 0, false
	}
	if decodeErr != nil {
		return "", 0, true
	}
	envelope := bytesField(data, 2)
	metadata := bytesField(envelope, 1)
	modelBytes := bytesField(metadata, 6)
	if len(modelBytes) <= 255 && utf8.Valid(modelBytes) {
		model = string(modelBytes)
	}
	if seconds := wireSeconds(metadata); seconds > 0 && seconds <= math.MaxInt64/1000 {
		signedAtMS = int64(seconds) * 1000
	}
	return model, signedAtMS, true
}

func bytesField(data []byte, number protowire.Number) []byte {
	kind, field := wireField(data, number)
	if kind != protowire.BytesType {
		return nil
	}
	value, _ := protowire.ConsumeBytes(field)
	return value
}

func wireSeconds(metadata []byte) uint64 {
	kind, field := wireField(metadata, 21)
	switch kind {
	case protowire.VarintType:
		value, _ := protowire.ConsumeVarint(field)
		return value
	case protowire.Fixed32Type:
		return uint64(binary.LittleEndian.Uint32(field))
	case protowire.Fixed64Type:
		return binary.LittleEndian.Uint64(field)
	case protowire.BytesType:
		value, _ := protowire.ConsumeBytes(field)
		switch len(value) {
		case 4:
			return uint64(binary.LittleEndian.Uint32(value))
		case 8:
			return binary.LittleEndian.Uint64(value)
		}
	}
	return 0
}

func wireField(data []byte, wanted protowire.Number) (protowire.Type, []byte) {
	for len(data) > 0 {
		number, kind, tagLen := protowire.ConsumeTag(data)
		if tagLen < 0 || kind == protowire.StartGroupType || kind == protowire.EndGroupType {
			break
		}
		data = data[tagLen:]
		fieldLen := protowire.ConsumeFieldValue(number, kind, data)
		if fieldLen < 0 {
			break
		}
		if number == wanted {
			return kind, data[:fieldLen]
		}
		data = data[fieldLen:]
	}
	return -1, nil
}
