package relay

import (
	"encoding/json"
	"testing"
)

func TestParseTrackingPacketOfficialShape(t *testing.T) {
	payload := `{
		"Timestamp": 1730000000123,
		"Hotkey": 3,
		"FaceFound": true,
		"Rotation": {"x": 12.5, "y": -3.25, "z": 1.5},
		"Position": {"x": -1.2, "y": 0.4, "z": -0.1},
		"BlendShapes": [{"k": "jawOpen", "v": 0.55}, {"k": "eyeBlinkLeft", "v": 0.2}],
		"EyeLeft": {"x": 1, "y": 2, "z": 3},
		"EyeRight": {"x": 4, "y": 5, "z": 6},
		"SomeFieldAddedInTheFuture": {"ignored": true}
	}`
	raw, err := ParseTrackingPacket([]byte(payload))
	if err != nil {
		t.Fatalf("ParseTrackingPacket: %v", err)
	}
	if raw.Timestamp != 1730000000123 || raw.Hotkey != 3 || !raw.FaceFound {
		t.Errorf("header fields not parsed: %+v", raw)
	}
	if raw.Rotation != (Vec3{12.5, -3.25, 1.5}) || raw.Position != (Vec3{-1.2, 0.4, -0.1}) {
		t.Errorf("vectors not parsed: rotation=%+v position=%+v", raw.Rotation, raw.Position)
	}
	if len(raw.BlendShapes) != 2 || raw.BlendShapes[0] != (BlendShape{"jawOpen", 0.55}) {
		t.Errorf("blendshapes not parsed: %+v", raw.BlendShapes)
	}
}

func TestParseTrackingPacketCamelCaseAndDefaultHotkey(t *testing.T) {
	payload := `{"timestamp":42,"faceFound":false,"rotation":{"x":1,"y":2,"z":3},"position":{"x":0,"y":0,"z":0},"blendShapes":[],"eyeLeft":{"x":0,"y":0,"z":0},"eyeRight":{"x":0,"y":0,"z":0}}`
	raw, err := ParseTrackingPacket([]byte(payload))
	if err != nil {
		t.Fatalf("ParseTrackingPacket camelCase: %v", err)
	}
	if raw.Timestamp != 42 || raw.FaceFound {
		t.Errorf("camelCase fields not parsed: %+v", raw)
	}
	if raw.Hotkey != -1 {
		t.Errorf("missing Hotkey = %d, want -1", raw.Hotkey)
	}
}

func TestParseTrackingPacketRejectsNonTracking(t *testing.T) {
	cases := []string{
		`{"messageType":"iOSTrackingDataRequest","time":3,"sentBy":"VTube Studio Bridge","ports":[21412]}`,
		`{"FaceFound":true}`,
		`[]`,
		`not json`,
		`{"FaceFound":true,"BlendShapes":[]} trailing`,
		`{"FaceFound":true,"BlendShapes":"not-an-array"}`,
	}
	for _, payload := range cases {
		if _, err := ParseTrackingPacket([]byte(payload)); err == nil {
			t.Errorf("payload %q was accepted, want error", payload)
		}
	}
}

func TestParseTrackingPacketNormalizesHotkey(t *testing.T) {
	for _, hk := range []int{-3, 0, 9, 100} {
		payload := `{"Hotkey":` + jsonInt(hk) + `,"FaceFound":false,"BlendShapes":[]}`
		raw, err := ParseTrackingPacket([]byte(payload))
		if err != nil {
			t.Fatalf("hotkey %d: %v", hk, err)
		}
		if raw.Hotkey != -1 {
			t.Errorf("hotkey %d normalized to %d, want -1", hk, raw.Hotkey)
		}
	}
	raw, err := ParseTrackingPacket([]byte(`{"Hotkey":8,"FaceFound":true,"BlendShapes":[]}`))
	if err != nil || raw.Hotkey != 8 {
		t.Errorf("valid hotkey 8 = %+v, %v", raw.Hotkey, err)
	}
}

func jsonInt(v int) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestIOSRequestUsesOfficialFields(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ListenPort = 11125
	cfg.RequestDuration = 2.5
	req := BuildIOSRequest(cfg)
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"messageType", "time", "sentBy", "ports"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("request missing official field %q: %s", key, body)
		}
	}
	if len(decoded) != 4 {
		t.Errorf("request has %d fields, want exactly 4: %s", len(decoded), body)
	}
	for _, legacy := range []string{"timeInSeconds", "clientName", "port"} {
		if _, ok := decoded[legacy]; ok {
			t.Errorf("request contains unsupported legacy field %q: %s", legacy, body)
		}
	}
	if req.MessageType != "iOSTrackingDataRequest" || req.SentBy != "VTube Studio Bridge" || req.Time != 2.5 || len(req.Ports) != 1 || req.Ports[0] != 11125 {
		t.Errorf("unexpected request values: %+v", req)
	}
}

func TestInjectRequestShape(t *testing.T) {
	frame := Frame{FaceFound: true, Values: valuesToParams(neutralValues())}
	body, err := json.Marshal(buildInjectRequest("gorelay-7", frame))
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		APIName     string `json:"apiName"`
		APIVersion  string `json:"apiVersion"`
		RequestID   string `json:"requestID"`
		MessageType string `json:"messageType"`
		Data        struct {
			FaceFound       bool         `json:"faceFound"`
			Mode            string       `json:"mode"`
			ParameterValues []ParamValue `json:"parameterValues"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.APIName != "VTubeStudioPublicAPI" || decoded.APIVersion != "1.0" || decoded.RequestID != "gorelay-7" {
		t.Errorf("unexpected envelope: %s", body)
	}
	if decoded.MessageType != "InjectParameterDataRequest" || !decoded.Data.FaceFound || decoded.Data.Mode != "set" {
		t.Errorf("unexpected inject data: %s", body)
	}
	if len(decoded.Data.ParameterValues) != 20 {
		t.Errorf("parameter count = %d, want 20", len(decoded.Data.ParameterValues))
	}
}
