package relay

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	apiName    = "VTubeStudioPublicAPI"
	apiVersion = "1.0"
	appSentBy  = "VTube Studio Bridge"
)

// Vec3 mirrors the {x,y,z} vectors in the iOS tracking payload.
type Vec3 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// BlendShape is one entry of the official "BlendShapes":[{"k":...,"v":...}]
// array. The VTube Studio iOS app emits all 52 ARKit channels every frame.
type BlendShape struct {
	K string  `json:"k"`
	V float64 `json:"v"`
}

// RawTracking is the payload VTube Studio on iOS sends over UDP. The official
// implementation serializes C# public fields, hence PascalCase. Go's JSON
// decoder also accepts camelCase, which makes the parser tolerant of proxies.
type RawTracking struct {
	Timestamp   int64        `json:"Timestamp"`
	Hotkey      int          `json:"Hotkey"`
	FaceFound   bool         `json:"FaceFound"`
	Rotation    Vec3         `json:"Rotation"`
	Position    Vec3         `json:"Position"`
	BlendShapes []BlendShape `json:"BlendShapes"`
	EyeLeft     Vec3         `json:"EyeLeft"`
	EyeRight    Vec3         `json:"EyeRight"`
}

var errNotTracking = errors.New("不是 VTube Studio 面捕数据包")

// ParseTrackingPacket parses one UDP datagram. Unknown fields are deliberately
// ignored (the official README says fields may be added in the future), but a
// JSON object that lacks the identifying tracking fields is rejected so random
// LAN broadcast traffic is not counted as face data.
func ParseTrackingPacket(data []byte) (RawTracking, error) {
	var raw RawTracking
	raw.Hotkey = -1

	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return raw, fmt.Errorf("JSON 无效: %w", err)
	}
	hasFace, hasBlend := false, false
	for k := range probe {
		switch strings.ToLower(k) {
		case "facefound":
			hasFace = true
		case "blendshapes":
			hasBlend = true
		}
	}
	if !hasFace || !hasBlend {
		return raw, errNotTracking
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&raw); err != nil {
		return raw, fmt.Errorf("面捕字段格式无效: %w", err)
	}
	if err := ensureJSONEOF(dec); err != nil {
		return raw, err
	}
	if len(raw.BlendShapes) > 512 {
		return raw, fmt.Errorf("BlendShapes 数量异常（%d）", len(raw.BlendShapes))
	}
	if raw.Hotkey < 1 || raw.Hotkey > 8 {
		raw.Hotkey = -1
	}
	return raw, nil
}

func ensureJSONEOF(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("JSON 后存在多余内容")
		}
		return fmt.Errorf("JSON 后存在无效内容: %w", err)
	}
	return nil
}

// IOSRequest is the official request packet from
// DenchiSoft/VTubeStudioBlendshapeUDPReceiverTest:
//
//	{"messageType":"iOSTrackingDataRequest","time":2.5,"sentBy":"VTube Studio Bridge","ports":[11125]}
//
// Note that VTube Studio expects time/sentBy/ports. The names timeInSeconds,
// clientName and port found in some unofficial descriptions are not read by
// the iOS app and are intentionally not sent here.
type IOSRequest struct {
	MessageType string  `json:"messageType"`
	Time        float64 `json:"time"`
	SentBy      string  `json:"sentBy"`
	Ports       []int   `json:"ports"`
}

func BuildIOSRequest(cfg Config) IOSRequest {
	return IOSRequest{
		MessageType: "iOSTrackingDataRequest",
		Time:        cfg.RequestDuration,
		SentBy:      appSentBy,
		Ports:       []int{cfg.ListenPort},
	}
}

// ParamValue is the parameter shape used by InjectParameterDataRequest.
type ParamValue struct {
	ID    string  `json:"id"`
	Value float64 `json:"value"`
}

// Frame is one processed, smoothed sample ready to be injected.
type Frame struct {
	Seq       uint64
	FaceFound bool
	Values    []ParamValue
}

type injectData struct {
	FaceFound       bool         `json:"faceFound"`
	Mode            string       `json:"mode"`
	ParameterValues []ParamValue `json:"parameterValues"`
}

type vtsRequest struct {
	APIName     string `json:"apiName"`
	APIVersion  string `json:"apiVersion"`
	RequestID   string `json:"requestID"`
	MessageType string `json:"messageType"`
	Data        any    `json:"data,omitempty"`
}

func buildInjectRequest(requestID string, frame Frame) vtsRequest {
	return vtsRequest{
		APIName:     apiName,
		APIVersion:  apiVersion,
		RequestID:   requestID,
		MessageType: "InjectParameterDataRequest",
		Data: injectData{
			FaceFound:       frame.FaceFound,
			Mode:            "set",
			ParameterValues: frame.Values,
		},
	}
}

type vtsMessage struct {
	APIName     string          `json:"apiName"`
	APIVersion  string          `json:"apiVersion"`
	Timestamp   int64           `json:"timestamp"`
	RequestID   string          `json:"requestID"`
	MessageType string          `json:"messageType"`
	Data        json.RawMessage `json:"data"`
}

type vtsAPIError struct {
	ErrorID int    `json:"errorID"`
	Message string `json:"message"`
}

func (e *vtsAPIError) Error() string {
	return fmt.Sprintf("VTube Studio API 错误 %d: %s", e.ErrorID, e.Message)
}
