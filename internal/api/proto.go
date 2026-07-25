package api

type InputType int32

const (
	InputType_IMAGE           InputType = 0
	InputType_AUDIO           InputType = 1
	InputType_TEXT            InputType = 2
	InputType_IMAGE_JPEG      InputType = 0
	InputType_IMAGE_PNG       InputType = 3
	InputType_IMAGE_WEBP      InputType = 4
	InputType_VIDEO_MP4       InputType = 5
	InputType_RAW_BYTES       InputType = 6
	InputType_UNSPECIFIED     InputType = 7
)

func (i InputType) String() string {
	switch i {
	case InputType_IMAGE, InputType_IMAGE_JPEG:
		return "IMAGE"
	case InputType_AUDIO:
		return "AUDIO"
	case InputType_TEXT:
		return "TEXT"
	case InputType_IMAGE_PNG:
		return "INPUT_TYPE_IMAGE_PNG"
	case InputType_IMAGE_WEBP:
		return "INPUT_TYPE_IMAGE_WEBP"
	case InputType_VIDEO_MP4:
		return "INPUT_TYPE_VIDEO_MP4"
	case InputType_RAW_BYTES:
		return "INPUT_TYPE_RAW_BYTES"
	case InputType_UNSPECIFIED:
		return "INPUT_TYPE_UNSPECIFIED"
	default:
		return "UNKNOWN"
	}
}

func (InputType) Enum() *InputType { return nil }

var InputType_value = map[string]int32{
	"IMAGE":                  0,
	"AUDIO":                  1,
	"TEXT":                   2,
	"INPUT_TYPE_IMAGE_JPEG":  0,
	"INPUT_TYPE_IMAGE_PNG":   3,
	"INPUT_TYPE_IMAGE_WEBP":  4,
	"INPUT_TYPE_VIDEO_MP4":   5,
	"INPUT_TYPE_RAW_BYTES":   6,
	"INPUT_TYPE_UNSPECIFIED": 7,
}

type PredictStatus int32

const (
	PredictStatus_PREDICT_STATUS_OK              PredictStatus = 0
	PredictStatus_PREDICT_STATUS_ERROR           PredictStatus = 1
	PredictStatus_PREDICT_STATUS_MODEL_NOT_FOUND PredictStatus = 2
	PredictStatus_PREDICT_STATUS_TIMEOUT         PredictStatus = 3
	PredictStatus_PREDICT_STATUS_RATE_LIMITED    PredictStatus = 4
	PredictStatus_PREDICT_STATUS_UNSPECIFIED     PredictStatus = 5
)

func (PredictStatus) Enum() *PredictStatus { return nil }

func (s PredictStatus) String() string {
	switch s {
	case PredictStatus_PREDICT_STATUS_OK:
		return "PREDICT_STATUS_OK"
	case PredictStatus_PREDICT_STATUS_ERROR:
		return "PREDICT_STATUS_ERROR"
	case PredictStatus_PREDICT_STATUS_MODEL_NOT_FOUND:
		return "PREDICT_STATUS_MODEL_NOT_FOUND"
	case PredictStatus_PREDICT_STATUS_TIMEOUT:
		return "PREDICT_STATUS_TIMEOUT"
	case PredictStatus_PREDICT_STATUS_RATE_LIMITED:
		return "PREDICT_STATUS_RATE_LIMITED"
	case PredictStatus_PREDICT_STATUS_UNSPECIFIED:
		return "PREDICT_STATUS_UNSPECIFIED"
	default:
		return "UNKNOWN"
	}
}

type ProtoPrediction struct {
	Label      string            `protobuf:"bytes,1,opt,name=label,proto3" json:"label,omitempty"`
	Confidence float32           `protobuf:"fixed32,2,opt,name=confidence,proto3" json:"confidence,omitempty"`
	Metadata   map[string]string `protobuf:"bytes,3,rep,name=metadata,proto3" json:"metadata,omitempty" protobuf_key:"bytes,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
}

type PredictRequest struct {
	RequestId  string            `protobuf:"bytes,1,opt,name=request_id,json=requestId,proto3" json:"request_id,omitempty"`
	ModelId    string            `protobuf:"bytes,2,opt,name=model_id,json=modelId,proto3" json:"model_id,omitempty"`
	Version    string            `protobuf:"bytes,3,opt,name=version,proto3" json:"version,omitempty"`
	Data       []byte            `protobuf:"bytes,4,opt,name=data,proto3" json:"data,omitempty"`
	InputType  InputType         `protobuf:"varint,5,opt,name=input_type,json=inputType,proto3,enum=mlserving.InputType" json:"input_type,omitempty"`
	Parameters map[string]string `protobuf:"bytes,6,rep,name=parameters,proto3" json:"parameters,omitempty" protobuf_key:"bytes,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
}

type PredictResponse struct {
	RequestId    string             `protobuf:"bytes,1,opt,name=request_id,json=requestId,proto3" json:"request_id,omitempty"`
	ModelId      string             `protobuf:"bytes,2,opt,name=model_id,json=modelId,proto3" json:"model_id,omitempty"`
	ModelVersion string             `protobuf:"bytes,3,opt,name=model_version,json=modelVersion,proto3" json:"model_version,omitempty"`
	Status       PredictStatus      `protobuf:"varint,4,opt,name=status,proto3,enum=mlserving.PredictStatus" json:"status,omitempty"`
	Predictions  []*ProtoPrediction `protobuf:"bytes,5,rep,name=predictions,proto3" json:"predictions,omitempty"`
	LatencyMs    int64              `protobuf:"varint,6,opt,name=latency_ms,json=latencyMs,proto3" json:"latency_ms,omitempty"`
	TraceId      string             `protobuf:"bytes,7,opt,name=trace_id,json=traceId,proto3" json:"trace_id,omitempty"`
	ErrorMessage string             `protobuf:"bytes,8,opt,name=error_message,json=errorMessage,proto3" json:"error_message,omitempty"`
}

type PredictTaskResponse struct {
	TaskId string `protobuf:"bytes,1,opt,name=task_id,json=taskId,proto3" json:"task_id,omitempty"`
	Status string `protobuf:"bytes,2,opt,name=status,proto3" json:"status,omitempty"`
}

type GetResultRequest struct {
	TaskId string `protobuf:"bytes,1,opt,name=task_id,json=taskId,proto3" json:"task_id,omitempty"`
}

type GetModelInfoRequest struct {
	ModelId string `protobuf:"bytes,1,opt,name=model_id,json=modelId,proto3" json:"model_id,omitempty"`
}

type ModelInfoResponse struct {
	ModelId           string   `protobuf:"bytes,1,opt,name=model_id,json=modelId,proto3" json:"model_id,omitempty"`
	CurrentVersion    string   `protobuf:"bytes,2,opt,name=current_version,json=currentVersion,proto3" json:"current_version,omitempty"`
	AvailableVersions []string `protobuf:"bytes,3,rep,name=available_versions,json=availableVersions,proto3" json:"available_versions,omitempty"`
	TotalRequests     int64    `protobuf:"varint,4,opt,name=total_requests,json=totalRequests,proto3" json:"total_requests,omitempty"`
	AvgLatencyMs      float64  `protobuf:"fixed64,5,opt,name=avg_latency_ms,json=avgLatencyMs,proto3" json:"avg_latency_ms,omitempty"`
	ErrorRate         float64  `protobuf:"fixed64,6,opt,name=error_rate,json=errorRate,proto3" json:"error_rate,omitempty"`
}

type HealthCheckRequest struct{}

type HealthCheckResponse struct {
	Ready      bool              `protobuf:"varint,1,opt,name=ready,proto3" json:"ready,omitempty"`
	Live       bool              `protobuf:"varint,2,opt,name=live,proto3" json:"live,omitempty"`
	Components map[string]string `protobuf:"bytes,3,rep,name=components,proto3" json:"components,omitempty" protobuf_key:"bytes,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
}
