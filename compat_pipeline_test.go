package onebot_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
	onebot "github.com/zjutjh/onebot-sdk"
	"github.com/zjutjh/onebot-sdk/event"
	"github.com/zjutjh/onebot-sdk/message"
)

func nextEvent(t *testing.T, client *onebot.Client) event.Event {
	t.Helper()
	select {
	case ev, ok := <-client.Events():
		if !ok {
			t.Fatal("事件流提前关闭")
		}
		return ev
	case <-time.After(3 * time.Second):
		t.Fatal("等待事件超时")
		return nil
	}
}

func TestNapcatForwardFetch(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			server := forwardServer(t, "NapCat.Onebot", fail)
			defer server.Close()
			client, err := onebot.DialWebSocket(context.Background(), wsURL(server))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			msg := nextEvent(t, client).(*event.PrivateMessage)
			fd := msg.Message[0].Data.(message.ForwardData)
			if fd.ID != "resXYZ" || (fd.FetchErr != nil) != fail || (!fail && len(fd.Content) != 1) || (fail && len(fd.Content) != 0) {
				t.Fatalf("NapCat 缺内容转发没有正确补拉: %+v", fd)
			}
		})
	}
}

func TestPipelineFieldNormalization(t *testing.T) {
	for _, tc := range []struct {
		name    string
		backend onebot.Backend
	}{
		{"napcat", onebot.BackendNapCat}, {"snowluma", onebot.BackendSnowLuma},
	} {
		t.Run(tc.name, func(t *testing.T) {
			frames := compatibilityEvents(t, tc.name)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer conn.CloseNow()
				for _, frame := range frames {
					if err := conn.Write(r.Context(), websocket.MessageText, frame); err != nil {
						return
					}
				}
				if action, _, err := readAction(r.Context(), conn); err == nil {
					t.Errorf("普通事件意外调用 %s", action)
				}
			}))
			defer server.Close()
			client, err := onebot.DialWebSocket(context.Background(), wsURL(server), onebot.WithBackend(tc.backend), onebot.WithEventBuffer(32))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			for index, raw := range frames {
				ev := nextEvent(t, client)
				if !bytes.Equal(ev.Raw(), raw) {
					t.Fatal("管线改写了 Raw")
				}
				switch index {
				case 0:
					msg := ev.(*event.PrivateMessage)
					if msg.GroupID != 30001 || msg.Sender.GroupID != 30001 || msg.TargetID != 20001 {
						t.Fatal("临时私聊来源群或自发目标错误")
					}
				case 2, 3:
					reaction := ev.(*event.GroupMessageReaction)
					wantType := "add"
					if index == 3 {
						wantType = "remove"
					}
					if reaction.IsAdd == nil || *reaction.IsAdd != (index == 2) || reaction.SubType != wantType || reaction.OperatorID != 20001 {
						t.Fatalf("回应动作未归一: %+v", reaction)
					}
				case 7:
					msg := ev.(*event.PrivateMessage)
					if msg.TargetID != 20001 || msg.UserID != 10000 {
						t.Fatal("自发私聊的对端不应被覆盖成机器人")
					}
				}
			}
		})
	}
}

func TestForwardPipelineOrderAndGeneric(t *testing.T) {
	for _, backend := range []onebot.Backend{onebot.BackendNapCat, onebot.BackendSnowLuma, onebot.BackendGeneric} {
		t.Run(fmt.Sprint(backend), func(t *testing.T) {
			forward := loadFixture(t, "napcat", "group_forward_id_only.json")
			fetched := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer conn.CloseNow()
				for _, frame := range [][]byte{
					[]byte(`{"post_type":"message","message_type":"group","message_id":7,"message":"前"}`),
					forward,
					[]byte(`{"post_type":"message","message_type":"group","message_id":-8,"message":"后"}`),
				} {
					if err := conn.Write(r.Context(), websocket.MessageText, frame); err != nil {
						return
					}
				}
				if backend != onebot.BackendGeneric {
					action, echo, err := readAction(r.Context(), conn)
					if err != nil {
						return
					}
					if action != "get_forward_msg" {
						t.Errorf("补拉请求错误: %s", action)
						return
					}
					close(fetched)
					data := `{"messages":[{"user_id":40,"message":[{"type":"forward","data":{"id":"nested"}}]}]}`
					if err := writeActionResp(r.Context(), conn, echo, data); err != nil {
						return
					}
				}
				if action, _, err := readAction(r.Context(), conn); err == nil {
					t.Errorf("不应递归补拉或对 Generic 补拉: %s", action)
				}
			}))
			defer server.Close()
			client, err := onebot.DialWebSocket(context.Background(), wsURL(server), onebot.WithBackend(backend))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			for _, wantID := range []message.ID{7, 42, -8} {
				msg := nextEvent(t, client).(*event.GroupMessage)
				if msg.MessageID != wantID {
					t.Fatalf("投递顺序错误: %d，期望 %d", msg.MessageID, wantID)
				}
				if wantID == 42 {
					fd := msg.Message[0].Data.(message.ForwardData)
					if backend == onebot.BackendGeneric {
						if len(fd.Content) != 0 || fd.FetchErr != nil {
							t.Fatal("Generic 不应补拉")
						}
					} else {
						select {
						case <-fetched:
						default:
							t.Fatal("forward 尚未补拉就交付")
						}
						if len(fd.Content) != 1 || fd.Content[0].Message[0].Data.(message.ForwardData).ID != "nested" {
							t.Fatal("补拉内容错误")
						}
					}
				}
			}
		})
	}
}
