package onebot_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	onebot "github.com/zjutjh/onebot-sdk"
	"github.com/zjutjh/onebot-sdk/message"
)

func TestLatestHistoryContracts(t *testing.T) {
	for _, backend := range []onebot.Backend{onebot.BackendNapCat, onebot.BackendSnowLuma} {
		t.Run(fmt.Sprint(backend), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				params := map[string]any{}
				if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
					t.Error(err)
				}
				want := map[string]any{}
				switch r.URL.Path {
				case "/get_group_msg_history":
					want = map[string]any{"group_id": float64(30), "count": float64(20)}
				case "/get_friend_msg_history":
					want = map[string]any{"user_id": float64(40), "count": float64(200)}
				default:
					t.Errorf("不应补拉或检测: %s", r.URL.Path)
				}
				if backend == onebot.BackendNapCat {
					want["parse_mult_msg"] = true
				}
				if !reflect.DeepEqual(params, want) {
					t.Errorf("历史参数 = %+v，期望 %+v", params, want)
				}
				fmt.Fprint(w, `{"status":"ok","retcode":0,"data":{"messages":[{"message_id":8,"message":[{"type":"forward","data":{"id":"res"}}]},{"message_id":-42,"message":"原文"}]}}`)
			}))
			defer server.Close()
			client := onebot.NewHTTPClient(server.URL, onebot.WithBackend(backend))
			group, err := client.GetGroupHistory(context.Background(), 30, 0)
			if err != nil || len(group) != 2 || group[0].MessageID != 8 || group[1].MessageID != -42 {
				t.Fatalf("群历史顺序或解码错误: %+v %v", group, err)
			}
			private, err := client.GetPrivateHistory(context.Background(), 40, 200)
			if err != nil || len(private) != 2 || private[1].Message.Text() != "原文" || calls.Load() != 2 {
				t.Fatalf("私聊历史错误或意外补拉: %+v %v，调用 %d 次", private, err, calls.Load())
			}
		})
	}
}

func TestReadOnlineAndRKeyContracts(t *testing.T) {
	for _, backend := range []onebot.Backend{onebot.BackendNapCat, onebot.BackendSnowLuma} {
		t.Run(fmt.Sprint(backend), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				data := `null`
				switch r.URL.Path {
				case "/mark_msg_as_read":
					var params map[string]any
					if err := json.NewDecoder(r.Body).Decode(&params); err != nil || !reflect.DeepEqual(params, map[string]any{"message_id": float64(-42)}) {
						t.Errorf("已读请求错误: %+v %v", params, err)
					}
				case "/get_online_clients":
					data = `[]`
					if backend == onebot.BackendSnowLuma {
						data = `{"clients":[{"app_id":1,"device_name":"设备","device_kind":"手机","future":true}]}`
					}
				case "/get_rkey":
					data = `[{"type":"private","rkey":"fixture-private","created_at":10,"ttl":60},{"type":"group","rkey":"fixture-group","created_at":11,"ttl":61}]`
					if backend == onebot.BackendSnowLuma {
						data = `[{"type":10,"rkey":"fixture-private","create_time":10,"ttl":60},{"type":20,"rkey":"fixture-group","create_time":11,"ttl":61},{"type":30,"rkey":"fixture-other","create_time":12,"ttl":62}]`
					}
				default:
					t.Errorf("意外请求 %s", r.URL.Path)
				}
				fmt.Fprintf(w, `{"status":"ok","retcode":0,"data":%s}`, data)
			}))
			defer server.Close()
			client := onebot.NewHTTPClient(server.URL, onebot.WithBackend(backend))
			if err := client.MarkMessageRead(context.Background(), -42); err != nil {
				t.Fatal(err)
			}
			devices, err := client.GetOnlineClients(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if backend == onebot.BackendNapCat && len(devices) != 0 {
				t.Fatal("不能伪造 NapCat 设备")
			}
			if backend == onebot.BackendSnowLuma && (len(devices) != 1 || devices[0].(map[string]any)["future"] != true) {
				t.Fatalf("设备字段丢失: %+v", devices)
			}
			keys, err := client.GetRKeys(context.Background())
			if err != nil || len(keys) < 2 || keys[0].Type != "private" || keys[1].Type != "group" || keys[1].CreatedAt != 11 || keys[0].TTL != 60 {
				t.Fatalf("密钥元数据错误: %v", err)
			}
			if backend == onebot.BackendSnowLuma && (len(keys) != 3 || keys[2].Type != "30") {
				t.Fatal("未知密钥类别不应猜测或丢弃")
			}
			if calls.Load() != 3 {
				t.Fatalf("意外请求数: %d", calls.Load())
			}
		})
	}
}

func facadeCalls() []func(*onebot.Client) error {
	ctx := context.Background()
	return []func(*onebot.Client) error{
		func(c *onebot.Client) error { _, err := c.GetGroupHistory(ctx, 30, 0); return err },
		func(c *onebot.Client) error { _, err := c.GetPrivateHistory(ctx, 40, 0); return err },
		func(c *onebot.Client) error { return c.MarkMessageRead(ctx, -42) },
		func(c *onebot.Client) error { _, err := c.GetOnlineClients(ctx); return err },
		func(c *onebot.Client) error { _, err := c.GetRKeys(ctx); return err },
	}
}

func TestFacadeValidationAndGeneric(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer server.Close()
	client := onebot.NewHTTPClient(server.URL, onebot.WithBackend(onebot.BackendSnowLuma))
	for _, target := range []int64{0, -1} {
		if _, err := client.GetGroupHistory(context.Background(), message.ID(target), 20); err == nil {
			t.Fatal("无效群号未拒绝")
		}
	}
	if _, err := client.GetPrivateHistory(context.Background(), 0, 20); err == nil {
		t.Fatal("零用户 ID 未拒绝")
	}
	for _, count := range []int{-1, 201} {
		if _, err := client.GetGroupHistory(context.Background(), 30, count); err == nil {
			t.Fatal("无效数量未拒绝")
		}
	}
	if err := client.MarkMessageRead(context.Background(), 0); err == nil {
		t.Fatal("零消息 ID 未拒绝")
	}
	generic := onebot.NewHTTPClient(server.URL, onebot.WithBackend(onebot.BackendGeneric))
	for _, call := range facadeCalls() {
		if err := call(generic); err == nil {
			t.Fatal("Generic 不应调用扩展")
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("校验失败或 Generic 仍发送了 %d 个请求", calls.Load())
	}
}

func TestFacadePreservesBackendErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"status":"failed","retcode":1404,"wording":"fixture failure","data":null}`)
	}))
	defer server.Close()
	for _, backend := range []onebot.Backend{onebot.BackendNapCat, onebot.BackendSnowLuma} {
		client := onebot.NewHTTPClient(server.URL, onebot.WithBackend(backend))
		for _, call := range facadeCalls() {
			var apiErr *onebot.APIError
			if err := call(client); !errors.As(err, &apiErr) || apiErr.RetCode != 1404 {
				t.Fatalf("错误被吞掉: %v", err)
			}
		}
	}
}
