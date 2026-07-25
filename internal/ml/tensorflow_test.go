package ml

import (
	"context"
	"encoding/binary"
	"math"
	"testing"
)

func TestEncodeVarint(t *testing.T) {
	tests := []struct {
		input    uint64
		expected []byte
	}{
		{0, []byte{0}},
		{1, []byte{1}},
		{127, []byte{127}},
		{128, []byte{0x80, 0x01}},
		{300, []byte{0xAC, 0x02}},
	}

	for _, tt := range tests {
		result := encodeVarint(tt.input)
		if len(result) != len(tt.expected) {
			t.Errorf("encodeVarint(%d): got len %d, want %d", tt.input, len(result), len(tt.expected))
			continue
		}
		for i := range result {
			if result[i] != tt.expected[i] {
				t.Errorf("encodeVarint(%d): byte[%d] = %d, want %d", tt.input, i, result[i], tt.expected[i])
			}
		}
	}
}

func TestDecodeVarint(t *testing.T) {
	tests := []struct {
		input    []byte
		expected uint64
	}{
		{[]byte{0}, 0},
		{[]byte{1}, 1},
		{[]byte{127}, 127},
		{[]byte{0x80, 0x01}, 128},
		{[]byte{0xAC, 0x02}, 300},
	}

	for _, tt := range tests {
		val, n := decodeVarint(tt.input)
		if val != tt.expected {
			t.Errorf("decodeVarint(%v): got %d, want %d", tt.input, val, tt.expected)
		}
		if n != len(tt.input) {
			t.Errorf("decodeVarint(%v): consumed %d bytes, want %d", tt.input, n, len(tt.input))
		}
	}
}

func TestEncodeString(t *testing.T) {
	result := encodeString("hello")
	// Length prefix (varint 5) + "hello"
	if len(result) != 6 {
		t.Fatalf("encodeString: got len %d, want 6", len(result))
	}
	if result[0] != 5 {
		t.Errorf("length prefix: got %d, want 5", result[0])
	}
	if string(result[1:]) != "hello" {
		t.Errorf("content: got %q, want %q", string(result[1:]), "hello")
	}
}

func TestEncodeFloatTensor(t *testing.T) {
	data := []float32{1.0, 2.0, 3.0}
	result := encodeFloatTensor(data)

	// Should have dtype, shape, and content fields
	if len(result) == 0 {
		t.Fatal("encodeFloatTensor returned empty result")
	}

	// Verify the encoded floats can be recovered from tensor_content
	// Parse through the protobuf encoding to find the content
	pos := 0
	for pos < len(result) {
		if pos+2 > len(result) {
			break
		}
		fieldNum := result[pos] >> 3
		wt := result[pos] & 0x07
		pos++

		if wt == 2 {
			length, n := decodeVarint(result[pos:])
			pos += n
			fieldData := result[pos : pos+int(length)]
			pos += int(length)

			if fieldNum == 4 {
				// tensor_content - decode floats
				floats := make([]float32, len(fieldData)/4)
				for i := range floats {
					bits := binary.LittleEndian.Uint32(fieldData[i*4:])
					floats[i] = math.Float32frombits(bits)
				}
				if len(floats) != 3 {
					t.Errorf("expected 3 floats, got %d", len(floats))
				}
				for i, expected := range []float32{1.0, 2.0, 3.0} {
					if floats[i] != expected {
						t.Errorf("float[%d] = %f, want %f", i, floats[i], expected)
					}
				}
				return
			}
		} else if wt == 0 {
			_, n := decodeVarint(result[pos:])
			pos += n
		}
	}
}

func TestEncodeVarintField(t *testing.T) {
	data := encodeString("test")
	result := appendVarintField(nil, 1, data)

	// Should be tag (field 1, wire type 2 = 0x0A) + length + data
	if len(result) < 2 {
		t.Fatal("appendVarintField result too short")
	}
	if result[0] != 0x0A {
		t.Errorf("tag: got 0x%02x, want 0x0A", result[0])
	}
}

func TestBuildTFPredictRequest(t *testing.T) {
	req := &TFModelRequest{
		ModelName: "resnet50",
		Inputs: map[string][]float32{
			"input_1": {1.0, 2.0, 3.0},
		},
	}

	result := buildTFPredictRequest(req)
	if len(result) == 0 {
		t.Fatal("buildTFPredictRequest returned empty result")
	}
}

func TestParseTFPredictResponse(t *testing.T) {
	// Empty response
	resp, err := parseTFPredictResponse(nil)
	if err != nil {
		t.Fatalf("parseTFPredictResponse(nil): %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
	if len(resp.Outputs) != 0 {
		t.Errorf("expected empty outputs, got %d", len(resp.Outputs))
	}
}

func TestNewTensorFlowClient(t *testing.T) {
	// Creating a client to a non-existent server should succeed
	// (connection is lazy)
	client, err := NewTensorFlowClient("localhost:8500", nil)
	if err != nil {
		t.Fatalf("NewTensorFlowClient: %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil client")
	}
	if client.Address() != "localhost:8500" {
		t.Errorf("Address() = %q, want %q", client.Address(), "localhost:8500")
	}
	_ = client.Close()
}

func TestPredictEmptyInputs(t *testing.T) {
	client, _ := NewTensorFlowClient("localhost:8500", nil)
	defer client.Close()

	ctx := context.Background()
	req := &TFModelRequest{
		ModelName: "test",
		Inputs:    map[string][]float32{},
	}

	_, err := client.Predict(ctx, req)
	if err == nil {
		t.Fatal("expected error for empty inputs")
	}
}
