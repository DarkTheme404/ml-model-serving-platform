package ml

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type TensorFlowClient struct {
	conn   *grpc.ClientConn
	logger *zap.Logger
	addr   string
}

func NewTensorFlowClient(addr string, logger *zap.Logger) (*TensorFlowClient, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(100*1024*1024),
			grpc.MaxCallSendMsgSize(100*1024*1024),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("dial tf serving: %w", err)
	}

	return &TensorFlowClient{
		conn:   conn,
		logger: logger,
		addr:   addr,
	}, nil
}

type TFModelRequest struct {
	ModelName    string
	ModelVersion int64
	Inputs       map[string][]float32
}

type TFModelResponse struct {
	Outputs   map[string][]float32
	ModelName string
	Version   int64
}

// Predict — вызов tensorflow.serving.PredictionService/Predict через gRPC.
// Запрос/ответ сериализуются в protobuf wire format вручную (без генерации).
func (c *TensorFlowClient) Predict(ctx context.Context, req *TFModelRequest) (*TFModelResponse, error) {
	if len(req.Inputs) == 0 {
		return nil, fmt.Errorf("empty inputs")
	}

	c.logger.Debug("tf serving predict",
		zap.String("model", req.ModelName),
		zap.Int("input_tensors", len(req.Inputs)),
	)

	rawReq := buildTFPredictRequest(req)

	var rawResp []byte
	err := c.conn.Invoke(ctx, "/tensorflow.serving.PredictionService/Predict", rawReq, &rawResp)
	if err != nil {
		return nil, fmt.Errorf("tf predict rpc: %w", err)
	}

	resp, err := parseTFPredictResponse(rawResp)
	if err != nil {
		return nil, fmt.Errorf("parse tf response: %w", err)
	}

	resp.ModelName = req.ModelName
	resp.Version = req.ModelVersion

	return resp, nil
}

func (c *TensorFlowClient) HealthCheck(ctx context.Context) error {
	_, err := c.conn.Invoke(ctx, "/tensorflow.serving.ModelService/GetModelStatus", []byte{}, &[]byte{})
	if err != nil {
		return fmt.Errorf("tf health check: %w", err)
	}
	return nil
}

func (c *TensorFlowClient) Close() error {
	return c.conn.Close()
}

func (c *TensorFlowClient) Address() string {
	return c.addr
}

// buildTFPredictRequest — ручная сериализация PredictRequest в protobuf wire format.
// Структура TF Serving protobuf:
//
//	message PredictRequest {
//	  ModelSpec model_spec = 1;
//	  map<string, TensorProto> inputs = 2;
//	}
//
// Каждое поле кодируется как varint tag + length-delimited data.
func buildTFPredictRequest(req *TFModelRequest) []byte {
	var buf []byte

	// ModelSpec (field 1, wire type 2 = length-delimited)
	modelSpec := encodeString(req.ModelName)
	buf = appendVarintField(buf, 1, modelSpec)

	// Inputs (field 2, wire type 2) — map entries кодируются как
	// NestedStringTensorProto: key(field 1) + value(TensorProto, field 2).
	for name, data := range req.Inputs {
		tensorProto := encodeFloatTensor(data)
		namedInput := append(encodeString(name), tensorProto...)
		buf = appendVarintField(buf, 2, namedInput)
	}

	return buf
}

// parseTFPredictResponse — десериализация ответа TF Serving.
// Парсим поля вручную: outputs (field 2) содержат именованные тензоры.
func parseTFPredictResponse(data []byte) (*TFModelResponse, error) {
	if len(data) == 0 {
		return &TFModelResponse{}, nil
	}

	resp := &TFModelResponse{
		Outputs: make(map[string][]float32),
	}

	pos := 0
	for pos < len(data) {
		if pos+2 > len(data) {
			break
		}

		fieldNum := data[pos] >> 3
		wireType := data[pos] & 0x07
		pos++

		if wireType == 2 {
			length, n := decodeVarint(data[pos:])
			pos += n
			if pos+int(length) > len(data) {
				break
			}
			fieldData := data[pos : pos+int(length)]
			pos += int(length)

			// Outputs — field 2 содержит NamedTensorProto.
			if fieldNum == 2 {
				name, tensorData, ok := parseNamedTensor(fieldData)
				if ok {
					resp.Outputs[name] = tensorData
				}
			}
		} else if wireType == 0 {
			// Varint field (int64/enum) — просто пропускаем.
			_, n := decodeVarint(data[pos:])
			pos += n
		} else {
			break
		}
	}

	return resp, nil
}

func encodeString(s string) []byte {
	b := []byte(s)
	varint := encodeVarint(uint64(len(b)))
	return append(varint, b...)
}

// encodeFloatTensor — кодирование тензора float32 в TensorProto protobuf:
//
//	TensorProto {
//	  DataType dtype = 1;        // DT_FLOAT = 1
//	  TensorShapeProto shape = 2;
//	  bytes tensor_content = 4;  // raw float32 little-endian
//	}
func encodeFloatTensor(data []float32) []byte {
	var buf []byte

	// dtype = DT_FLOAT (field 1, value 1)
	buf = appendVarintField(buf, 1, encodeVarint(1))

	// tensor_shape (field 2) — one dimension.
	shapeBuf := encodeVarint(uint64(len(data)))
	buf = appendVarintField(buf, 2, shapeBuf)

	// tensor_content (field 4) — raw float32 little-endian bytes.
	content := make([]byte, len(data)*4)
	for i, f := range data {
		binary.LittleEndian.PutUint32(content[i*4:], math.Float32bits(f))
	}
	buf = appendVarintField(buf, 4, content)

	return buf
}

func appendVarintField(buf []byte, fieldNum uint64, data []byte) []byte {
	tag := (fieldNum << 3) | 2
	varint := encodeVarint(tag)
	return append(append(buf, varint...), data...)
}

// encodeVarint — кодирование varint (protobuf base-128).
func encodeVarint(v uint64) []byte {
	var buf []byte
	for v >= 0x80 {
		buf = append(buf, byte(v)|0x80)
		v >>= 7
	}
	buf = append(buf, byte(v))
	return buf
}

// decodeVarint — декодирование varint из protobuf wire format.
func decodeVarint(data []byte) (uint64, int) {
	var val uint64
	var shift uint
	for i, b := range data {
		val |= uint64(b&0x7F) << shift
		if b < 0x80 {
			return val, i + 1
		}
		shift += 7
	}
	return val, len(data)
}

// parseNamedTensor — парсинг NamedTensorProto из protobuf:
//
//	field 1: string name
//	field 2: TensorProto tensor
func parseNamedTensor(data []byte) (string, []float32, bool) {
	pos := 0
	if pos >= len(data) {
		return "", nil, false
	}

	tag1 := data[pos] >> 3
	wt1 := data[pos] & 0x07
	pos++

	if tag1 != 1 || wt1 != 2 {
		return "", nil, false
	}

	nameLen, n := decodeVarint(data[pos:])
	pos += n
	if pos+int(nameLen) > len(data) {
		return "", nil, false
	}
	name := string(data[pos : pos+int(nameLen)])
	pos += int(nameLen)

	if pos >= len(data) {
		return name, nil, true
	}

	tag2 := data[pos] >> 3
	wt2 := data[pos] & 0x07
	pos++

	if tag2 != 2 || wt2 != 2 {
		return name, nil, true
	}

	tensorLen, n := decodeVarint(data[pos:])
	pos += n
	_ = tensorLen

	// Декодируем float32 из tensor_content.
	floats := make([]float32, 0)
	for pos+4 <= len(data) {
		bits := binary.LittleEndian.Uint32(data[pos:])
		floats = append(floats, math.Float32frombits(bits))
		pos += 4
	}

	return name, floats, true
}
