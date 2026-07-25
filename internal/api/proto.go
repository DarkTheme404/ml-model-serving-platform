package api

type InputType int32

const (
	InputType_IMAGE InputType = 0
	InputType_AUDIO InputType = 1
	InputType_TEXT  InputType = 2
)

func (i InputType) String() string {
	switch i {
	case InputType_IMAGE:
		return "IMAGE"
	case InputType_AUDIO:
		return "AUDIO"
	case InputType_TEXT:
		return "TEXT"
	default:
		return "UNKNOWN"
	}
}

func (InputType) Enum() *InputType { return nil }

type PredictStatus int32

const (
	PredictStatus_PREDICT_STATUS_OK                PredictStatus = 0
	PredictStatus_PREDICT_STATUS_ERROR             PredictStatus = 1
	PredictStatus_PREDICT_STATUS_MODEL_NOT_FOUND   PredictStatus = 2
	PredictStatus_PREDICT_STATUS_TIMEOUT           PredictStatus = 3
	PredictStatus_PREDICT_STATUS_RATE_LIMITED      PredictStatus = 4
)

func (PredictStatus) Enum() *PredictStatus { return nil }

type ProtoPrediction struct {
	Label      string            `protobuf:"bytes,1,opt,name=label,proto3" json:"label,omitempty"`
	Confidence float32           `protobuf:"fixed32,2,opt,name=confidence,proto3" json:"confidence,omitempty"`
	Metadata   map[string]string `protobuf:"bytes,3,rep,name=metadata,proto3" json:"metadata,omitempty" protobuf_key:"bytes,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
}

type PredictRequest struct {
	RequestId string   `protobuf:"bytes,1,opt,name=request_id,json=requestId,proto3" json:"request_id,omitempty"`
	ModelId   string   `protobuf:"bytes,2,opt,name=model_id,json=modelId,proto3" json:"model_id,omitempty"`
	Version   string   `protobuf:"bytes,3,opt,name=version,proto3" json:"version,omitempty"`
	Data      []byte   `protobuf:"bytes,4,opt,name=data,proto3" json:"data,omitempty"`
	InputType InputType `protobuf:"varint,5,opt,name=input_type,json=inputType,proto3,enum=mlserving.InputType" json:"input_type,omitempty"`
}

type PredictResponse struct {
	RequestId    string           `protobuf:"bytes,1,opt,name=request_id,json=requestId,proto3" json:"request_id,omitempty"`
	ModelId      string           `protobuf:"bytes,2,opt,name=model_id,json=modelId,proto3" json:"model_id,omitempty"`
	ModelVersion string           `protobuf:"bytes,3,opt,name=model_version,json=modelVersion,proto3" json:"model_version,omitempty"`
	Status       PredictStatus    `protobuf:"varint,4,opt,name=status,proto3,enum=mlserving.PredictStatus" json:"status,omitempty"`
	ErrorMessage string           `protobuf:"bytes,5,opt,name=error_message,json=errorMessage,proto3" json:"error_message,omitempty"`
	Predictions  []*ProtoPrediction `protobuf:"bytes,6,rep,name=predictions,proto3" json:"predictions,omitempty"`
	LatencyMs    int64            `protobuf:"varint,7,opt,name=latency_ms,json=latencyMs,proto3" json:"latency_ms,omitempty"`
	TraceId      string           `protobuf:"bytes,8,opt,name=trace_id,json=traceId,proto3" json:"trace_id,omitempty"`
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
	ModelId        string `protobuf:"bytes,1,opt,name=model_id,json=modelId,proto3" json:"model_id,omitempty"`
	CurrentVersion string `protobuf:"bytes,2,opt,name=current_version,json=currentVersion,proto3" json:"current_version,omitempty"`
}

type HealthCheckRequest struct{}

type HealthCheckResponse struct {
	Ready      bool              `protobuf:"varint,1,opt,name=ready,proto3" json:"ready,omitempty"`
	Live       bool              `protobuf:"varint,2,opt,name=live,proto3" json:"live,omitempty"`
	Components map[string]string `protobuf:"bytes,3,rep,name=components,proto3" json:"components,omitempty" protobuf_key:"bytes,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
}
