package message

import (
	"fmt"
	"reflect"
	"testing"

	json "github.com/zjutjh/onebot-sdk/internal/jsonx"
)

// TestConstructorsRoundTrip 确认每个构造器产出的段能编码、再解析回同类型,且再编码字节一致。
// node 段仍按 UnknownSegmentData 保留,只校验 type 不校验字节。
func TestConstructorsRoundTrip(t *testing.T) {
	cases := []struct {
		name     string
		seg      Segment
		wantType string
		wantData any
	}{
		{"text", Text("hi"), "text", TextData{}},
		{"at", At(10001), "at", AtData{}},
		{"at_all", AtAll(), "at", AtData{}},
		{"image", Image("a.png"), "image", ImageData{}},
		{"reply", Reply(42), "reply", ReplyData{}},
		{"record", Record("a.silk"), "record", RecordData{}},
		{"video", Video("a.mp4"), "video", VideoData{}},
		{"face", Face("14"), "face", FaceData{}},
		{"json", JSON(`{"a":1}`), "json", JSONData{}},
		{"mface", MFace(3, "e1"), "mface", MFaceData{}},
		{"card", Card("json", `{"k":"v"}`), "card", CardData{}},
		{"forward", Forward("res"), "forward", ForwardData{}},
		{"file", File("f1"), "file", FileData{}},
		{"node_custom", NodeCustom("n", 10001, Text("x")), "node", nil},
		{"node_id", NodeID("123"), "node", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first, err := json.Marshal(tc.seg)
			if err != nil {
				t.Fatalf("编码失败: %v", err)
			}
			var got Segment
			if err := json.Unmarshal(first, &got); err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			if got.Type != tc.wantType {
				t.Fatalf("type = %q, want %q", got.Type, tc.wantType)
			}
			if tc.wantData == nil {
				return
			}
			if reflect.TypeOf(got.Data) != reflect.TypeOf(tc.wantData) {
				t.Fatalf("data 类型 = %T, want %T", got.Data, tc.wantData)
			}
			second, err := json.Marshal(got)
			if err != nil {
				t.Fatalf("重新编码失败: %v", err)
			}
			if string(first) != string(second) {
				t.Fatalf("往返字节不一致: %s -> %s", first, second)
			}
		})
	}
}

// TestCardUnmarshal 确认 card 段被识别为 CardData 且内层 data 原样保留。
func TestCardUnmarshal(t *testing.T) {
	var seg Segment
	if err := json.Unmarshal([]byte(`{"type":"card","data":{"type":"json","data":{"x":1}}}`), &seg); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	card, ok := seg.Data.(CardData)
	if !ok {
		t.Fatalf("data 类型 = %T, want CardData", seg.Data)
	}
	if card.Type != "json" {
		t.Fatalf("card.type = %q, want json", card.Type)
	}
	if string(card.Data) != `{"x":1}` {
		t.Fatalf("card.data = %s, want {\"x\":1}", card.Data)
	}
}

func TestExtendedSegmentRoundTrip(t *testing.T) {
	for _, raw := range []string{
		`{"type":"image","data":{"file":"face.gif","file_size":"123","path":"local","name":"face","type":"flash","emoji_id":"hex","emoji_package_id":3,"key":"fixture"}}`,
		`{"type":"record","data":{"file":"voice","url":"https://example.com/voice","path":"voice.silk","name":"voice","file_size":456}}`,
		`{"type":"video","data":{"file":"video","path":"video.mp4","name":"video","file_size":"789","thumb":"https://example.com/thumb"}}`,
		`{"type":"file","data":{"file":"document.txt","path":"document.txt","url":"https://example.com/file","name":"document","file_id":"opaque","file_size":123,"file_hash":"hash","id":"opaque","size":123}}`,
		`{"type":"face","data":{"id":"178","resultId":2,"chainCount":3}}`,
		`{"type":"reply","data":{"id":-42,"seq":12,"qq":"40","time":"1700000000","message":[{"type":"text","data":{"text":"引用原文"}}]}}`,
	} {
		t.Run(raw, func(t *testing.T) {
			var seg Segment
			if err := json.Unmarshal([]byte(raw), &seg); err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(seg)
			if err != nil {
				t.Fatal(err)
			}
			var again Segment
			if err := json.Unmarshal(encoded, &again); err != nil || !reflect.DeepEqual(seg, again) {
				t.Fatalf("字段往返丢失: %s %v", encoded, err)
			}
			var original, saved struct {
				Data map[string]any `json:"data"`
			}
			_ = json.Unmarshal([]byte(raw), &original)
			_ = json.Unmarshal(encoded, &saved)
			for key, value := range original.Data {
				got, exists := saved.Data[key]
				if !exists {
					t.Errorf("字段 %s 丢失", key)
				} else {
					switch value.(type) {
					case string, float64:
						if fmt.Sprint(value) != fmt.Sprint(got) {
							t.Errorf("字段 %s 被改写: %v", key, got)
						}
					default:
						if !reflect.DeepEqual(value, got) {
							t.Errorf("字段 %s 被改写", key)
						}
					}
				}
			}
		})
	}
	encoded, err := json.Marshal(File("https://example.com/document.txt"))
	if err != nil || string(encoded) != `{"type":"file","data":{"file":"https://example.com/document.txt"}}` {
		t.Fatalf("文件构造器没有使用 file 来源: %s %v", encoded, err)
	}
}

func TestForwardNodeMessagePrecedence(t *testing.T) {
	for _, body := range []string{`"message":[{"type":"reply","data":{"id":-42,"message":"引用原文"}}],"content":"不应采用"`, `"content":[{"type":"reply","data":{"id":-42,"message":"引用原文"}}]`} {
		raw := `{"user_id":"40","group_id":30,"message_id":-43,"real_id":"-44","message_seq":12,"time":1,"sender":{"nickname":"n"},` + body + `}`
		var node ForwardNode
		if err := json.Unmarshal([]byte(raw), &node); err != nil {
			t.Fatal(err)
		}
		if node.MessageID != -43 || node.RealID != -44 || node.GroupID != 30 || node.MessageSeq != "12" || len(node.Message) != 1 {
			t.Fatalf("节点定位信息丢失: %+v", node)
		}
		if reply := node.Message[0].Data.(ReplyData); reply.Message.Text() != "引用原文" {
			t.Fatal("内嵌引用丢失")
		}
		encoded, err := json.Marshal(node)
		if err != nil {
			t.Fatal(err)
		}
		var again ForwardNode
		if err := json.Unmarshal(encoded, &again); err != nil || !reflect.DeepEqual(node, again) {
			t.Fatalf("节点往返失败: %s %v", encoded, err)
		}
	}
}
